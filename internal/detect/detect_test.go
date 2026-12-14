package detect

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/davidamunga/tie/internal/config"
)

func TestIOSOnlyFixture(t *testing.T) {
	res, err := Find("../../testdata/ios-only", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 0 || len(res.IOS) != 1 {
		t.Fatalf("found %d iOS and %d Android apps", len(res.IOS), len(res.Android))
	}
	got := res.IOS[0]
	want := config.IOSApp{
		ID:     "com.example.notes",
		Path:   "Notes",
		Assets: "Notes/Assets.xcassets",
		Configurations: map[string]config.Build{
			"Debug":   {IDSuffix: ".debug"},
			"Release": {},
		},
	}
	if !reflect.DeepEqual(got.App, want) {
		t.Errorf("got  %+v\nwant %+v", got.App, want)
	}
	if got.Project != "Notes.xcodeproj" || got.Target != "Notes" {
		t.Errorf("project %q, target %q", got.Project, got.Target)
	}
}

func TestAndroidOnlyFixture(t *testing.T) {
	res, err := Find("../../testdata/android-only", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.IOS) != 0 || len(res.Android) != 1 {
		t.Fatalf("found %d iOS and %d Android apps", len(res.IOS), len(res.Android))
	}
	got := res.Android[0]
	want := config.AndroidApp{
		ID:   "com.example.notes",
		Path: "app",
		BuildTypes: map[string]config.Build{
			"debug":    {IDSuffix: ".debug"},
			"internal": {IDSuffix: ".internal"},
			"release":  {},
		},
	}
	if !reflect.DeepEqual(got.App, want) {
		t.Errorf("got  %+v\nwant %+v", got.App, want)
	}
	if got.Module != ":app" || got.Project != "settings.gradle.kts" {
		t.Errorf("module %q, project %q", got.Module, got.Project)
	}
}

func TestBothFixture(t *testing.T) {
	res, err := Find("../../testdata/both", Options{})
	if err != nil {
		t.Fatal(err)
	}
	apps := res.Apps()
	client, ok := apps["client"]
	if len(apps) != 1 || !ok || client.IOS == nil || client.Android == nil {
		t.Fatalf("apps = %+v", apps)
	}
	wantIOS := config.IOSApp{
		ID:     "com.example.client",
		Path:   "ios/Client",
		Assets: "ios/Client/Resources/Assets.xcassets",
		Configurations: map[string]config.Build{
			"Debug":    {IDSuffix: ".debug"},
			"Internal": {IDSuffix: ".internal"},
			"Release":  {},
		},
	}
	if !reflect.DeepEqual(*client.IOS, wantIOS) {
		t.Errorf("ios: got  %+v\nwant %+v", *client.IOS, wantIOS)
	}
	if client.Android.Path != "android/app" || client.Android.BuildTypes["debug"].IDSuffix != ".debug" {
		t.Errorf("android: %+v", *client.Android)
	}

	// Only one platform.
	res, err = Find("../../testdata/both", Options{Platforms: []string{"android"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.IOS) != 0 || len(res.Android) != 1 {
		t.Fatalf("platform filter: %d iOS, %d Android", len(res.IOS), len(res.Android))
	}
}

func mkfile(t *testing.T, root, p, s string) {
	t.Helper()
	full := filepath.Join(root, p)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAmbiguousProjects(t *testing.T) {
	root := t.TempDir()
	app := `android { defaultConfig { applicationId "com.example.%s" } }` + "\nplugins { id 'com.android.application' }"
	mkfile(t, root, "one/settings.gradle", "")
	mkfile(t, root, "one/app/build.gradle", strings.Replace(app, "%s", "one", 1))
	mkfile(t, root, "two/settings.gradle", "")
	mkfile(t, root, "two/app/build.gradle", strings.Replace(app, "%s", "two", 1))

	_, err := Find(root, Options{})
	var amb *AmbiguousError
	if !errors.As(err, &amb) || amb.Platform != "android" || len(amb.Candidates) != 2 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "--android") {
		t.Errorf("error doesn't say how to choose: %v", err)
	}

	res, err := Find(root, Options{Android: []string{"two"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 1 || res.Android[0].App.ID != "com.example.two" {
		t.Fatalf("--android two: %+v", res.Android)
	}
}

func TestIncludedBuildIsNotAProject(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "settings.gradle.kts", `include(":app")`)
	mkfile(t, root, "app/build.gradle.kts", `plugins { id("com.android.application") }
android { namespace = "com.example.app" }`)
	mkfile(t, root, "build-logic/settings.gradle.kts", "")
	mkfile(t, root, "build-logic/convention/build.gradle.kts", `// applies com.android.application in a plugin
dependencies { compileOnly(libs.android.gradlePlugin) }`)
	res, err := Find(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 1 || res.Android[0].App.ID != "com.example.app" {
		t.Fatalf("apps: %+v", res.Android)
	}
	if len(res.Notes) == 0 || !strings.Contains(res.Notes[0], "namespace") {
		t.Errorf("using the namespace should leave a note: %v", res.Notes)
	}
}

func TestHiddenFoldersAreSkipped(t *testing.T) {
	root := t.TempDir()
	app := `plugins { id("com.android.application") }
android { defaultConfig { applicationId = "com.example.app" } }`
	mkfile(t, root, "android/settings.gradle.kts", "")
	mkfile(t, root, "android/app/build.gradle.kts", app)
	// A worktree is a whole copy of the repo.
	mkfile(t, root, ".claude/worktrees/x/android/settings.gradle.kts", "")
	mkfile(t, root, ".claude/worktrees/x/android/app/build.gradle.kts", app)
	res, err := Find(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 1 || res.Android[0].App.Path != "android/app" {
		t.Fatalf("apps: %+v", res.Android)
	}
}

func TestConventionPluginApp(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "android/settings.gradle.kts", "")
	mkfile(t, root, "android/apps/client/build.gradle.kts", `plugins { alias(libs.plugins.example.android.application) }
android {
    defaultConfig { applicationId = "com.example.client" /* the store id */ }
    buildTypes {
        getByName("debug") { applicationIdSuffix = ".dev" }
        register("benchmark") { initWith(getByName("release")) }
    }
}`)
	res, err := Find(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 1 {
		t.Fatalf("apps: %+v", res.Android)
	}
	a := res.Android[0]
	if a.Module != ":apps:client" || a.App.Path != "android/apps/client" {
		t.Errorf("module %q path %q", a.Module, a.App.Path)
	}
	want := map[string]config.Build{"debug": {IDSuffix: ".dev"}, "benchmark": {}, "release": {}}
	if !reflect.DeepEqual(a.App.BuildTypes, want) {
		t.Errorf("build types %+v", a.App.BuildTypes)
	}
}

// Build types a convention plugin in build-logic declares count for every app module, below the
// module's own.
func TestBuildTypesFromBuildLogic(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "android/settings.gradle.kts", "")
	mkfile(t, root, "android/build-logic/src/main/kotlin/example.android-app.gradle.kts", `import com.android.build.api.dsl.ApplicationExtension
extensions.configure<ApplicationExtension> {
    buildTypes {
        getByName("debug") { applicationIdSuffix = ".debug" }
        create("internal") { initWith(getByName("release")) }
    }
}`)
	mkfile(t, root, "android/build-logic/src/main/kotlin/example.android-lib.gradle.kts", `extensions.configure<LibraryExtension> {
    buildTypes { create("benchmark") {} }
}`)
	mkfile(t, root, "android/app/build.gradle.kts", `plugins { id("com.android.application"); id("example.android-app") }
android {
    defaultConfig { applicationId = "com.example.app" }
    buildTypes { getByName("debug") { applicationIdSuffix = ".dev" } }
}`)
	res, err := Find(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 1 {
		t.Fatalf("apps: %+v", res.Android)
	}
	want := map[string]config.Build{"debug": {IDSuffix: ".dev"}, "internal": {}, "release": {}}
	if got := res.Android[0].App.BuildTypes; !reflect.DeepEqual(got, want) {
		t.Errorf("build types %+v, want %+v", got, want)
	}
	if !strings.Contains(strings.Join(res.Notes, "\n"), "example.android-app.gradle.kts: read the apps' build types") {
		t.Errorf("notes: %q", res.Notes)
	}
}

func TestTuist(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "Project.swift", `import ProjectDescription

let project = Project(
    name: "Shop",
    targets: [
        .target(
            name: "Shop",
            destinations: .iOS,
            product: .app,
            bundleId: "io.example.shop",
            sources: ["Shop/Sources/**"]
        ),
        .target(
            name: "ShopTests",
            destinations: .iOS,
            product: .unitTests,
            bundleId: "io.example.shop.tests"
        ),
    ]
)`)
	mkfile(t, root, "Shop/Resources/Assets.xcassets/AppIcon.appiconset/Contents.json", "{}")
	res, err := Find(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.IOS) != 1 {
		t.Fatalf("apps: %+v", res.IOS)
	}
	a := res.IOS[0].App
	if a.ID != "io.example.shop" || a.Path != "Shop" || a.Assets != "Shop/Resources/Assets.xcassets" {
		t.Errorf("app: %+v", a)
	}
}

func TestAppPairing(t *testing.T) {
	ios := func(id string) IOSApp { return IOSApp{App: config.IOSApp{ID: id, Path: "x"}} }
	android := func(id string) AndroidApp { return AndroidApp{App: config.AndroidApp{ID: id, Path: "x"}} }

	// One on each side pairs, even with different ids.
	r := &Result{IOS: []IOSApp{ios("com.example.Client")}, Android: []AndroidApp{android("com.example.client.android")}}
	apps := r.Apps()
	if len(apps) != 1 || apps["client"].Android == nil {
		t.Fatalf("one each: %v", keys(apps))
	}

	// Several pair by id; the rest stand alone.
	r = &Result{
		IOS:     []IOSApp{ios("com.example.client"), ios("com.example.admin")},
		Android: []AndroidApp{android("com.example.client"), android("org.other.client")},
	}
	apps = r.Apps()
	if got := keys(apps); !reflect.DeepEqual(got, []string{"admin", "client", "client-2"}) {
		t.Fatalf("names: %v", got)
	}
	if apps["client"].Android == nil || apps["admin"].Android != nil || apps["client-2"].IOS != nil {
		t.Errorf("pairing wrong: %+v", apps)
	}
}

func keys(m map[string]config.App) []string { return config.SortedKeys(m) }

func TestAppName(t *testing.T) {
	for id, want := range map[string]string{
		"com.example.client": "client",
		"com.example.MyApp":  "myapp",
		"com.example.my_app": "my-app",
		"com.example.2048":   "app-2048",
		"single":             "single",
	} {
		if got := AppName(id); got != want {
			t.Errorf("AppName(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestSkippedProjectsAreNamed(t *testing.T) {
	root := t.TempDir()
	app := "plugins { id 'com.android.application' }\nandroid { defaultConfig { applicationId \"com.example.deep\" } }"
	mkfile(t, root, "a/b/c/d/e/droid/settings.gradle", "")
	mkfile(t, root, "a/b/c/d/e/droid/app/build.gradle", app)
	mkfile(t, root, "vendor/apple/App.xcodeproj/project.pbxproj", "")

	res, err := Find(root, Options{})
	if err != nil {
		t.Fatal(err)
	}
	notes := strings.Join(res.Notes, "\n")
	for _, want := range []string{
		"a/b/c/d/e/droid: not searched, because it's more than 5 folders down. If it's your app, run tie init --android a/b/c/d/e/droid",
		"vendor/apple/App.xcodeproj: not searched, because tie doesn't search vendor folders",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("no note %q in:\n%s", want, notes)
		}
	}

	res, err = Find(root, Options{Android: []string{"a/b/c/d/e/droid"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 1 || strings.Contains(strings.Join(res.Notes, "\n"), "droid: not searched") {
		t.Errorf("--android: apps %+v, notes %v", res.Android, res.Notes)
	}
}

func TestSeveralProjectsWhenChosen(t *testing.T) {
	root := t.TempDir()
	app := `android { defaultConfig { applicationId "com.example.%s" } }` + "\nplugins { id 'com.android.application' }"
	for _, name := range []string{"one", "two"} {
		mkfile(t, root, name+"/settings.gradle", "")
		mkfile(t, root, name+"/app/build.gradle", strings.Replace(app, "%s", name, 1))
	}
	res, err := Find(root, Options{Android: []string{"one", "two", "one"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Android) != 2 || res.Android[0].App.ID != "com.example.one" || res.Android[1].App.ID != "com.example.two" {
		t.Fatalf("apps: %+v", res.Android)
	}
}
