package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFile(t *testing.T, dir, p string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, p))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFile(t *testing.T, dir, p, s string) {
	t.Helper()
	full := filepath.Join(dir, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustTie(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := tie(t, dir, args...)
	if err != nil {
		t.Fatalf("tie %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

// The both fixture's projects set no version of their own, so tie's is the only one.
func TestVersionsFlow(t *testing.T) {
	dir := fixture(t, "both")
	mustTie(t, dir, "init")
	mustTie(t, dir, "sync", "versions")
	mustTie(t, dir, "check")

	// set, then bump one platform; flags can go anywhere.
	out := mustTie(t, dir, "bump", "client", "2.4.0")
	if !strings.Contains(out, "iOS 2.4.0 (build 2004000), Android 2.4.0 (build 2004000)") {
		t.Errorf("set output:\n%s", out)
	}
	mustTie(t, dir, "bump", "--platform", "ios", "minor") // one app: the name can be left out
	if got := readFile(t, dir, "versions.json"); got != "{\n  \"client\": { \"ios\": \"2.5.0\", \"android\": \"2.4.0\" }\n}\n" {
		t.Errorf("versions.json:\n%s", got)
	}
	if got := readFile(t, dir, "ios/Client/Version.xcconfig"); !strings.Contains(got, "MARKETING_VERSION = 2.5.0\nCURRENT_PROJECT_VERSION = 2005000\n") {
		t.Errorf("Version.xcconfig:\n%s", got)
	}
	if got := readFile(t, dir, "android/app/version.properties"); !strings.Contains(got, "versionName=2.4.0\nversionCode=2004000\n") {
		t.Errorf("version.properties:\n%s", got)
	}
	mustTie(t, dir, "check")

	// Editing the source without running tie sync makes the files stale.
	writeFile(t, dir, "versions.json", `{"client": {"ios": "3.0.0", "android": "2.4.0"}}`)
	out, err := tie(t, dir, "check")
	if !errors.Is(err, errSilent) || !strings.Contains(out, "ios/Client/Version.xcconfig  stale") || !strings.Contains(out, "run tie sync versions") {
		t.Errorf("stale: %v\n%s", err, out)
	}
	mustTie(t, dir, "sync", "versions")

	// Editing a generated file by hand is caught, and reported as JSON too.
	writeFile(t, dir, "android/app/version.properties", "versionName=9.9.9\nversionCode=1\n")
	out, err = tie(t, dir, "check", "--json")
	var res struct {
		OK    bool
		Files []struct{ Path, Status, Fix string }
	}
	if jerr := json.Unmarshal([]byte(out), &res); jerr != nil || !errors.Is(err, errSilent) {
		t.Fatalf("%v %v\n%s", jerr, err, out)
	}
	found := false
	for _, f := range res.Files {
		found = found || f.Path == "android/app/version.properties" && f.Status == "edited" && f.Fix == "run tie sync versions"
	}
	if res.OK || !found {
		t.Errorf("edited: %+v", res)
	}
	out = mustTie(t, dir, "sync", "versions")
	if !strings.Contains(out, "overwritten") {
		t.Errorf("rewrite of an edited file:\n%s", out)
	}
}

func TestVersionsErrors(t *testing.T) {
	dir := fixture(t, "both")
	mustTie(t, dir, "init")
	var ue usageError
	cases := []struct {
		args  []string
		want  string
		usage bool
	}{
		{[]string{"bump", "2.4", "client"}, "MAJOR.MINOR.PATCH", true},
		{[]string{"bump", "huge", "client"}, "or major, minor, patch", true},
		{[]string{"bump", "minor", "admin"}, `unknown app "admin"`, false},
		{[]string{"bump"}, "usage: tie bump", true},
		{[]string{"bump", "1.0.0", "client", "--platform", "web"}, "ios or android", true},
		{[]string{"versions"}, "tie versions was replaced: tie sync versions", true},
		{[]string{"import", "versions"}, "already has a versions block", false},
	}
	for _, tc := range cases {
		_, err := tie(t, dir, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || errors.As(err, &ue) != tc.usage {
			t.Errorf("%v: %v (usage error: %v)", tc.args, err, errors.As(err, &ue))
		}
	}
	if got := readFile(t, dir, "versions.json"); !strings.Contains(got, `"ios": "1.0.0"`) {
		t.Errorf("a failed command changed versions.json:\n%s", got)
	}
}

func TestVersionsImportIntoExistingConfig(t *testing.T) {
	dir := fixture(t, "android-only")
	writeFile(t, dir, "tie.json", `{"version": 1, "apps": {"notes": {"android": {"id": "com.example.notes", "path": "app"}}}}`)
	if _, err := tie(t, dir, "sync", "versions"); err == nil || !strings.Contains(err.Error(), "tie import versions") {
		t.Fatalf("versions without a block: %v", err)
	}
	out := mustTie(t, dir, "import", "versions")
	if !strings.Contains(out, "notes: Android 1.2.0") {
		t.Errorf("import:\n%s", out)
	}
	if !strings.Contains(readFile(t, dir, "tie.json"), `"source": "versions.json"`) {
		t.Error("tie.json has no versions block")
	}
	if _, err := tie(t, dir, "import", "versions"); err == nil {
		t.Error("importing twice should fail")
	}
}

func TestVersionsChangesets(t *testing.T) {
	dir := fixture(t, "both")
	writeFile(t, dir, "versions/client-ios/package.json", `{"name": "@example/client-ios", "version": "0.4.0"}`)
	writeFile(t, dir, "versions/client-android/package.json", `{"name": "@example/client-android", "version": "0.4.1"}`)
	out := mustTie(t, dir, "init")
	if !strings.Contains(out, "Versions come from changesets") {
		t.Errorf("init:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "versions.json")); !os.IsNotExist(err) {
		t.Error("init wrote versions.json for a Changesets repo")
	}
	mustTie(t, dir, "sync", "versions")
	if got := readFile(t, dir, "android/app/version.properties"); !strings.Contains(got, "versionName=0.4.1") || !strings.Contains(got, "versions/client-android/package.json") {
		t.Errorf("version.properties:\n%s", got)
	}
	if _, err := tie(t, dir, "bump", "patch"); err == nil || !strings.Contains(err.Error(), "changeset") {
		t.Errorf("bump with Changesets: %v", err)
	}
}

func TestVersionsSetupAndDoctor(t *testing.T) {
	dir := fixture(t, "android-only")
	mustTie(t, dir, "init")
	mustTie(t, dir, "sync", "versions")

	out, _ := tie(t, dir, "doctor")
	for _, want := range []string{
		"notes, Android",
		"app/build.gradle.kts:13: sets versionCode = 7",
		`versionName = tieVersion.getValue("versionName")`,
		"-Ptie.versionCode=$BUILD_NUMBER",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("setup doesn't say %q:\n%s", want, out)
		}
	}
	out, err := tie(t, dir, "doctor")
	if !errors.Is(err, errSilent) || !strings.Contains(out, "doesn't read version.properties") {
		t.Errorf("doctor before setup: %v\n%s", err, out)
	}

	// Follow the steps: delete the literals, add tie's lines.
	build := readFile(t, dir, "app/build.gradle.kts")
	build = strings.Replace(build, "        versionCode = 7\n        versionName = \"1.2.0\"\n", "", 1)
	var steps struct{ Steps []struct{ Code string } }
	out, _ = tie(t, dir, "doctor", "--json") // fails until the steps are done
	json.Unmarshal([]byte(out), &steps)
	snippet := ""
	for _, s := range steps.Steps {
		if strings.HasPrefix(s.Code, "// tie") {
			snippet = s.Code
		}
	}
	writeFile(t, dir, "app/build.gradle.kts", strings.Replace(build, "}\n\nandroid {", "}\n\n"+snippet+"\nandroid {", 1))

	out = mustTie(t, dir, "doctor")
	if !strings.Contains(out, "version 1.2.0 (build 1002000) from tie") || strings.Contains(out, "a build needs these lines") {
		t.Errorf("doctor after setup:\n%s", out)
	}
	mustTie(t, dir, "check")
}

func TestInitAddPlatformWithVersions(t *testing.T) {
	dir := fixture(t, "both")
	writeFile(t, dir, "tie.json", `{"version": 1, "apps": {"client": {"ios": {"id": "com.example.client", "path": "ios/Client"}}}, "versions": {"source": "versions.json"}}`)
	writeFile(t, dir, "versions.json", `{"client": {"ios": "1.0.0"}}`)
	out := mustTie(t, dir, "init")
	if !strings.Contains(out, "add the new platform's version to versions.json") {
		t.Errorf("init --add:\n%s", out)
	}
	if _, err := tie(t, dir, "sync", "versions"); err == nil || !strings.Contains(err.Error(), "client has no Android version") {
		t.Errorf("versions before adding Android's: %v", err)
	}
	writeFile(t, dir, "versions.json", `{"client": {"ios": "1.0.0", "android": "1.0.0"}}`)
	mustTie(t, dir, "sync", "versions")
}
