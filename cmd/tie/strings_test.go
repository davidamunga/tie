package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An Android app adopts tie strings: import keeps the R names, tie sync writes them, check passes.
func TestStringsImportAndroid(t *testing.T) {
	dir := fixture(t, "android-only")
	mustTie(t, dir, "init")
	out := mustTie(t, dir, "import", "strings")
	for _, want := range []string{"Imported 7 strings", "strings/en/app.json", "tie.json: added the strings block", "styled: a styled (HTML) string", "sort_orders: a <string-array>"} {
		if !strings.Contains(out, want) {
			t.Errorf("import doesn't say %q:\n%s", want, out)
		}
	}
	if got := readFile(t, dir, "app/src/main/res/values/strings.xml"); strings.Contains(got, "save_note") || !strings.Contains(got, "sort_orders") {
		t.Errorf("the hand-written file:\n%s", got)
	}
	mustTie(t, dir, "sync", "strings")
	base := readFile(t, dir, "app/src/main/res/values/tie_strings.xml")
	for _, want := range []string{`<string name="save_note">Save</string>`, `<string name="sync_progress">Synced %1$s of %2$s</string>`, `<item quantity="other">%1$d notes</item>`, `<string name="apostrophe">Don\'t lose your \"work\"</string>`} {
		if !strings.Contains(base, want) {
			t.Errorf("tie_strings.xml lacks %s:\n%s", want, base)
		}
	}
	if fr := readFile(t, dir, "app/src/main/res/values-fr/tie_strings.xml"); !strings.Contains(fr, `<item quantity="many">%1$d de notes</item>`) {
		t.Errorf("fr:\n%s", fr)
	}
	if out, err := tie(t, dir, "check"); strings.Contains(out, "tie_strings") {
		t.Errorf("check: %v\n%s", err, out)
	}

	// A source edit makes the files stale; an error in the source fails check with its key.
	writeFile(t, dir, "strings/en/app.json", strings.Replace(readFile(t, dir, "strings/en/app.json"), `"Save"`, `"Save it"`, 1))
	if out, _ := tie(t, dir, "check"); !strings.Contains(out, "values/tie_strings.xml  stale") || !strings.Contains(out, "run tie sync strings") {
		t.Errorf("stale:\n%s", out)
	}
	writeFile(t, dir, "strings/fr/app.json", `{"app": {"greeting": "Bonjour"}}`)
	if _, err := tie(t, dir, "check"); err == nil || !strings.Contains(err.Error(), "strings/fr/app.json app.greeting: drops {{arg1}}") {
		t.Errorf("source error: %v", err)
	}
	out, err := tie(t, dir, "sync", "strings", "--json")
	var all struct {
		Strings struct {
			Problems []struct{ Severity, File, Key, Detail string }
		}
	}
	jerr := json.Unmarshal([]byte(out), &all)
	res := all.Strings
	if jerr != nil || !errors.Is(err, errSilent) || len(res.Problems) == 0 || res.Problems[0].Severity != "fail" {
		t.Errorf("--json: %v %v\n%s", jerr, err, out)
	}
}

// Both platforms: import proposes matches, writes nothing else until --accept.
func TestStringsImportBoth(t *testing.T) {
	dir := fixture(t, "both")
	mustTie(t, dir, "init")
	out := mustTie(t, dir, "import", "strings")
	if !strings.Contains(out, "3 strings match on both platforms, 1 are Android only, 1 iOS only, 2 left where they are") {
		t.Errorf("report:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "strings", "en")); !os.IsNotExist(err) {
		t.Error("import wrote strings before --accept")
	}
	if strings.Contains(readFile(t, dir, "tie.json"), `"strings"`) {
		t.Error("import changed tie.json before --accept")
	}
	out = mustTie(t, dir, "import", "strings", "--accept")
	if !strings.Contains(out, `"Hello, %@!"`) || !strings.Contains(out, `tableName: "Tie"`) {
		t.Errorf("accept:\n%s", out)
	}
	mustTie(t, dir, "sync", "strings")
	catalog := readFile(t, dir, "ios/Client/Resources/Tie.xcstrings")
	for _, want := range []string{`"Hello, %@!" : {`, `"comment" : "Greets the user by name"`, `"value" : "Bonjour, %1$@ !"`, `"%lld notes" : {`, `"Welcome back" : {`} {
		if !strings.Contains(catalog, want) {
			t.Errorf("Tie.xcstrings lacks %s:\n%s", want, catalog)
		}
	}
	if strings.Contains(catalog, "Reminders") {
		t.Error("an Android-only string is in the iOS catalog")
	}
	android := readFile(t, dir, "android/app/src/main/res/values/tie_strings.xml")
	if !strings.Contains(android, `<string name="channel_name">Reminders</string>`) || strings.Contains(android, "Welcome") {
		t.Errorf("tie_strings.xml:\n%s", android)
	}
	out, _ = tie(t, dir, "doctor") // fails on the version wiring, which isn't this test's
	if !strings.Contains(out, "5 keys in 2 locales") || !strings.Contains(out, "android:localeConfig") {
		t.Errorf("doctor:\n%s", out)
	}
}

// A base locale that isn't the project's language fails check.
func TestStringsDevelopmentRegion(t *testing.T) {
	dir := fixture(t, "ios-only")
	mustTie(t, dir, "init")
	writeFile(t, dir, "strings/fr/app.json", `{"app": {"title": "Notes"}}`)
	cfg := readFile(t, dir, "tie.json")
	cfg = strings.Replace(cfg, `"versions"`, `"strings": {"source": "strings", "base": "fr", "ios": {"out": "Notes"}},
  "versions"`, 1)
	writeFile(t, dir, "tie.json", cfg)
	mustTie(t, dir, "sync", "versions")
	mustTie(t, dir, "sync", "strings")
	out, err := tie(t, dir, "check")
	if !errors.Is(err, errSilent) || !strings.Contains(out, "its development region is en, but strings.base is fr") {
		t.Errorf("check: %v\n%s", err, out)
	}
}

func TestStringsErrors(t *testing.T) {
	dir := fixture(t, "android-only")
	mustTie(t, dir, "init")
	if _, err := tie(t, dir, "sync", "strings"); err == nil || !strings.Contains(err.Error(), "no strings block") {
		t.Errorf("no block: %v", err)
	}
	var ue usageError
	if _, err := tie(t, dir, "import", "strings", "--area", "a.b"); !errors.As(err, &ue) {
		t.Errorf("bad area: %v", err)
	}
	if _, err := tie(t, dir, "import", "nope"); !errors.As(err, &ue) {
		t.Errorf("unknown command: %v", err)
	}
}
