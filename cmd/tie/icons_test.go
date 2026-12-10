package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// addBadges gives every app a debug badge: Debug on iOS, debug on Android.
func addBadges(t *testing.T, dir string) {
	t.Helper()
	var c map[string]any
	json.Unmarshal([]byte(readFile(t, dir, "tie.json")), &c)
	c["icons"] = map[string]any{"source": "icons", "badges": map[string]any{"debug": map[string]any{"label": "debug", "color": "#B42318"}}}
	for _, a := range c["apps"].(map[string]any) {
		app := a.(map[string]any)
		if ios, ok := app["ios"].(map[string]any); ok {
			cfgs, _ := ios["configurations"].(map[string]any)
			if cfgs == nil {
				cfgs = map[string]any{}
				ios["configurations"] = cfgs
			}
			d, _ := cfgs["Debug"].(map[string]any)
			if d == nil {
				d = map[string]any{}
				cfgs["Debug"] = d
			}
			d["badge"] = "debug"
		}
		if android, ok := app["android"].(map[string]any); ok {
			bts, _ := android["buildTypes"].(map[string]any)
			if bts == nil {
				bts = map[string]any{}
				android["buildTypes"] = bts
			}
			d, _ := bts["debug"].(map[string]any)
			if d == nil {
				d = map[string]any{}
				bts["debug"] = d
			}
			d["badge"] = "debug"
		}
	}
	data, _ := json.MarshalIndent(c, "", "  ")
	writeFile(t, dir, "tie.json", string(data))
}

// An Android app with its own vector adaptive icon: import takes the Play Store icon as the
// source, and the debug build gets a badge over the app's own foreground.
func TestIconsImportAndroid(t *testing.T) {
	dir := fixture(t, "android-only")
	mustTie(t, dir, "init")
	addBadges(t, dir)
	out := mustTie(t, dir, "import", "icons")
	for _, want := range []string{"notes: icons/notes.png from app/src/main/ic_launcher-playstore.png (512×512)", "app/src/debug/res/mipmap-anydpi-v26/ic_launcher.xml  created", "app/play-store-icon.png  created"} {
		if !strings.Contains(out, want) {
			t.Errorf("import doesn't say %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "scales it up") {
		t.Errorf("warned about a 512 source for an Android-only app:\n%s", out)
	}
	// minSdk 26 with an adaptive icon: no legacy PNGs, so the hand-written WebP is no clash.
	if _, err := os.Stat(filepath.Join(dir, "app/src/main/res/mipmap-xxxhdpi/ic_launcher.webp")); err != nil {
		t.Error("import removed a file tie doesn't replace")
	}
	if xml := readFile(t, dir, "app/src/debug/res/mipmap-anydpi-v26/ic_launcher.xml"); !strings.Contains(xml, `<item android:drawable="@drawable/ic_launcher_foreground" />`) {
		t.Errorf("the badge isn't over the app's foreground:\n%s", xml)
	}
	if out := mustTie(t, dir, "sync", "icons"); strings.Contains(out, "created") || strings.Contains(out, "updated") {
		t.Errorf("a second run changed files:\n%s", out)
	}
	if out, _ := tie(t, dir, "check"); strings.Contains(out, "icon") || strings.Contains(out, "tie_badge") {
		t.Errorf("check:\n%s", out)
	}

	// A new badge colour makes the badged files stale; a hand edit is caught.
	writeFile(t, dir, "tie.json", strings.Replace(readFile(t, dir, "tie.json"), "#B42318", "#1F7A4D", 1))
	if out, _ := tie(t, dir, "check"); !strings.Contains(out, "app/src/debug/res/drawable-nodpi/tie_badge.png  stale") {
		t.Errorf("stale:\n%s", out)
	}
	mustTie(t, dir, "sync", "icons")
	writeFile(t, dir, "app/play-store-icon.png", readFile(t, dir, "app/src/debug/res/drawable-nodpi/tie_badge.png"))
	if out, _ := tie(t, dir, "check"); !strings.Contains(out, "app/play-store-icon.png  edited") {
		t.Errorf("edited:\n%s", out)
	}
}

// Below API 26 tie writes the legacy PNGs too, and import removes the WebP that would clash.
func TestIconsImportRemovesClashes(t *testing.T) {
	dir := fixture(t, "android-only")
	mustTie(t, dir, "init")
	writeFile(t, dir, "app/build.gradle.kts", strings.Replace(readFile(t, dir, "app/build.gradle.kts"), "minSdk = 26", "minSdk = 21", 1))
	writeFile(t, dir, "tie.json", strings.Replace(readFile(t, dir, "tie.json"), `"versions"`, `"icons": {"source": "icons"},
  "versions"`, 1))
	writeFile(t, dir, "icons/notes.png", readFile(t, dir, "app/src/main/ic_launcher-playstore.png"))
	if _, err := tie(t, dir, "sync", "icons"); err == nil || !strings.Contains(err.Error(), "mipmap-xxxhdpi/ic_launcher.webp: is the same resource as tie's ic_launcher.png") {
		t.Fatalf("no clash: %v", err)
	}
	out := mustTie(t, dir, "import", "icons")
	if !strings.Contains(out, "notes: kept icons/notes.png") || !strings.Contains(out, "- app/src/main/res/mipmap-xxxhdpi/ic_launcher.webp  removed") || !strings.Contains(out, "mipmap-xxxhdpi/ic_launcher.png  created") {
		t.Errorf("import:\n%s", out)
	}
}

// Both platforms: the iOS 1024 icon is the source; iOS's set picked per configuration fails check
// until the project picks tie's badged set for Debug.
func TestIconsImportBoth(t *testing.T) {
	dir := fixture(t, "both")
	mustTie(t, dir, "init")
	addBadges(t, dir)
	out := mustTie(t, dir, "import", "icons")
	for _, want := range []string{
		"client: icons/client.png from ios/Client/Resources/Assets.xcassets/AppIcon.appiconset/icon.png (1024×1024)",
		"- ios/Client/Resources/Assets.xcassets/AppIcon.appiconset/icon.png  removed",
		"ios/Client/Resources/Assets.xcassets/AppIcon-Debug.appiconset/icon-1024.png  created",
		"android/app/src/debug/res/mipmap-xxxhdpi/ic_launcher.png  created",
		"has no android:icon",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("import doesn't say %q:\n%s", want, out)
		}
	}
	out, err := tie(t, dir, "check")
	if !errors.Is(err, errSilent) || !strings.Contains(out, "ios/project.yml  overridden: target Client's app icon set: Debug uses AppIcon, where tie's is AppIcon-Debug") {
		t.Errorf("check: %v\n%s", err, out)
	}
	writeFile(t, dir, "ios/project.yml", strings.Replace(readFile(t, dir, "ios/project.yml"),
		"PRODUCT_BUNDLE_IDENTIFIER: com.example.client.debug", "PRODUCT_BUNDLE_IDENTIFIER: com.example.client.debug\n          ASSETCATALOG_COMPILER_APPICON_NAME: AppIcon-Debug", 1))
	if out, _ := tie(t, dir, "check"); strings.Contains(out, "icon") {
		t.Errorf("check after the fix:\n%s", out)
	}
	out, _ = tie(t, dir, "doctor")
	if !strings.Contains(out, "✓ icons") || !strings.Contains(out, "2 badged builds") {
		t.Errorf("doctor:\n%s", out)
	}
}

func TestIconsErrors(t *testing.T) {
	dir := fixture(t, "android-only")
	mustTie(t, dir, "init")
	if _, err := tie(t, dir, "sync", "icons"); err == nil || !strings.Contains(err.Error(), "no icons block") {
		t.Errorf("no block: %v", err)
	}
	writeFile(t, dir, "tie.json", strings.Replace(readFile(t, dir, "tie.json"), `"versions"`, `"icons": {"source": "icons"},
  "versions"`, 1))
	if _, err := tie(t, dir, "sync", "icons"); err == nil || !strings.Contains(err.Error(), "icons/notes.png: missing") {
		t.Errorf("no source: %v", err)
	}
	out, err := tie(t, dir, "sync", "icons", "--json")
	var all struct {
		Icons struct {
			Error    string
			Problems []struct{ Severity, File string }
		}
	}
	jerr := json.Unmarshal([]byte(out), &all)
	res := all.Icons
	if jerr != nil || !errors.Is(err, errSilent) || len(res.Problems) == 0 || res.Problems[0].File != "icons/notes.png" {
		t.Errorf("--json: %v %v\n%s", jerr, err, out)
	}
	var ue usageError
	if _, err := tie(t, dir, "sync", "nope"); !errors.As(err, &ue) {
		t.Errorf("unknown command: %v", err)
	}
}
