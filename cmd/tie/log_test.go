package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// tieSplit runs tie like tie() does, but keeps stdout and stderr apart.
func tieSplit(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	stdout, stderr = &out, &errOut
	getwd = func() (string, error) { return dir, nil }
	wd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.Chdir(wd)
		stdout, stderr, getwd = os.Stdout, os.Stderr, os.Getwd
		setupLog(false, false)
	}()
	err := run(args)
	return out.String(), errOut.String(), err
}

// written is a fixture where tie init and tie sync versions already ran.
func written(t *testing.T) string {
	t.Helper()
	dir := fixture(t, "both")
	for _, args := range [][]string{{"init"}, {"sync", "versions"}} {
		if out, err := tie(t, dir, args...); err != nil {
			t.Fatalf("tie %s: %v\n%s", args[0], err, out)
		}
	}
	return dir
}

func TestVerboseLeavesStdoutAlone(t *testing.T) {
	t.Setenv("TIE_DEBUG", "")
	dir := written(t)

	plain, plainErr, err := tieSplit(t, dir, "check")
	if err != nil {
		t.Fatalf("check: %v\n%s", err, plain)
	}
	if plainErr != "" {
		t.Errorf("without --verbose, stderr should be empty, got:\n%s", plainErr)
	}

	out, log, err := tieSplit(t, dir, "check", "--verbose")
	if err != nil {
		t.Fatalf("check --verbose: %v\n%s", err, out)
	}
	if out != plain {
		t.Errorf("--verbose changed stdout:\n--- without\n%s--- with\n%s", plain, out)
	}
	for _, want := range []string{
		" D config   found tie.json\n",
		" D config   read tie.json  apps=",
		" D versions unchanged ",
		"  exists=true in_manifest=true matches_sources=true edited_by_hand=false\n",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("stderr is missing %q:\n%s", want, log)
		}
	}
}

func TestVerboseShowsWhyAFileFails(t *testing.T) {
	t.Setenv("TIE_DEBUG", "")
	dir := written(t)
	data, err := os.ReadFile(dir + "/.tie/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files map[string]struct{ Owner string } `json:"files"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var file string
	for p, e := range m.Files {
		if e.Owner == "versions" && (file == "" || p < file) {
			file = p
		}
	}
	if file == "" {
		t.Fatalf("no versions file in the manifest:\n%s", data)
	}
	if err := os.WriteFile(dir+"/"+file, []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, log, err := tieSplit(t, dir, "check", "--verbose")
	if err == nil {
		t.Fatal("check passed after a hand edit")
	}
	want := " W versions edited " + file + "  exists=true in_manifest=true matches_sources=false edited_by_hand=true\n"
	if !strings.Contains(log, want) {
		t.Errorf("stderr is missing %q:\n%s", want, log)
	}
}

func TestTieDebugIsLikeVerbose(t *testing.T) {
	dir := written(t)
	t.Setenv("TIE_DEBUG", "1")
	_, log, err := tieSplit(t, dir, "check")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, " D config   found tie.json") {
		t.Errorf("TIE_DEBUG=1 printed nothing on stderr:\n%s", log)
	}
}

func TestVerboseJSONLogsAreJSON(t *testing.T) {
	t.Setenv("TIE_DEBUG", "")
	dir := written(t)
	out, log, err := tieSplit(t, dir, "check", "--json", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(out)) {
		t.Errorf("stdout isn't JSON:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected log lines on stderr, got:\n%s", log)
	}
	for _, l := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			t.Fatalf("stderr line isn't JSON: %s", l)
		}
		// saw's field names, so one jq filter reads both tools' logs.
		for _, k := range []string{"time", "level", "message", "scope"} {
			if rec[k] == nil || rec[k] == "" {
				t.Errorf("log line has no %s: %s", k, l)
			}
		}
		if _, ok := rec["msg"]; ok {
			t.Errorf("log line has slog's msg, not saw's message: %s", l)
		}
		if lv, _ := rec["level"].(string); lv != strings.ToLower(lv) {
			t.Errorf("level %q isn't lowercase, as saw writes it: %s", lv, l)
		}
	}
}

func TestInitVerboseNamesTheApps(t *testing.T) {
	t.Setenv("TIE_DEBUG", "")
	dir := fixture(t, "both")
	_, log, err := tieSplit(t, dir, "init", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{" I detect   found an iOS app ", " I detect   found an Android app "} {
		if !strings.Contains(log, want) {
			t.Errorf("stderr is missing %q:\n%s", want, log)
		}
	}
}

// Lines look like saw's: time, level letter, label column, message, then dimmed details.
func TestVerboseLinesLookLikeSaw(t *testing.T) {
	t.Setenv("TIE_DEBUG", "")
	dir := written(t)
	_, log, err := tieSplit(t, dir, "check", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`^\d\d:\d\d:\d\d\.\d{3} [DIWE] [a-z~ ]{8} \S`)
	for _, l := range strings.Split(strings.TrimSpace(log), "\n") {
		if !line.MatchString(l) {
			t.Errorf("line isn't in saw's format: %q", l)
		}
		if strings.Contains(l, "\x1b[") {
			t.Errorf("colored, though stderr isn't a terminal: %q", l)
		}
	}
}

// A message with more than one line keeps the columns: later lines start under the message.
func TestPrettyIndentsLaterLines(t *testing.T) {
	var b strings.Builder
	h := &prettyHandler{w: &b, mu: &sync.Mutex{}, now: time.Now}
	r := slog.NewRecord(time.Date(2026, 12, 10, 9, 5, 7, 8e6, time.UTC), slog.LevelWarn, "first\nsecond", 0)
	r.AddAttrs(slog.String("scope", "strings"), slog.Int("n", 2))
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	want := "09:05:07.008 W strings  first\n                        second  n=2\n"
	if b.String() != want {
		t.Errorf("got\n%q\nwant\n%q", b.String(), want)
	}
}

func TestNoColorForDevNull(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if wantColor(f) {
		t.Error("wantColor is true for /dev/null")
	}
}

// When init can't read a version, --verbose says where it looked and why.
func TestInitVerboseSaysWhyAVersionIsMissing(t *testing.T) {
	t.Setenv("TIE_DEBUG", "")
	_, log, err := tieSplit(t, fixture(t, "both"), "init", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	want := " D versions couldn't read the current version android/app/build.gradle  reason=\"no versionName in the module's build file"
	if !strings.Contains(log, want) {
		t.Errorf("stderr is missing %q:\n%s", want, log)
	}

	_, log, err = tieSplit(t, fixture(t, "android-only"), "init", "--verbose")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log, " D versions read the current version app/build.gradle.kts  version=") {
		t.Errorf("stderr doesn't say which version it read:\n%s", log)
	}
}
