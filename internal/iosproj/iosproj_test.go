package iosproj

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTuistVersionsAndExtensions(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "Project.swift")
	os.WriteFile(file, []byte(`import ProjectDescription

let project = Project(
    name: "Shop",
    targets: [
        .target(
            name: "Shop",
            destinations: .iOS,
            product: .app,
            bundleId: "io.example.shop",
            infoPlist: .extendingDefault(with: ["CFBundleShortVersionString": "1.4", "UILaunchScreen": [:]]),
            settings: .settings(base: ["MARKETING_VERSION": "1.4", "SWIFT_VERSION": "6.0"].currentProjectVersion("12"))
        ),
        .target(
            name: "ShopWidget",
            destinations: .iOS,
            product: .appExtension,
            bundleId: "io.example.shop.widget"
        ),
        .target(name: "ShopTests", destinations: .iOS, product: .unitTests, bundleId: "io.example.shop.tests"),
    ]
)`), 0o644)
	p, err := Open(file, Tuist)
	if err != nil {
		t.Fatal(err)
	}
	app, ok := p.AppTarget("io.example.shop")
	if !ok || app.Name != "Shop" {
		t.Fatalf("app target: %+v", app)
	}
	if v := app.Setting("MARKETING_VERSION"); v != "1.4" {
		t.Errorf("MARKETING_VERSION = %q", v)
	}
	if v := app.Setting("CURRENT_PROJECT_VERSION"); v != "12" {
		t.Errorf("CURRENT_PROJECT_VERSION = %q", v)
	}
	if v := app.InfoProperties["CFBundleShortVersionString"]; v != "1.4" {
		t.Errorf("CFBundleShortVersionString = %q", v)
	}
	if _, isSetting := app.Configs[0].Settings["CFBundleShortVersionString"]; isSetting {
		t.Error("an Info.plist key was read as a build setting")
	}
	ext := p.Extensions("io.example.shop")
	if len(ext) != 1 || ext[0].Name != "ShopWidget" {
		t.Errorf("extensions: %+v", ext)
	}
}

func TestLocate(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "ios", "Apps", "Client"), 0o755)
	os.WriteFile(filepath.Join(root, "ios", "project.yml"), []byte("targets:\n"), 0o644)
	file, kind, ok := Locate(root, filepath.Join(root, "ios", "Apps", "Client"))
	if !ok || kind != XcodeGen || file != filepath.Join(root, "ios", "project.yml") {
		t.Errorf("Locate = %q %q %v", file, kind, ok)
	}
	if _, _, ok := Locate(root, filepath.Join(root, "android")); ok {
		t.Error("found a project where there is none")
	}
}
