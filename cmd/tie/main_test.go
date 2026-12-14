package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/manifest"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// tie runs the CLI in dir and returns its output and error.
func tie(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	stdout, stderr = &out, &out
	getwd = func() (string, error) { return dir, nil }
	wd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() {
		os.Chdir(wd)
		stdout, stderr, getwd = os.Stdout, os.Stderr, os.Getwd
	}()
	err := run(args)
	return out.String(), err
}

// fixture copies testdata/<name> to a temporary folder.
func fixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", name)
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run go test ./cmd/tie -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs (run go test ./cmd/tie -update if the change is right):\ngot:\n%s\nwant:\n%s", p, got, want)
	}
}

func TestInitFixtures(t *testing.T) {
	for _, name := range []string{"ios-only", "android-only", "both"} {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, name)
			out, err := tie(t, dir, "init")
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			data, err := os.ReadFile(filepath.Join(dir, "tie.json"))
			if err != nil {
				t.Fatal(err)
			}
			golden(t, "init/"+name+".json", data)
			versionsJSON, err := os.ReadFile(filepath.Join(dir, "versions.json"))
			if err != nil {
				t.Fatal(err)
			}
			golden(t, "init/"+name+".versions.json", versionsJSON)
			if !strings.Contains(out, "Next: tie sync") {
				t.Errorf("output doesn't say what's next:\n%s", out)
			}
			// Printed paths are relative to tie.json, never absolute.
			if !strings.HasPrefix(out, "Wrote tie.json\n") {
				t.Errorf("output doesn't start with the relative path:\n%s", out)
			}

			// Until tie sync runs, check finds its files missing.
			if out, err := tie(t, dir, "check"); err == nil || !strings.Contains(out, "missing") {
				t.Errorf("check before tie sync: %v\n%s", err, out)
			}
			if out, err := tie(t, dir, "sync", "versions"); err != nil {
				t.Fatalf("versions: %v\n%s", err, out)
			}
			out, err = tie(t, dir, "check")
			switch name {
			case "both": // nothing in its projects sets a version
				if err != nil {
					t.Errorf("check: %v\n%s", err, out)
				}
			default: // the projects set their own versions, which override tie's
				if err == nil || !strings.Contains(out, "overridden") || strings.Contains(out, "missing") {
					t.Errorf("check: %v\n%s", err, out)
				}
			}
		})
	}
}

func TestInitRefusesToOverwrite(t *testing.T) {
	dir := fixture(t, "ios-only")
	if _, err := tie(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	// ios-only has no Android app, so a second init has nothing to add, and says so.
	_, err := tie(t, dir, "init")
	if err == nil || !strings.Contains(err.Error(), "has no Android app, and tie found none") {
		t.Fatalf("second init: %v", err)
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	dir := fixture(t, "both")
	out, err := tie(t, dir, "init", "--dry-run", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Written bool
		Config  config.Config
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if res.Written || res.Config.Apps["client"].Android == nil {
		t.Errorf("result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "tie.json")); !os.IsNotExist(err) {
		t.Error("--dry-run wrote tie.json")
	}
}

func TestInitNothingFound(t *testing.T) {
	_, err := tie(t, t.TempDir(), "init")
	if err == nil || !strings.Contains(err.Error(), "found no iOS or Android app") {
		t.Fatalf("err = %v", err)
	}
}

// A repo that starts with one platform and adds the other later.
func TestInitAddPlatform(t *testing.T) {
	dir := fixture(t, "both")
	if _, err := tie(t, dir, "init", "--android", "missing"); err == nil {
		t.Fatal("--android with a missing path should fail")
	}
	// Start iOS-only: write the tie.json init would, without Android.
	if _, err := tie(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(filepath.Join(dir, "tie.json"))
	if err != nil {
		t.Fatal(err)
	}
	app := cfg.Apps["client"]
	app.Android = nil
	cfg.Apps["client"] = app
	data, _ := cfg.Marshal()
	os.WriteFile(filepath.Join(dir, "tie.json"), data, 0o644)

	out, err := tie(t, dir, "init")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfg, err = config.Load(filepath.Join(dir, "tie.json"))
	if err != nil {
		t.Fatal(err)
	}
	if a := cfg.Apps["client"]; a.IOS == nil || a.Android == nil || a.Android.Path != "android/app" {
		t.Fatalf("after --add android: %+v", cfg.Apps)
	}

	if _, err := tie(t, dir, "init"); err == nil || !strings.Contains(err.Error(), "already has iOS and Android apps") {
		t.Fatalf("init with both platforms: %v", err)
	}
}

func TestDoctorFindsProblems(t *testing.T) {
	dir := t.TempDir()
	out, err := tie(t, dir, "doctor")
	if !errors.Is(err, errSilent) || !strings.Contains(out, "run tie init") {
		t.Fatalf("no tie.json: %v\n%s", err, out)
	}

	os.WriteFile(filepath.Join(dir, "tie.json"), []byte(`{"version": 1, "apps": {"client": {
		"ios": {"id": "com.example.client", "path": "ios/Client"},
		"android": {"id": "com.example.client", "path": "android/app"}}}}`), 0o644)
	os.MkdirAll(filepath.Join(dir, "android", "app"), 0o755)
	out, err = tie(t, dir, "doctor", "--json")
	if !errors.Is(err, errSilent) {
		t.Fatalf("err = %v", err)
	}
	var res struct {
		OK     bool
		Checks []struct{ Status, Name, Detail, Fix string }
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if res.OK {
		t.Error("ok should be false")
	}
	var fails []string
	for _, c := range res.Checks {
		if c.Status == "fail" {
			fails = append(fails, c.Name+": "+c.Detail)
			if c.Fix == "" {
				t.Errorf("%s has no fix", c.Name)
			}
		}
	}
	want := []string{"client ios: path ios/Client doesn't exist", "client android: android/app has no build.gradle(.kts)"}
	if strings.Join(fails, "\n") != strings.Join(want, "\n") {
		t.Errorf("failures:\n%s\nwant:\n%s", strings.Join(fails, "\n"), strings.Join(want, "\n"))
	}
}

func TestCheckReportsFilesFromANewerTie(t *testing.T) {
	dir := fixture(t, "android-only")
	if _, err := tie(t, dir, "init"); err != nil {
		t.Fatal(err)
	}
	m := manifest.New()
	m.Files["app/src/main/res/values/tie_colors.xml"] = manifest.Entry{Owner: "colors", Hash: "sha256:x"}
	if err := m.Save(dir, "9.9.9"); err != nil {
		t.Fatal(err)
	}
	out, err := tie(t, dir, "check")
	if !errors.Is(err, errSilent) || !strings.Contains(out, "upgrade tie") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestCheckBadConfig(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "tie.json"), []byte(`{"version": 1, "apps": {}, "icon": {}}`), 0o644)
	_, err := tie(t, dir, "check")
	if err == nil || !strings.Contains(err.Error(), `unknown key "icon"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestUsage(t *testing.T) {
	var ue usageError
	for _, args := range [][]string{{"bogus"}, {"check", "--nope"}, {"doctor", "extra"}} {
		if _, err := tie(t, t.TempDir(), args...); !errors.As(err, &ue) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
	out, err := tie(t, t.TempDir(), "help")
	if err != nil || !strings.Contains(out, "tie init") {
		t.Errorf("help: %v\n%s", err, out)
	}
	out, err = tie(t, t.TempDir(), "--version", "--json")
	if err != nil || !strings.Contains(out, `"version"`) {
		t.Errorf("--version --json: %v\n%s", err, out)
	}
	// Each command has its own help, and the old commands name what replaced them.
	for cmd, want := range map[string]string{"sync": "Usage: tie sync", "bump": "Usage: tie bump", "import": "Usage: tie import"} {
		if out, err := tie(t, t.TempDir(), cmd, "--help"); err != nil || !strings.HasPrefix(out, want) {
			t.Errorf("%s --help: %v\n%s", cmd, err, out)
		}
		if out, err := tie(t, t.TempDir(), "help", cmd); err != nil || !strings.HasPrefix(out, want) {
			t.Errorf("help %s: %v\n%s", cmd, err, out)
		}
	}
	for old, want := range map[string]string{"versions": "tie sync versions", "strings": "tie sync strings", "icons": "tie import icons", "version": "tie --version"} {
		if _, err := tie(t, t.TempDir(), old); !errors.As(err, &ue) || !strings.Contains(err.Error(), want) {
			t.Errorf("tie %s: %v", old, err)
		}
	}
}

// twoIOSProjects makes a repo with two iOS projects, client/ and admin/, and one Android project.
func twoIOSProjects(t *testing.T) string {
	t.Helper()
	dir := fixture(t, "both")
	if err := os.Rename(filepath.Join(dir, "ios"), filepath.Join(dir, "client")); err != nil {
		t.Fatal(err)
	}
	admin := fixture(t, "both")
	yml := filepath.Join(admin, "ios", "project.yml")
	data, _ := os.ReadFile(yml)
	os.WriteFile(yml, []byte(strings.ReplaceAll(string(data), "com.example.client", "com.example.admin")), 0o644)
	if err := os.Rename(filepath.Join(admin, "ios"), filepath.Join(dir, "admin")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// --ios once for each project uses all of them.
func TestInitSeveralProjects(t *testing.T) {
	dir := twoIOSProjects(t)
	if _, err := tie(t, dir, "init", "--dry-run"); err == nil || !strings.Contains(err.Error(), "pass it once for each project") {
		t.Fatalf("init with two iOS projects: %v", err)
	}
	out, err := tie(t, dir, "init", "--ios", "client", "--ios", "admin")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfg, err := config.Load(filepath.Join(dir, "tie.json"))
	if err != nil {
		t.Fatal(err)
	}
	client, admin := cfg.Apps["client"], cfg.Apps["admin"]
	if client.IOS == nil || client.Android == nil || client.IOS.Path != "client/Client" {
		t.Errorf("client: %+v", client)
	}
	if admin.IOS == nil || admin.Android != nil || admin.IOS.Path != "admin/Client" {
		t.Errorf("admin: %+v", admin)
	}
}

// tie init --ios <path> adds a project's apps to an existing tie.json.
func TestInitAddProject(t *testing.T) {
	dir := twoIOSProjects(t)
	if out, err := tie(t, dir, "init", "--ios", "client"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := tie(t, dir, "init"); err == nil || !strings.Contains(err.Error(), "tie init --ios <path>") {
		t.Fatalf("init with both platforms: %v", err)
	}
	out, err := tie(t, dir, "init", "--ios", "admin", "--ios", "client")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "client/Client is already in tie.json, as app client") {
		t.Errorf("doesn't say client is already there:\n%s", out)
	}
	cfg, err := config.Load(filepath.Join(dir, "tie.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Apps) != 2 || cfg.Apps["admin"].IOS == nil || cfg.Apps["client"].Android == nil {
		t.Fatalf("apps: %+v", cfg.Apps)
	}
	if _, err := tie(t, dir, "init", "--ios", "admin"); err == nil || !strings.Contains(err.Error(), "nothing to add") {
		t.Fatalf("adding admin again: %v", err)
	}
}

// A project in a folder tie doesn't search is named, with the flag that uses it.
func TestInitNamesSkippedProjects(t *testing.T) {
	dir := fixture(t, "both")
	os.MkdirAll(filepath.Join(dir, "build"), 0o755)
	if err := os.Rename(filepath.Join(dir, "ios"), filepath.Join(dir, "build", "ios")); err != nil {
		t.Fatal(err)
	}
	out, err := tie(t, dir, "init", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	want := "build/ios/project.yml: not searched, because tie doesn't search build folders. If it's your app, run tie init --ios build/ios/project.yml"
	if !strings.Contains(out, want) {
		t.Errorf("no note on the skipped project:\n%s", out)
	}
}
