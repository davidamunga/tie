package iosproj

import (
	"reflect"
	"testing"
)

func TestParseYAML(t *testing.T) {
	doc := parseYAML(`name: X # comment
targets:
  App:
    type: application
    sources:
      - App
      - path: Shared
    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: "com.example.app"
      configs:
        Debug:
          PRODUCT_BUNDLE_IDENTIFIER: com.example.app.debug
  Tests:
    type: bundle.unit-test
`)
	targets := doc.get("targets").(*ymap)
	if !reflect.DeepEqual(targets.keys, []string{"App", "Tests"}) {
		t.Errorf("targets: %v", targets.keys)
	}
	if v := doc.get("targets", "App", "settings", "base", "PRODUCT_BUNDLE_IDENTIFIER"); v != "com.example.app" {
		t.Errorf("base id = %v", v)
	}
	if v := doc.get("targets", "App", "settings", "configs", "Debug", "PRODUCT_BUNDLE_IDENTIFIER"); v != "com.example.app.debug" {
		t.Errorf("debug id = %v", v)
	}
	if v := doc.get("targets", "Tests", "type"); v != "bundle.unit-test" {
		t.Errorf("tests type = %v", v)
	}
}

func TestYAMLListsAndTemplates(t *testing.T) {
	doc := parseYAML(`targetTemplates:
  App:
    type: application
    dependencies:
      - package: Core
    settings:
      base:
        CURRENT_PROJECT_VERSION: "1"
        INFOPLIST_FILE: ${target_name}/Info.plist
targets:
  Shop:
    templates: [App]
    sources:
      - Shop
      - Shared
    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: io.example.shop
  Other:
    templates:
      - App
`)
	if got := list(doc.get("targets", "Shop", "sources")); len(got) != 2 || got[1] != "Shared" {
		t.Errorf("block list: %q", got)
	}
	if got := list(doc.get("targets", "Other", "templates")); len(got) != 1 || got[0] != "App" {
		t.Errorf("block list under a key: %q", got)
	}
	if doc.get("targetTemplates", "App", "dependencies") != nil {
		t.Error("a list of mappings was kept")
	}
	ts := fromXcodeGen(yamlTemplatesSrc)
	if len(ts) != 2 || ts[0].Type != App || ts[1].Type != App {
		t.Fatalf("targets: %+v", ts)
	}
	if ts[0].Setting("PRODUCT_BUNDLE_IDENTIFIER") != "io.example.shop" || ts[0].Setting("CURRENT_PROJECT_VERSION") != "1" {
		t.Errorf("Shop settings: %+v", ts[0].Configs)
	}
	if ts[0].SettingFrom["CURRENT_PROJECT_VERSION"] != "targetTemplates.App.settings" || ts[0].SettingFrom["PRODUCT_BUNDLE_IDENTIFIER"] != "" {
		t.Errorf("SettingFrom: %v", ts[0].SettingFrom)
	}
	if ts[1].InfoPlist != "Other/Info.plist" {
		t.Errorf("${target_name}: %q", ts[1].InfoPlist)
	}
}

const yamlTemplatesSrc = `targetTemplates:
  App:
    type: application
    settings:
      base:
        CURRENT_PROJECT_VERSION: "1"
        INFOPLIST_FILE: ${target_name}/Info.plist
targets:
  Shop:
    templates: [App]
    settings:
      base:
        PRODUCT_BUNDLE_IDENTIFIER: io.example.shop
  Other:
    templates:
      - App
`

// tie's own fixes write configFiles as a one-line flow mapping, so it must read them back.
func TestYAMLFlowMapping(t *testing.T) {
	doc := parseYAML(`targets:
  App:
    configFiles: {Debug: App/Version.xcconfig, "Release": 'App/Version.xcconfig'}
    sources: {path: [A, B]}
`)
	if got := doc.get("targets", "App", "configFiles", "Release"); got != "App/Version.xcconfig" {
		t.Errorf("configFiles.Release = %v", got)
	}
	if got, ok := doc.get("targets", "App", "sources").(string); !ok || got != "{path: [A, B]}" {
		t.Errorf("a nested flow collection stays a string: %#v", doc.get("targets", "App", "sources"))
	}
}
