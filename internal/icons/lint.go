package icons

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gradle"
	"github.com/davidamunga/tie/internal/iosproj"
)

const appIconSetting = "ASSETCATALOG_COMPILER_APPICON_NAME"

// Lint finds project settings that keep tie's icons from being used.
func Lint(cfg *config.Config) []Problem {
	var out []Problem
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		if a := app.IOS; a != nil && a.Assets != "" {
			out = append(out, lintIOS(cfg, name, a)...)
		}
		if a := app.Android; a != nil {
			out = append(out, lintAndroid(cfg, name, a)...)
		}
	}
	return out
}

func rel(cfg *config.Config, p string) string {
	r, err := filepath.Rel(cfg.Root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

// Target opens an iOS app's project and finds its app target.
func Target(cfg *config.Config, a *config.IOSApp) (*iosproj.Project, *iosproj.Target, bool) {
	file, kind, ok := iosproj.Locate(cfg.Root, cfg.Abs(a.Path))
	if !ok {
		return nil, nil, false
	}
	proj, err := iosproj.Open(file, kind)
	if err != nil {
		return nil, nil, false
	}
	t, ok := proj.AppTarget(a.ID)
	return proj, t, ok
}

// lintIOS checks that each configuration builds the icon set tie writes for it.
func lintIOS(cfg *config.Config, name string, a *config.IOSApp) []Problem {
	proj, t, ok := Target(cfg, a)
	if !ok {
		return nil // tie doctor reports a project it can't read under the app
	}
	var wrong, fixes []string
	for _, c := range t.Configs {
		want := SetName(a.Configurations[c.Name].Badge)
		have := c.Settings[appIconSetting]
		if have == "" && proj.Kind != iosproj.XcodeProj {
			have = SetName("") // XcodeGen's and Tuist's default for an app target
		}
		if have == want {
			continue
		}
		if have == "" {
			wrong = append(wrong, fmt.Sprintf("%s has none, where tie's is %s", c.Name, want))
		} else {
			wrong = append(wrong, fmt.Sprintf("%s uses %s, where tie's is %s", c.Name, have, want))
		}
		fixes = append(fixes, c.Name+": "+want)
	}
	if len(wrong) == 0 {
		return nil
	}
	fix := ""
	switch proj.Kind {
	case iosproj.XcodeGen:
		fix = fmt.Sprintf("in %s, under targets.%s.settings.configs, set %s per configuration: %s", filepath.Base(proj.File), t.Name, appIconSetting, strings.Join(fixes, ", "))
	case iosproj.Tuist:
		fix = fmt.Sprintf("in Project.swift, set %s per configuration of target %s: %s", appIconSetting, t.Name, strings.Join(fixes, ", "))
	default:
		fix = fmt.Sprintf("in Xcode, select target %s → Build Settings → Primary App Icon Set Name (%s), and set %s", t.Name, appIconSetting, strings.Join(fixes, ", "))
	}
	return []Problem{{App: name, Platform: "ios", Severity: Fail, InCheck: true, File: rel(cfg, proj.File),
		Detail: fmt.Sprintf("target %s's app icon set: %s", t.Name, strings.Join(wrong, "; ")),
		Fix:    fix}}
}

// lintAndroid checks that each badged build type is one Gradle builds: src/<name>/res is read only then.
func lintAndroid(cfg *config.Config, name string, a *config.AndroidApp) []Problem {
	build := buildFile(cfg, a)
	if build == "" {
		return nil
	}
	types := map[string]bool{"debug": true, "release": true}
	for _, p := range append([]string{build}, conventionScripts(cfg, a)...) {
		src, _ := os.ReadFile(p)
		if body, ok := gradle.Block(gradle.StripComments(string(src)), "buildTypes"); ok {
			for bt := range gradle.BuildTypes(body) {
				types[bt] = true
			}
		}
	}
	var out []Problem
	for _, bt := range config.SortedKeys(a.BuildTypes) {
		if a.BuildTypes[bt].Badge == "" || types[bt] {
			continue
		}
		out = append(out, Problem{App: name, Platform: "android", Severity: Warn, File: rel(cfg, build),
			Detail: fmt.Sprintf("neither it nor a convention plugin declares build type %s, so its badged icon in src/%s/res is used only if %s is a product flavor", bt, bt, bt),
			Fix:    fmt.Sprintf("check apps.%s.android.buildTypes in tie.json", name)})
	}
	return out
}
