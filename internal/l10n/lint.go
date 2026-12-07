package l10n

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/iosproj"
)

// Lint checks that the projects use the generated strings: the iOS base language, regions and
// table, and Android's per-app language setting.
func Lint(cfg *config.Config, cat *Catalog) []Problem {
	s := cfg.Strings
	var out []Problem
	rel := func(p string) string {
		if r, err := filepath.Rel(cfg.Root, p); err == nil {
			return filepath.ToSlash(r)
		}
		return p
	}

	if s.IOS != nil {
		seen := map[string]bool{}
		for _, name := range cfg.AppNames() {
			a := cfg.Apps[name].IOS
			if a == nil {
				continue
			}
			file, kind, ok := iosproj.Locate(cfg.Root, cfg.Abs(a.Path))
			if !ok || seen[file] {
				continue
			}
			seen[file] = true
			p, err := iosproj.Open(file, kind)
			if err != nil {
				continue
			}
			out = append(out, lintIOS(cfg, cat, p, a, rel)...)
		}
	}

	if s.Android != nil && cat != nil && len(cat.Locales) > 1 {
		for _, name := range cfg.AppNames() {
			a := cfg.Apps[name].Android
			if a == nil {
				continue
			}
			manifest := filepath.Join(cfg.Abs(a.Path), "src", "main", "AndroidManifest.xml")
			data, err := os.ReadFile(manifest)
			if err != nil || strings.Contains(string(data), "android:localeConfig") {
				continue
			}
			out = append(out, Problem{Severity: Warn, File: rel(manifest),
				Detail: "doesn't set android:localeConfig, so Android 13's per-app language setting won't list the app's languages",
				Fix:    `add android:localeConfig="@xml/` + strings.TrimSuffix(LocalesConfigFile, ".xml") + `" to <application>`})
		}
	}
	return out
}

func lintIOS(cfg *config.Config, cat *Catalog, p *iosproj.Project, app *config.IOSApp, rel func(string) string) []Problem {
	s := cfg.Strings
	var out []Problem
	projRel := rel(p.File)
	if p.DevelopmentRegion != s.Base && p.DevelopmentRegion != Language(s.Base) {
		fix := "set the project's development region to " + Language(s.Base)
		if p.Kind == iosproj.XcodeGen {
			fix = "set options.developmentLanguage: " + Language(s.Base) + " in " + filepath.Base(p.File)
		}
		out = append(out, Problem{Severity: Fail, InCheck: true, File: projRel,
			Detail: fmt.Sprintf("its development region is %s, but strings.base is %s, so iOS falls back to a language tie doesn't write first", p.DevelopmentRegion, s.Base),
			Fix:    fix + ", or change strings.base"})
	}
	if p.KnownRegions == nil {
		return out // no .xcodeproj to read (XcodeGen or Tuist before generating)
	}
	where := projRel
	if p.Generated != "" {
		where = rel(p.Generated)
	}
	if cat != nil {
		locales := IOSLocales(cat, p.DevelopmentRegion)
		var missing []string
		for _, l := range cat.Locales {
			if !slices.Contains(p.KnownRegions, locales[l.Tag]) {
				missing = append(missing, locales[l.Tag])
			}
		}
		if len(missing) > 0 {
			fix := "in Xcode, select the project → Info → Localizations and add " + strings.Join(missing, ", ")
			if p.Kind != iosproj.XcodeProj {
				fix = "regenerate the project after tie strings; if they're still missing, add them to the project's regions"
			}
			out = append(out, Problem{Severity: Warn, File: where,
				Detail: "the project's localizations lack " + strings.Join(missing, ", ") + ", so Xcode's editor doesn't list them (the app still ships them)",
				Fix:    fix})
		}
	}
	// Is the generated table in the project? Synchronized folders and globs pick it up by folder.
	var files []string
	if Format(s) == FormatXCStrings {
		files = append(files, TablePath(s))
		if cat != nil && len(cat.InfoPlistKeys()) > 0 {
			files = append(files, path.Join(app.Path, "InfoPlist.xcstrings"))
		}
	} else {
		files = append(files, path.Join(s.IOS.Out, "*.lproj", Table(s)+".strings"))
	}
	for _, f := range files {
		if referenced(p.FileNames, f) {
			continue
		}
		fix := "add " + f + " to the app target in Xcode"
		if p.Kind != iosproj.XcodeProj {
			fix = "make sure the target's sources include " + path.Dir(f) + ", then regenerate the project"
		}
		out = append(out, Problem{Severity: Warn, File: where,
			Detail: "doesn't reference " + path.Base(f) + ", so the app may not include it",
			Fix:    fix})
	}
	return out
}

// referenced says whether a project's file names include f, or a folder above it (a group, a
// synchronized folder or a folder reference with that name). It's a hint, not proof.
func referenced(names []string, f string) bool {
	dirs := map[string]bool{}
	for d := path.Dir(f); d != "." && d != "/"; d = path.Dir(d) {
		dirs[path.Base(d)] = true
	}
	for _, n := range names {
		n = path.Base(strings.TrimSuffix(filepath.ToSlash(n), "/"))
		if n == path.Base(f) || dirs[n] {
			return true
		}
	}
	return false
}
