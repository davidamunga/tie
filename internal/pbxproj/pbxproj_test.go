package pbxproj

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	src := `// !$*UTF8*$!
{
	a = 1; /* comment */
	"quoted key" = "line\nbreak \"q\" \\ \U00e9 \101";
	list = (x, "y z", (), );
	empty = {
	};
	data = <0fbd 7771>;
}`
	v, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"a":          "1",
		"quoted key": "line\nbreak \"q\" \\ é A",
		"list":       []any{"x", "y z", []any(nil)},
		"empty":      map[string]any{},
		"data":       "<0fbd 7771>",
	}
	got := v.(map[string]any)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestParseUnquotedPath(t *testing.T) {
	v, err := Parse([]byte(`{path = ../Shared/x_y+z/a.b:c-d;}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := v.(map[string]any)["path"]; got != "../Shared/x_y+z/a.b:c-d" {
		t.Errorf("path = %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{`{a = 1}`, `{a = "x;}`, `{a 1;}`, `(a b)`, `{a = 1;} extra`, `{`, `{a = (1,`} {
		_, err := Parse([]byte(src))
		if err == nil {
			t.Errorf("%q: want an error", src)
		} else if !strings.HasPrefix(err.Error(), "line ") {
			t.Errorf("%q: error %q has no line number", src, err)
		}
	}
}

func TestOpenFixture(t *testing.T) {
	p, err := Open("../../testdata/ios-only/Notes.xcodeproj")
	if err != nil {
		t.Fatal(err)
	}
	if p.DevelopmentRegion != "en" || !reflect.DeepEqual(p.KnownRegions, []string{"Base", "en"}) {
		t.Errorf("regions: %q %q", p.DevelopmentRegion, p.KnownRegions)
	}
	var apps []Target
	for _, tg := range p.Targets {
		if tg.IsApp() {
			apps = append(apps, tg)
		}
	}
	if len(p.Targets) != 2 || len(apps) != 1 || apps[0].Name != "Notes" {
		t.Fatalf("targets: %+v", p.Targets)
	}
	ids := map[string]string{}
	for _, c := range apps[0].Configs {
		ids[c.Name], _ = c.Setting("PRODUCT_BUNDLE_IDENTIFIER")
	}
	if ids["Debug"] != "com.example.notes.debug" || ids["Release"] != "com.example.notes" {
		t.Errorf("bundle ids: %v", ids)
	}
	if v, _ := apps[0].Configs[0].Setting("MARKETING_VERSION"); v != "1.2.0" {
		t.Errorf("MARKETING_VERSION = %q", v)
	}
	found := false
	for _, n := range p.FileNames {
		found = found || n == "Assets.xcassets"
	}
	if !found {
		t.Errorf("Assets.xcassets not in FileNames: %v", p.FileNames)
	}
}
