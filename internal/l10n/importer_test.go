package l10n

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFromAndroidFormat(t *testing.T) {
	for _, tc := range []struct {
		in     string
		plural bool
		want   string
		err    string
	}{
		{"Hello, %1$s!", false, "Hello, {{arg1}}!", ""},
		{"%s and %s", false, "{{arg1}} and {{arg2}}", ""},
		{"Synced %1$d of %2$d", false, "Synced {{arg1}} of {{arg2}}", ""},
		{"%d notes in %2$s", true, "{{count}} notes in {{arg2}}", ""},
		{"100%%", false, "100%", ""},
		{"%.2f km", false, "", "%.2f"},
		{"{0} items", false, "", "{ or }"},
	} {
		got, err := fromAndroidFormat(tc.in, tc.plural)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%q: error %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestFromIOSFormat(t *testing.T) {
	for _, tc := range []struct {
		in     string
		plural bool
		want   string
		err    string
	}{
		{"Hello, %@!", false, "Hello, {{arg1}}!", ""},
		{"%2$@ by %1$@", false, "{{arg2}} by {{arg1}}", ""},
		{"%lld notes", true, "{{count}} notes", ""},
		{"%@ has %lld", true, "{{arg1}} has {{count}}", ""},
		{"Items: %lld", false, "", "number placeholder"},
		{"%.1f%%", false, "", "%.1f"},
	} {
		got, err := fromIOSFormat(tc.in, tc.plural)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%q: error %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestUnescapeAndroid(t *testing.T) {
	for in, want := range map[string]string{
		`Don\'t \"go\"`:      `Don't "go"`,
		`a\nb\tc\\d`:         "a\nb\tc\\d",
		`"  keep  spaces  "`: "  keep  spaces  ",
		"  squash\n  this ":  "squash this",
		`\u0020x\@`:          " x@",
	} {
		if got := unescapeAndroid(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Every locale folder ValuesDir writes reads back as its tag.
func TestQualifierTag(t *testing.T) {
	for _, tag := range []string{"en-US", "fr", "pt-BR", "zh-Hans", "es-419", "sr-Latn-RS"} {
		if got, ok := QualifierTag(ValuesDir(tag, "en-US"), "en-US"); !ok || got != tag {
			t.Errorf("%s: %s, %v", tag, got, ok)
		}
	}
	for _, d := range []string{"values-night", "values-v26", "values-sw600dp", "values-land"} {
		if tag, ok := QualifierTag(d, "en"); ok {
			t.Errorf("%s read as the locale %s", d, tag)
		}
	}
}

func TestCamel(t *testing.T) {
	for in, want := range map[string]string{"room_title": "roomTitle", "Room title": "roomTitle", "%@ · Joined %@": "joined", "Hello, %@!": "hello", "3 days": "s3Days", "%%": "s"} {
		if got := camel(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestRemoveAndroid(t *testing.T) {
	dir := t.TempDir()
	write := func(p, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755)
		os.WriteFile(filepath.Join(dir, p), []byte(s), 0o644)
	}
	write("res/values/strings.xml", `<resources>
    <!-- first -->
    <string name="a">A</string>
    <string name="ab">AB</string>
    <!-- about b -->
    <plurals name="b">
        <item quantity="other">%d</item>
    </plurals>
    <!-- kept -->
    <string name="c"/>
</resources>
`)
	write("res/values-fr/strings.xml", `<resources>
    <string name="a">Á</string>
</resources>
`)
	changed, err := RemoveAndroid(filepath.Join(dir, "res/values/strings.xml"), []string{"a", "b"})
	if err != nil || len(changed) != 2 {
		t.Fatalf("%v %v", changed, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "res/values/strings.xml"))
	want := `<resources>
    <string name="ab">AB</string>
    <!-- kept -->
    <string name="c"/>
</resources>
`
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	fr, _ := os.ReadFile(filepath.Join(dir, "res/values-fr/strings.xml"))
	if string(fr) != "<resources>\n</resources>\n" {
		t.Errorf("fr:\n%s", fr)
	}
}

// Both platforms: the same text is one key, the rest are platform keys, and names are kept.
func TestPlanImport(t *testing.T) {
	base := "en"
	android := []Native{
		{Platform: "android", Name: "save", Texts: map[string]map[string]string{"en": {"text": "Save"}, "fr": {"text": "Enregistrer"}}},
		{Platform: "android", Name: "channel_name", Texts: map[string]map[string]string{"en": {"text": "Reminders"}}},
	}
	ios := []Native{
		{Platform: "ios", Name: "Save", Comment: "the button", Texts: map[string]map[string]string{"en": {"text": "Save"}, "fr": {"text": "Sauver"}, "de": {"text": "Sichern"}}},
		{Platform: "ios", Name: "calls.title", Texts: map[string]map[string]string{"en": {"text": "Calls"}}},
	}
	planned, rep := PlanImport("app", base, ios, android, map[string]bool{"app.save": true})
	var got []string
	for _, p := range planned {
		got = append(got, p.Key+" android="+p.Android+" ios="+p.IOS+" fr="+p.Texts["fr"]["text"]+" de="+p.Texts["de"]["text"]+" comment="+p.Comment)
	}
	want := []string{
		"app.save2 android=save ios=Save fr=Enregistrer de=Sichern comment=the button",
		"android.app.channelName android=channel_name ios= fr= de= comment=",
		"ios.app.calls.title android= ios=calls.title fr= de= comment=",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(rep.Matches) != 1 || len(rep.AndroidOnly) != 1 || len(rep.IOSOnly) != 1 || strings.Join(rep.IOSCallSites, ",") != "Save,calls.title" {
		t.Errorf("report: %+v", rep)
	}

	// One platform: everything is shared, under the area.
	planned, _ = PlanImport("app", base, nil, android, map[string]bool{})
	if planned[0].Key != "app.save" || planned[1].Key != "app.channelName" || planned[0].Android != "save" {
		t.Errorf("one platform: %+v", planned)
	}
}

// What import writes reads back as the same catalog, with the native names.
func TestImportRoundTrip(t *testing.T) {
	root := t.TempDir()
	res := filepath.Join(root, "res")
	os.MkdirAll(filepath.Join(res, "values"), 0o755)
	os.MkdirAll(filepath.Join(res, "values-pl"), 0o755)
	os.WriteFile(filepath.Join(res, "values", "strings.xml"), []byte(`<resources>
    <string name="room_title">Room %1$s</string>
    <plurals name="people"><item quantity="one">%d person</item><item quantity="other">%d people</item></plurals>
</resources>`), 0o644)
	os.WriteFile(filepath.Join(res, "values-pl", "strings.xml"), []byte(`<resources>
    <plurals name="people"><item quantity="one">%d osoba</item><item quantity="few">%d osoby</item><item quantity="many">%d osób</item><item quantity="other">%d osoby</item></plurals>
</resources>`), 0o644)
	natives, _, err := ReadAndroid(filepath.Join(res, "values", "strings.xml"), "en-US")
	if err != nil {
		t.Fatal(err)
	}
	planned, _ := PlanImport("calls", "en-US", nil, natives, map[string]bool{})
	if _, err := WriteImport(filepath.Join(root, "src"), "calls", planned); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t, filepath.Join(root, "src"), "")
	cat, problems := Read(cfg)
	if cat == nil {
		t.Fatal(problems)
	}
	if cat.AndroidNames["calls.roomTitle"] != "room_title" || cat.AndroidNames["calls.people"] != "people" {
		t.Errorf("names: %v", cat.AndroidNames)
	}
	pl := string(AndroidXML(cat, cat.Locales[1], "src/"))
	if !strings.Contains(pl, `<item quantity="many">%1$d osób</item>`) {
		t.Errorf("pl:\n%s", pl)
	}
	// Writing the same strings again is refused, and changes nothing.
	if _, err := WriteImport(filepath.Join(root, "src"), "calls", planned); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Errorf("second import: %v", err)
	}
}
