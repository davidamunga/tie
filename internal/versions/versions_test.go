package versions

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/davidamunga/tie/internal/config"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"1.4.0": "", "0.0.1": "", "2099.999.999": ""} {
		if _, err := Parse(in); (err != nil) != (want != "") {
			t.Errorf("Parse(%q): %v", in, err)
		}
	}
	for _, in := range []string{"1.4", "v1.4.0", "1.4.0-beta.1", "01.4.0", "1.4.0.1", "", "2100.0.0", "1.1000.0"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q): want an error", in)
		}
	}
}

func TestBuildAndBump(t *testing.T) {
	v, _ := Parse("1.4.2")
	if v.Build() != 1_004_002 {
		t.Errorf("Build = %d", v.Build())
	}
	for part, want := range map[string]string{"major": "2.0.0", "minor": "1.5.0", "patch": "1.4.3"} {
		got, err := v.Bump(part)
		if err != nil || got.String() != want {
			t.Errorf("bump %s = %s, %v", part, got, err)
		}
	}
	if _, err := v.Bump("micro"); err == nil {
		t.Error("bump micro: want an error")
	}
	top, _ := Parse("1.999.0")
	if _, err := top.Bump("minor"); err == nil {
		t.Error("bumping past 999: want an error")
	}
	// The largest version still fits Google Play's versionCode limit.
	max, _ := Parse("2099.999.999")
	if max.Build() > 2_100_000_000 {
		t.Errorf("largest build %d is over Google Play's limit", max.Build())
	}
}

func TestLenient(t *testing.T) {
	for in, want := range map[string]string{"1.0": "1.0.0", "3": "3.0.0", "1.2.3": "1.2.3"} {
		if v, ok := Lenient(in); !ok || v.String() != want {
			t.Errorf("Lenient(%q) = %s, %v", in, v, ok)
		}
	}
	if _, ok := Lenient("1.0 beta"); ok {
		t.Error("Lenient accepted 1.0 beta")
	}
}

func testConfig(t *testing.T, root string) *config.Config {
	t.Helper()
	c, err := config.Parse([]byte(`{"version": 1, "apps": {
		"client": {"ios": {"id": "com.example.client", "path": "ios/Client"}, "android": {"id": "com.example.client", "path": "android/app"}},
		"admin": {"android": {"id": "com.example.admin", "path": "android/admin"}}},
		"versions": {"source": "versions.json"}}`))
	if err != nil {
		t.Fatal(err)
	}
	c.Root, c.Path = root, filepath.Join(root, "tie.json")
	return c
}

func TestSource(t *testing.T) {
	cfg := testConfig(t, t.TempDir())
	if _, err := Load(cfg); err == nil || !strings.Contains(err.Error(), "tie versions import") {
		t.Fatalf("missing file: %v", err)
	}
	good := `{"client": {"ios": "1.4.0", "android": "1.3.2"}, "admin": {"android": "0.1.0"}}`
	set, err := parse(cfg, []byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if set["client"].IOS.String() != "1.4.0" || set["admin"].IOS != nil {
		t.Errorf("set = %+v", set)
	}
	want := "{\n  \"admin\": { \"android\": \"0.1.0\" },\n  \"client\": { \"ios\": \"1.4.0\", \"android\": \"1.3.2\" }\n}\n"
	if got := string(set.Marshal()); got != want {
		t.Errorf("Marshal:\n%s\nwant:\n%s", got, want)
	}
	again, err := parse(cfg, set.Marshal())
	if err != nil || again["client"].Android.String() != "1.3.2" {
		t.Errorf("round trip: %v", err)
	}

	// A platform an app doesn't have here (versions.json shared with the other platform's repo)
	// is kept, and written back as it was.
	shared, err := parse(cfg, []byte(`{"client": {"ios": "1.4.0", "android": "1.3.2"}, "admin": {"ios": "1.0.0", "android": "0.1.0"}}`))
	if err != nil || shared["admin"].IOS != nil {
		t.Fatalf("shared: %v %+v", err, shared)
	}
	if got := string(shared.Marshal()); !strings.Contains(got, `"admin": { "ios": "1.0.0", "android": "0.1.0" }`) {
		t.Errorf("shared Marshal:\n%s", got)
	}

	for in, msg := range map[string]string{
		`{"client": {"ios": "1.4.0", "android": "1.3.2"}}`:                                                "admin has no versions",
		`{"client": {"ios": "1.4.0"}, "admin": {"android": "0.1.0"}}`:                                     "client has no Android version",
		`{"client": {"ios": "1.4.0", "android": "1.3.2"}, "admin": {"android": "0.1.0", "ios": "1.0"}}`:   "admin.ios",
		`{"client": {"ios": "1.4", "android": "1.3.2"}, "admin": {"android": "0.1.0"}}`:                   "client.ios",
		`{"client": {"ios": "1.4.0", "android": "1.3.2", "web": "1.0.0"}, "admin": {"android": "0.1.0"}}`: "client.web: unknown key",
		`{"client": {"ios": "1.4.0", "android": "1.3.2"}, "admin": {"android": "0.1.0"}, "x": {}}`:        "x isn't an app",
		`[]`: "expected",
	} {
		if _, err := parse(cfg, []byte(in)); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%s: error %v, want %q", in, err, msg)
		}
	}
}

func TestChangesetsSource(t *testing.T) {
	root := t.TempDir()
	cfg := testConfig(t, root)
	cfg.Versions.Source = Changesets
	write(t, root, "versions/client-ios/package.json", `{"name": "x", "version": "2.0.0"}`)
	write(t, root, "versions/client-android/package.json", `{"version": "2.0.1"}`)
	if _, err := Load(cfg); err == nil || !strings.Contains(err.Error(), "versions/admin-android/package.json") {
		t.Fatalf("missing package: %v", err)
	}
	write(t, root, "versions/admin-android/package.json", `{"version": "0.3.0"}`)
	set, err := Load(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if set["client"].Android.String() != "2.0.1" {
		t.Errorf("set = %+v", set)
	}
	if err := set.Save(cfg); err == nil {
		t.Error("saving a Changesets source should fail")
	}
	outs := Generate(cfg, set)
	if !strings.Contains(string(outs[0].Data), "versions/") || !strings.Contains(string(outs[0].Data), "changeset") {
		t.Errorf("header doesn't name the source:\n%s", outs[0].Data)
	}
}

func TestGenerate(t *testing.T) {
	cfg := testConfig(t, t.TempDir())
	set, _ := parse(cfg, []byte(`{"client": {"ios": "1.4.0", "android": "1.3.2"}, "admin": {"android": "0.1.0"}}`))
	outs := Generate(cfg, set)
	got := map[string]string{}
	for _, o := range outs {
		got[o.Path] = string(o.Data)
	}
	if len(got) != 3 {
		t.Fatalf("outputs: %v", got)
	}
	if s := got["ios/Client/Version.xcconfig"]; !strings.Contains(s, "MARKETING_VERSION = 1.4.0\nCURRENT_PROJECT_VERSION = 1004000\n") || !strings.HasPrefix(s, "// Generated by tie") {
		t.Errorf("xcconfig:\n%s", s)
	}
	if s := got["android/app/version.properties"]; !strings.Contains(s, "versionName=1.3.2\nversionCode=1003002\n") || !strings.HasPrefix(s, "# Generated by tie") {
		t.Errorf("properties:\n%s", s)
	}
}

// --- lint ---

func write(t *testing.T, root, p, s string) {
	t.Helper()
	full := filepath.Join(root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyFixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", name)
	dst := t.TempDir()
	filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		data, _ := os.ReadFile(p)
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
	return dst
}

func load(t *testing.T, root, tieJSON string) *config.Config {
	t.Helper()
	write(t, root, "tie.json", tieJSON)
	cfg, err := config.Load(filepath.Join(root, "tie.json"))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func summary(ps []Problem) string {
	var lines []string
	for _, p := range ps {
		s := "fail"
		if p.Severity == Warn {
			s = "warn"
		}
		if p.InCheck {
			s += "+check"
		}
		where := p.File
		if p.Line > 0 {
			where += ":" + strconv.Itoa(p.Line)
		}
		lines = append(lines, s+" "+where+" "+p.Detail)
	}
	return strings.Join(lines, "\n")
}

func TestLintXcodeprojWithVersionSettings(t *testing.T) {
	root := copyFixture(t, "ios-only")
	cfg := load(t, root, `{"version": 1, "apps": {"notes": {"ios": {"id": "com.example.notes", "path": "Notes"}}}, "versions": {"source": "versions.json"}}`)
	got := summary(Lint(cfg))
	want := strings.Join([]string{
		"fail+check Notes.xcodeproj target Notes sets MARKETING_VERSION = 1.2.0 (Debug, Release), which overrides Version.xcconfig",
		"fail+check Notes.xcodeproj target Notes sets CURRENT_PROJECT_VERSION = 7 (Debug, Release), which overrides Version.xcconfig",
		"fail Notes.xcodeproj target Notes doesn't use Notes/Version.xcconfig (Debug, Release)",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

const xcodegenApp = `name: Client
configs:
  Debug: debug
  Release: release
targets:
  Client:
    type: application
    platform: iOS
    sources: [Client]
%s    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: com.example.client
%s
  Widget:
    type: app-extension
    platform: iOS
    sources: [Widget]
%s    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: com.example.client.widget
  Tests:
    type: bundle.unit-test
    platform: iOS
    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: com.example.client.tests
        MARKETING_VERSION: 1.0.0
`

const clientJSON = `{"version": 1, "apps": {"client": {"ios": {"id": "com.example.client", "path": "ios/Client"}}}, "versions": {"source": "versions.json"}}`

func TestLintXcodeGenWired(t *testing.T) {
	root := t.TempDir()
	files := "    configFiles:\n      Debug: Client/Version.xcconfig\n      Release: Client/Version.xcconfig\n"
	write(t, root, "ios/project.yml", sprintf(xcodegenApp, files, "", "    configFiles:\n      Debug: Widget/Widget.xcconfig\n      Release: Widget/Widget.xcconfig\n"))
	write(t, root, "ios/Widget/Widget.xcconfig", "#include \"../Client/Version.xcconfig\"\n")
	cfg := load(t, root, clientJSON)
	if got := summary(Lint(cfg)); got != "" {
		t.Errorf("a wired project has problems:\n%s", got)
	}
}

func TestLintXcodeGenProblems(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ios/project.yml", sprintf(xcodegenApp,
		"    configFiles:\n      Debug: Client/Base.xcconfig\n      Release: Client/Base.xcconfig\n",
		"      configs:\n        Release:\n          CURRENT_PROJECT_VERSION: \"12\"\n    info:\n      path: Client/Info.plist\n      properties:\n        CFBundleShortVersionString: \"2.0\"",
		""))
	write(t, root, "ios/Client/Base.xcconfig", "OTHER = 1\nMARKETING_VERSION = 3.0\nCURRENT_PROJECT_VERSION = $(inherited)\n")
	write(t, root, "ios/Client/Info.plist", "<plist>\n<dict>\n\t<key>CFBundleVersion</key>\n\t<string>5</string>\n</dict>\n</plist>\n")
	cfg := load(t, root, clientJSON)
	ps := Lint(cfg)
	want := strings.Join([]string{
		"fail+check ios/project.yml target Client sets CURRENT_PROJECT_VERSION = 12 (Release), which overrides Version.xcconfig",
		"fail+check ios/project.yml target Client's Info.plist properties set CFBundleShortVersionString = 2.0",
		"fail+check ios/Client/Info.plist:3 sets CFBundleVersion to 5",
		"fail+check ios/Client/Base.xcconfig:2 sets MARKETING_VERSION = 3.0, which overrides Version.xcconfig",
		"fail ios/project.yml target Client doesn't use ios/Client/Version.xcconfig (Debug, Release)",
		"fail ios/project.yml target Widget doesn't use ios/Client/Version.xcconfig (Debug, Release)",
	}, "\n")
	if got := summary(ps); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, p := range ps {
		if p.Fix == "" {
			t.Errorf("%s: no fix", p.Detail)
		}
		if strings.Contains(p.Detail, "Client doesn't use") && p.Fix != `add #include "Version.xcconfig" to ios/Client/Base.xcconfig` {
			t.Errorf("fix for an existing xcconfig: %s", p.Fix)
		}
		if strings.Contains(p.Detail, "Widget doesn't use") && !strings.Contains(p.Fix, "configFiles: {Debug: Client/Version.xcconfig, Release: Client/Version.xcconfig}") {
			t.Errorf("fix for no xcconfig: %s", p.Fix)
		}
	}
}

func TestLintAndroid(t *testing.T) {
	root := copyFixture(t, "android-only")
	write(t, root, "build-logic/convention/src/main/kotlin/App.kt", `fun x() {
    defaultConfig {
        versionName = "9.9.9" // every app
    }
}`)
	cfg := load(t, root, `{"version": 1, "apps": {"notes": {"android": {"id": "com.example.notes", "path": "app"}}}, "versions": {"source": "versions.json"}}`)
	want := strings.Join([]string{
		"fail+check app/build.gradle.kts:13 sets versionCode = 7, not tie's version",
		`fail+check app/build.gradle.kts:14 sets versionName = "1.2.0", not tie's version`,
		"fail app/build.gradle.kts doesn't read version.properties",
		`warn build-logic/convention/src/main/kotlin/App.kt:3 sets versionName = "9.9.9" for the modules that apply it, which can override tie's version`,
	}, "\n")
	if got := summary(Lint(cfg)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// With tie's lines in place of the literals, nothing is left but the convention plugin.
	p := filepath.Join(root, "app", "build.gradle.kts")
	data, _ := os.ReadFile(p)
	s := strings.Replace(string(data), "        versionCode = 7\n        versionName = \"1.2.0\"\n", "", 1)
	s = strings.Replace(s, "}\n\nandroid {", "}\n\n"+GradleSnippet(true)+"\nandroid {", 1)
	os.WriteFile(p, []byte(s), 0o644)
	if got := summary(Lint(cfg)); !strings.HasPrefix(got, "warn build-logic") || strings.Contains(got, "fail") {
		t.Errorf("after setup:\n%s", got)
	}
}

func TestCurrent(t *testing.T) {
	root := copyFixture(t, "ios-only")
	cfg := load(t, root, `{"version": 1, "apps": {"notes": {"ios": {"id": "com.example.notes", "path": "Notes"}}}, "versions": {"source": "versions.json"}}`)
	set, notes := Current(cfg)
	if set["notes"].IOS.String() != "1.2.0" || len(notes) != 0 {
		t.Errorf("ios-only: %+v %v", set["notes"], notes)
	}

	root = copyFixture(t, "android-only")
	p := filepath.Join(root, "app", "build.gradle.kts")
	data, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(strings.Replace(string(data), `"1.2.0"`, `"2.1"`, 1), "versionCode = 7", "versionCode = 2147000000", 1)), 0o644)
	cfg = load(t, root, `{"version": 1, "apps": {"notes": {"android": {"id": "com.example.notes", "path": "app"}}}, "versions": {"source": "versions.json"}}`)
	set, notes = Current(cfg)
	if set["notes"].Android.String() != "2.1.0" {
		t.Errorf("android: %+v", set["notes"])
	}
	if len(notes) != 2 || !strings.Contains(notes[0], "written as 2.1.0") || !strings.Contains(notes[1], "build numbers to go up") {
		t.Errorf("notes: %q", notes)
	}
}

func sprintf(format string, a ...any) string {
	for _, x := range a {
		format = strings.Replace(format, "%s", x.(string), 1)
	}
	return format
}
