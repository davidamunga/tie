package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/manifest"
)

// The end-to-end fixtures in testdata/e2e are one Notes app whose iOS project is defined three
// ways, each with the same Android app, plus two one-platform repos sharing a source folder. Every
// one runs the whole sequence a user would, from tie init to tie check, and the outputs are
// compared with testdata/e2e/<fixture>.golden (rewrite with go test ./cmd/tie -update). CI also
// builds them with xcodebuild and Gradle: scripts/build-fixtures.sh.

func TestEndToEnd(t *testing.T) {
	for _, name := range []string{"xcodegen", "tuist", "xcodeproj"} {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, filepath.Join("e2e", name))
			mustTie(t, dir, "init")
			cfg := readFile(t, dir, "tie.json")
			for _, want := range []string{`"source": "strings"`, `"base": "en-US"`, `"source": "icons"`, `"source": "versions.json"`} {
				if !strings.Contains(cfg, want) {
					t.Errorf("init didn't find the sources: tie.json has no %s\n%s", want, cfg)
				}
			}
			runAll(t, dir)
			golden(t, filepath.Join("e2e", name+".golden"), listing(t, dir))
			checkCatches(t, dir)
		})
	}
}

// TestEndToEndSplit is iOS and Android in separate repos, with strings, icons and versions in a
// shared/ folder that each repo checks out (a git submodule in real life).
func TestEndToEndSplit(t *testing.T) {
	src := fixture(t, filepath.Join("e2e", "split"))
	var out bytes.Buffer
	for _, repo := range []string{"notes-ios", "notes-android"} {
		dir := filepath.Join(src, repo)
		copyDir(t, filepath.Join(src, "shared"), filepath.Join(dir, "shared"))
		runAll(t, dir)
		fmt.Fprintf(&out, "#### %s\n\n", repo)
		out.Write(listing(t, dir))
	}
	golden(t, filepath.Join("e2e", "split.golden"), out.Bytes())

	// A bump in one repo changes only its platform's version in the shared file, so the other
	// repo's version survives it.
	ios := filepath.Join(src, "notes-ios")
	mustTie(t, ios, "bump", "notes", "minor")
	if got := readFile(t, ios, "shared/versions.json"); !strings.Contains(got, `"notes": { "ios": "2.4.0", "android": "2.3.0" }`) {
		t.Errorf("after an iOS bump, shared/versions.json is\n%s", got)
	}
	mustTie(t, ios, "check")
}

// runAll runs what a user runs after init, then check, which must pass.
func runAll(t *testing.T, dir string) {
	t.Helper()
	for _, cmd := range []string{"sync", "check", "doctor"} {
		mustTie(t, dir, cmd)
	}
}

// checkCatches changes a source, then hand-edits an output, and checks that tie check fails on
// each, names the file and the fix, and says the same with --json.
func checkCatches(t *testing.T, dir string) {
	t.Helper()
	const tieStrings = "android/app/src/main/res/values/tie_strings.xml"
	for _, c := range []struct {
		name   string
		change func()
		path   string
		status gen.Status
		fix    string
	}{
		{"source change", func() {
			edit(t, dir, "strings/en-US/app.json", `"Save"`, `"Save note"`)
		}, tieStrings, gen.Stale, "tie sync strings"},
		{"hand edit", func() {
			edit(t, dir, "ios/Notes/Version.xcconfig", "2.3.0", "2.3.1")
		}, "ios/Notes/Version.xcconfig", gen.Edited, "tie sync versions"},
	} {
		c.change()
		out, err := tie(t, dir, "check")
		if err == nil || !strings.Contains(out, "✗ "+c.path) || !strings.Contains(out, c.fix) {
			t.Errorf("%s: check said (%v)\n%s", c.name, err, out)
		}
		out, _ = tie(t, dir, "check", "--json")
		var res struct {
			OK    bool
			Files []gen.Change
		}
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			t.Fatalf("%s: check --json: %v\n%s", c.name, err, out)
		}
		found := false
		for _, f := range res.Files {
			if f.Path == c.path && f.Status == c.status && strings.Contains(f.Fix, c.fix) {
				found = true
			}
		}
		if res.OK || !found {
			t.Errorf("%s: check --json has no %s %s\n%s", c.name, c.status, c.path, out)
		}
		// The fix check names puts it right.
		mustTie(t, dir, append(strings.Fields(c.fix)[1:], "--force")...)
		mustTie(t, dir, "check")
	}
}

// listing is the golden form of a repo after tie ran: tie.json, then every file tie wrote, by
// path, with its owner; text in full, PNGs as their size and a hash of their pixels.
func listing(t *testing.T, dir string) []byte {
	t.Helper()
	var b bytes.Buffer
	fmt.Fprintf(&b, "== tie.json\n%s\n", readFile(t, dir, "tie.json"))
	m, err := manifest.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range config.SortedKeys(m.Files) {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "== %s (%s)\n", p, m.Files[p].Owner)
		if filepath.Ext(p) != ".png" {
			b.Write(data)
			b.WriteString("\n")
			continue
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		h, _ := gen.Hash(gen.PNG, data)
		fmt.Fprintf(&b, "png %d×%d pixels %s\n\n", cfg.Width, cfg.Height, h)
	}
	return b.Bytes()
}

func edit(t *testing.T, dir, rel, old, new string) {
	t.Helper()
	s := readFile(t, dir, rel)
	if !strings.Contains(s, old) {
		t.Fatalf("%s has no %q", rel, old)
	}
	writeFile(t, dir, rel, strings.Replace(s, old, new, 1))
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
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
}

// TestAdoptOnePlatformApp adopts tie in an existing Android-only app, one step at a time as the
// README's adoption section describes, each step leaving tie check passing; then adds an iOS app.
func TestAdoptOnePlatformApp(t *testing.T) {
	dir := fixture(t, "android-only")

	// 1. init: tie.json and versions.json from the project; check says what still sets the version.
	mustTie(t, dir, "init")
	out, err := tie(t, dir, "check")
	if err == nil || !strings.Contains(out, "app/build.gradle.kts:13  overridden: sets versionCode = 7") {
		t.Fatalf("check after init (%v):\n%s", err, out)
	}

	// 2. Do what tie doctor says: delete the literals, add its lines.
	var setup struct{ Steps []struct{ File, Code string } }
	out, _ = tie(t, dir, "doctor", "--json") // fails until the steps are done
	if err := json.Unmarshal([]byte(out), &setup); err != nil {
		t.Fatal(err)
	}
	gradle := readFile(t, dir, "app/build.gradle.kts")
	gradle = strings.Replace(gradle, "        versionCode = 7\n", "", 1)
	gradle = strings.Replace(gradle, "        versionName = \"1.2.0\"\n", "", 1)
	for _, s := range setup.Steps {
		if s.File == "app/build.gradle.kts" && s.Code != "" {
			i := strings.Index(gradle, "}\n") + 2 // after the plugins block
			gradle = gradle[:i] + "\n" + s.Code + gradle[i:]
		}
	}
	writeFile(t, dir, "app/build.gradle.kts", gradle)
	mustTie(t, dir, "sync", "versions")
	mustTie(t, dir, "check")
	if out := mustTie(t, dir, "doctor"); strings.Contains(out, "✗") {
		t.Errorf("doctor after versions setup:\n%s", out)
	}

	// 3. Strings: import, and the hand-written strings.xml keeps only what tie doesn't write.
	mustTie(t, dir, "import", "strings")
	mustTie(t, dir, "sync", "strings")
	mustTie(t, dir, "check")
	if res := readFile(t, dir, "app/src/main/res/values/strings.xml"); !strings.Contains(res, `name="sort_orders"`) || strings.Contains(res, `name="app_name"`) {
		t.Errorf("strings.xml after import:\n%s", res)
	}

	// 4. Icons: import, then a badge on debug builds.
	mustTie(t, dir, "import", "icons")
	addBadges(t, dir)
	mustTie(t, dir, "sync", "icons")
	mustTie(t, dir, "check")

	// 5. Later, an iOS app: init --add, its version, and the shared strings appear on iOS at once.
	copyDir(t, filepath.Join("..", "..", "testdata", "e2e", "xcodegen", "ios"), filepath.Join(dir, "ios"))
	mustTie(t, dir, "init")
	edit(t, dir, "versions.json", `"android": "1.2.0"`, `"ios": "1.2.0", "android": "1.2.0"`)
	runAll(t, dir)
	if xc := readFile(t, dir, "ios/Notes/Resources/Tie.xcstrings"); !strings.Contains(xc, `"app.saveNote"`) {
		t.Errorf("the iOS app has no shared strings:\n%s", xc)
	}
}

// Removing a block from tie.json leaves its files behind until its command runs: check fails on
// them, and the command deletes them.
func TestRemovedBlock(t *testing.T) {
	dir := fixture(t, filepath.Join("e2e", "xcodegen"))
	mustTie(t, dir, "init")
	runAll(t, dir)
	var cfg map[string]any
	json.Unmarshal([]byte(readFile(t, dir, "tie.json")), &cfg)
	delete(cfg, "strings")
	data, _ := json.MarshalIndent(cfg, "", "  ")
	writeFile(t, dir, "tie.json", string(data))

	out, err := tie(t, dir, "check")
	if err == nil || !strings.Contains(out, "ios/Notes/Resources/Tie.xcstrings  extra: tie.json has no strings block now") || !strings.Contains(out, "run tie sync strings to delete it") {
		t.Errorf("check (%v):\n%s", err, out)
	}
	out = mustTie(t, dir, "sync", "strings")
	if !strings.Contains(out, "removed the files it wrote") {
		t.Errorf("strings:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "ios/Notes/Resources/Tie.xcstrings")); !os.IsNotExist(err) {
		t.Errorf("Tie.xcstrings is still there: %v", err)
	}
	mustTie(t, dir, "check")
	if _, err := tie(t, dir, "sync", "strings"); err == nil || !strings.Contains(err.Error(), "no strings block") {
		t.Errorf("strings with nothing to remove: %v", err)
	}
}
