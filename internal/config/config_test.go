package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const full = `{
  "version": 1,
  "apps": {
    "client": {
      "ios": {
        "id": "com.example.client",
        "path": "ios/Apps/Client",
        "assets": "ios/Apps/Client/Assets.xcassets",
        "configurations": {"Debug": {"idSuffix": ".debug", "badge": "debug"}, "Release": {}}
      },
      "android": {
        "id": "com.example.client",
        "path": "android/app",
        "buildTypes": {"debug": {"idSuffix": ".debug", "badge": "debug"}, "release": {}}
      }
    }
  },
  "strings": {
    "source": "strings",
    "base": "en-US",
    "ios": {"out": "ios/Shared", "format": "xcstrings", "table": "Tie"},
    "android": {"out": "android/ui/src/main/res", "file": "tie_strings.xml"}
  },
  "versions": {"source": "versions.json"},
  "icons": {"source": "icons", "badges": {"debug": {"label": "DEBUG", "color": "#B42318"}}}
}`

func TestParseFull(t *testing.T) {
	c, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Apps["client"].IOS.Configurations["Debug"].Badge; got != "debug" {
		t.Errorf("Debug badge = %q", got)
	}
	ios, android := c.Platforms()
	if !ios || !android {
		t.Errorf("Platforms() = %v, %v", ios, android)
	}
}

func TestParseOnePlatform(t *testing.T) {
	c, err := Parse([]byte(`{"version": 1, "apps": {"client": {"android": {"id": "com.example", "path": "app"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if ios, android := c.Platforms(); ios || !android {
		t.Errorf("Platforms() = %v, %v, want false, true", ios, android)
	}
	if c.Strings != nil || c.Versions != nil || c.Icons != nil {
		t.Error("blocks that were left out should be nil")
	}
}

func TestParseErrors(t *testing.T) {
	app := `"apps": {"client": {"ios": {"id": "com.example", "path": "ios"}}}`
	cases := []struct{ name, json, want string }{
		{"no version", `{` + app + `}`, `"version" is missing`},
		{"newer version", `{"version": 2, ` + app + `}`, "upgrade tie"},
		{"misspelled key", `{"version": 1, ` + app + `, "string": {}}`, `unknown key "string"`},
		{"misspelled nested key", `{"version": 1, "apps": {"client": {"ios": {"id": "x", "path": "ios", "asets": "a"}}}}`, `unknown key "asets"`},
		{"syntax", "{\"version\": 1,\n" + app + ",\n}", "line 3"},
		{"wrong type", `{"version": 1, "apps": {"client": {"ios": {"id": 7, "path": "ios"}}}}`, `"apps.ios.id": expected string`},
		{"no apps", `{"version": 1, "apps": {}}`, "at least one app"},
		{"no platform", `{"version": 1, "apps": {"client": {}}}`, `apps.client needs "ios", "android" or both`},
		{"no id", `{"version": 1, "apps": {"client": {"android": {"path": "app"}}}}`, "apps.client.android.id is missing"},
		{"absolute path", `{"version": 1, "apps": {"client": {"android": {"id": "x", "path": "/repo/app"}}}}`, "must be relative"},
		{"bad app name", `{"version": 1, "apps": {"Client": {"android": {"id": "x", "path": "app"}}}}`, "apps.Client: an app name"},
		{"badge without icons", `{"version": 1, "apps": {"client": {"android": {"id": "x", "path": "app", "buildTypes": {"debug": {"badge": "debug"}}}}}}`, `no "icons" block`},
		{"unused badge is fine", `{"version": 1, ` + app + `, "icons": {"source": "icons", "badges": {"beta": {"label": "BETA", "color": "#175CD3"}}}}`, ""},
		{"unknown badge", `{"version": 1, "apps": {"client": {"ios": {"id": "x", "path": "ios", "configurations": {"Debug": {"badge": "debug"}}}}}, "icons": {"source": "icons", "badges": {"beta": {"label": "BETA", "color": "#175CD3"}}}}`, `"debug" is not in icons.badges (one of: beta)`},
		{"bad colour", `{"version": 1, ` + app + `, "icons": {"source": "icons", "badges": {"beta": {"label": "BETA", "color": "blue"}}}}`, "hex colour"},
		{"bad format", `{"version": 1, ` + app + `, "strings": {"source": "s", "base": "en", "ios": {"out": "o", "format": "json"}}}`, `"xcstrings" or "strings"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.json))
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestParseReportsEveryProblem(t *testing.T) {
	_, err := Parse([]byte(`{"version": 1, "apps": {"a": {"ios": {}}, "b": {}}}`))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"apps.a.ios.id", "apps.a.ios.path", "apps.b needs"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	c, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(out)
	if err != nil {
		t.Fatalf("Parse(Marshal()): %v\n%s", err, out)
	}
	if !reflect.DeepEqual(c, again) {
		t.Errorf("round trip changed the config:\n%s", out)
	}
	if !strings.HasSuffix(string(out), "}\n") {
		t.Error("Marshal should end with a newline")
	}
}

func TestFindAndLoad(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "ios", "Apps")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Find(deep); got != "" {
		t.Fatalf("Find with no tie.json = %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(full), 0o644); err != nil {
		t.Fatal(err)
	}
	p := Find(deep)
	if p != filepath.Join(root, FileName) {
		t.Fatalf("Find = %q", p)
	}
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Abs("ios/Apps") != deep {
		t.Errorf("Abs = %q, want %q", c.Abs("ios/Apps"), deep)
	}
}

// The published schema must name exactly the keys tie reads, so editors and tie agree.
func TestSchemaMatchesConfig(t *testing.T) {
	data, err := os.ReadFile("../../tie.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	defs := schema["$defs"].(map[string]any)
	var walk func(at string, s map[string]any, typ reflect.Type)
	walk = func(at string, s map[string]any, typ reflect.Type) {
		if ref, ok := s["$ref"].(string); ok {
			s = defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
		}
		for typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() == reflect.Map {
			walk(at+".*", s["additionalProperties"].(map[string]any), typ.Elem())
			return
		}
		if typ.Kind() != reflect.Struct {
			return
		}
		props, _ := s["properties"].(map[string]any)
		var fields []string
		for i := range typ.NumField() {
			f := typ.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" || name == "" {
				continue
			}
			fields = append(fields, name)
			ps, ok := props[name].(map[string]any)
			if !ok {
				t.Errorf("%s.%s is in tie.json but not in the schema", at, name)
				continue
			}
			walk(at+"."+name, ps, f.Type)
		}
		for name := range props {
			if !slices.Contains(fields, name) {
				t.Errorf("%s.%s is in the schema but tie does not read it", at, name)
			}
		}
	}
	walk("tie.json", schema, reflect.TypeOf(Config{}))
}
