package l10n

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/davidamunga/tie/internal/config"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func testConfig(t *testing.T, src string, extra string) *config.Config {
	t.Helper()
	c, err := config.Parse([]byte(`{"version": 1, "apps": {"client": {
		"ios": {"id": "com.example.client", "path": "ios/Client"},
		"android": {"id": "com.example.client", "path": "android/app"}}},
		"strings": {"source": "src", "base": "en-US",
			"ios": {"out": "ios/Shared"` + extra + `},
			"android": {"out": "android/ui/src/main/res"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	c.Root, c.Path = filepath.Dir(src), filepath.Join(filepath.Dir(src), "tie.json")
	return c
}

func read(t *testing.T, cfg *config.Config) (*Catalog, []Problem) {
	t.Helper()
	cat, problems := Read(cfg)
	if cat == nil {
		t.Fatalf("Read failed: %v", problems)
	}
	return cat, problems
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *update {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, got, 0o644)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/l10n -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden file:\n%s", name, got)
	}
}

func TestGenerate(t *testing.T) {
	src, _ := filepath.Abs("testdata/src")
	for _, format := range []string{"", "strings"} {
		extra := ""
		if format != "" {
			extra = `, "format": "` + format + `"`
		}
		cfg := testConfig(t, src, extra)
		cat, problems := read(t, cfg)
		var warnings []string
		for _, p := range problems {
			warnings = append(warnings, p.String())
		}
		if format == "" {
			golden(t, "warnings.txt", []byte(strings.Join(warnings, "\n")+"\n"))
		}
		outs := Generate(cfg, cat)
		var paths []string
		for _, o := range outs {
			paths = append(paths, o.Path)
			if strings.HasPrefix(o.Path, "android/") && format != "" {
				continue // the same as with xcstrings
			}
			golden(t, strings.ReplaceAll(o.Path, "/", "_"), o.Data)
		}
		sort.Strings(paths)
		golden(t, "paths"+format+".txt", []byte(strings.Join(paths, "\n")+"\n"))
	}
}

// The catalog tie writes is the one Xcode would save: xcstringstool sync, which Xcode runs to save
// a catalog, rewrites it with one key added, and the rest is byte for byte the same.
func TestXcodeRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("xcrun"); err != nil {
		t.Skip("needs Xcode")
	}
	if err := exec.Command("xcrun", "--find", "xcstringstool").Run(); err != nil {
		t.Skip("needs xcstringstool")
	}
	src, _ := filepath.Abs("testdata/src")
	cfg := testConfig(t, src, "")
	cat, _ := read(t, cfg)
	locales := IOSLocales(cat, "en")
	dir := t.TempDir()
	file := filepath.Join(dir, "Tie.xcstrings")
	os.WriteFile(file, XCStrings(cat, locales), 0o644)

	swift := filepath.Join(dir, "Probe.swift")
	os.WriteFile(swift, []byte(`import Foundation
let probe = NSLocalizedString("zz.tie.probe", tableName: "Tie", comment: "")
`), 0o644)
	if out, err := exec.Command("xcrun", "xcstringstool", "extract", swift, "--legacy-localizable-strings", "--output-directory", dir).CombinedOutput(); err != nil {
		t.Fatalf("extract: %v\n%s", err, out)
	}
	if out, err := exec.Command("xcrun", "xcstringstool", "sync", file, "--stringsdata", filepath.Join(dir, "Probe-swift.stringsdata"), "--skip-marking-strings-stale").CombinedOutput(); err != nil {
		t.Fatalf("sync: %v\n%s", err, out)
	}
	got, _ := os.ReadFile(file)

	// What tie would write with the probe in it, as Xcode adds it: an empty entry.
	var doc map[string]any
	json.Unmarshal(XCStrings(cat, locales), &doc)
	want := toObj(doc)
	want["strings"].(obj)["zz.tie.probe"] = obj{}
	if exp := encodeXcode(want); !bytes.Equal(got, exp) {
		t.Errorf("Xcode saved the catalog differently.\nXcode:\n%s\ntie:\n%s", got, exp)
	}

	// And it compiles, with the plurals in a stringsdict.
	out := filepath.Join(dir, "out")
	if b, err := exec.Command("xcrun", "xcstringstool", "compile", file, "--output-directory", out).CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, b)
	}
	for _, f := range []string{"en.lproj/Tie.strings", "en.lproj/Tie.stringsdict", "pl.lproj/Tie.stringsdict", "zh-Hans.lproj/Tie.stringsdict"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("compile didn't write %s", f)
		}
	}
}

func toObj(m map[string]any) obj {
	out := obj{}
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			out[k] = toObj(v)
		default:
			out[k] = v
		}
	}
	return out
}

func TestEncodeXcode(t *testing.T) {
	got := string(encodeXcode(obj{"b": "x/y é \"q\" \\ \t\n\x01 <&>", "B": obj{}, "a": obj{"z": "1", "_": "2"}}))
	want := "{\n  \"B\" : {\n\n  },\n  \"a\" : {\n    \"_\" : \"2\",\n    \"z\" : \"1\"\n  },\n  \"b\" : \"x/y é \\\"q\\\" \\\\ \\t\\n\\u0001 <&>\"\n}"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestValuesDir(t *testing.T) {
	for tag, want := range map[string]string{"en-US": "values", "fr": "values-fr", "pt-BR": "values-pt-rBR", "zh-Hans": "values-b+zh+Hans", "es-419": "values-b+es+419", "sr-Latn-RS": "values-b+sr+Latn+RS"} {
		if got := ValuesDir(tag, "en-US"); got != want {
			t.Errorf("%s: %s, want %s", tag, got, want)
		}
	}
}

func TestIOSLocales(t *testing.T) {
	cat := &Catalog{Base: "en-US", Locales: []*Locale{{Tag: "en-US"}, {Tag: "pt-BR"}}}
	for dev, want := range map[string]string{"en": "en", "en-US": "en-US", "fr": "en-US", "": "en-US"} {
		if got := IOSLocales(cat, dev)["en-US"]; got != want {
			t.Errorf("developmentRegion %q: base is %s, want %s", dev, got, want)
		}
	}
}

// Each mistake in a source is an error naming the file and the key.
func TestSourceErrors(t *testing.T) {
	cases := []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"en-US/a.json": `{"a": {"x": "{{n, number}}"}}`}, "src/en-US/a.json a.x: {{n, number}}: format hints"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "$t(a.y)"}}`}, "nesting"},
		{map[string]string{"en-US/a.json": `{"a": {"x_ordinal_one": "1st"}}`}, "ordinal"},
		{map[string]string{"en-US/a.json": `{"a": {"x_one": "one"}}`}, "src/en-US/a.json a.x: a plural needs x_other"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "a", "x_other": "b"}}`}, "both a text and plural forms"},
		{map[string]string{"en-US/a.json": `{"a": {"x": 3}}`}, "a.x: a value is a string"},
		{map[string]string{"en-US/a.json": `{"a": {"x": ["a"]}}`}, "arrays aren't supported"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "a", "x": "b"}}`}, "a.x: twice"},
		{map[string]string{"en-US/a.json": `{"b": {"x": "a"}}`}, "keys in a.json sit under a"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "{oops}"}}`}, "a brace"},
		{map[string]string{"en-US/a.json": `{"a": {"x": ""}}`}, "a.x: empty"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "X"}}`, "fr/a.json": `{"a": {"y": "Y"}}`}, "src/fr/a.json a.y: not a key in en-US"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "Hi {{name}}"}}`, "fr/a.json": `{"a": {"x": "Salut"}}`}, "drops {{name}}"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "Hi"}}`, "fr/a.json": `{"a": {"x": "Salut {{name}}"}}`}, "{{name}} isn't a placeholder"},
		{map[string]string{"en-US/a.json": `{"a": {"b_c": "1", "b": {"c": "2"}}}`}, "gives the Android resource name a_b_c, like a.b.c"},
		{map[string]string{"en-US/a.json": `{"a": {"x-y": "1"}}`}, "Android rejects"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "1"}}`, "keys/android.json": `{"a.x": "9lives"}`}, "change it in keys/android.json"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "1"}}`, "comments/a.json": `{"a.y": "?"}`}, "src/comments/a.json a.y: not a key"},
		{map[string]string{"en-US/ios.json": `{"ios": {"infoPlist": {"camera": "x"}}}`}, "end with the Info.plist key, e.g."},
		{map[string]string{"en-US/ios.json": `{"ios": {"infoPlist": {"faceIdUsage": "x"}}}`}, "rename it ios.infoPlist.NSFaceIDUsageDescription"},
		{map[string]string{"en-US/a.json": `{"a": {"x": "1"}}`, "EN/a.json": `{}`}, "BCP 47"},
		{map[string]string{"fr/a.json": `{}`}, "the base locale's folder is missing"},
	}
	for _, tc := range cases {
		root := t.TempDir()
		for p, s := range tc.files {
			full := filepath.Join(root, "src", p)
			os.MkdirAll(filepath.Dir(full), 0o755)
			os.WriteFile(full, []byte(s), 0o644)
		}
		cfg := testConfig(t, filepath.Join(root, "src"), "")
		cat, problems := Read(cfg)
		var all []string
		for _, p := range problems {
			if p.Severity == Fail {
				all = append(all, p.String()+" "+p.Fix)
			}
		}
		if cat != nil || !strings.Contains(strings.Join(all, "\n"), tc.want) {
			t.Errorf("%v: want %q, got %q", tc.files, tc.want, all)
		}
	}
}
