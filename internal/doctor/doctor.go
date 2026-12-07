// Package doctor finds what stops a repo from using tie, or will break a build, and says how to
// fix each. Each tie command adds its own checks as it lands; this release checks tie.json, the
// paths in it, and tie's manifest.
package doctor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/icons"
	"github.com/davidamunga/tie/internal/l10n"
	"github.com/davidamunga/tie/internal/manifest"
	"github.com/davidamunga/tie/internal/versions"
)

type Status int

const (
	OK Status = iota
	Warn
	Fail
)

func (s Status) String() string { return [...]string{"ok", "warn", "fail"}[s] }

func (s Status) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

type Check struct {
	Status Status `json:"status"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	File   string `json:"file,omitempty"`
	Fix    string `json:"fix,omitempty"`
}

// Checks runs every check. cfg is nil when tie.json couldn't be loaded; cfgErr says why.
func Checks(cfg *config.Config, cfgErr error) []Check {
	var checks []Check
	add := func(c Check) { checks = append(checks, c) }

	if cfg == nil {
		c := Check{Status: Fail, Name: "tie.json", Detail: cfgErr.Error()}
		if errors.Is(cfgErr, config.ErrNotFound) {
			c.Detail, c.Fix = "no tie.json here or in any folder above", "run tie init at the repo root"
		}
		return append(checks, c)
	}
	ios, android := cfg.Platforms()
	var platforms []string
	if ios {
		platforms = append(platforms, "iOS")
	}
	if android {
		platforms = append(platforms, "Android")
	}
	add(Check{Status: OK, Name: "tie.json", File: cfg.Path,
		Detail: fmt.Sprintf("%d %s (%s)", len(cfg.Apps), plural(len(cfg.Apps), "app"), strings.Join(platforms, ", "))})

	exists := func(rel string, dir bool) bool {
		info, err := os.Stat(cfg.Abs(rel))
		return err == nil && info.IsDir() == dir
	}
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		if a := app.IOS; a != nil {
			at := name + " ios"
			if !exists(a.Path, true) {
				add(Check{Status: Fail, Name: at, Detail: fmt.Sprintf("path %s doesn't exist", a.Path),
					Fix: fmt.Sprintf("set apps.%s.ios.path in tie.json to the app's folder", name)})
			} else {
				add(Check{Status: OK, Name: at, Detail: fmt.Sprintf("%s in %s", a.ID, a.Path)})
			}
			switch {
			case a.Assets == "":
				add(Check{Status: Warn, Name: at, Detail: "no asset catalog set",
					Fix: fmt.Sprintf("set apps.%s.ios.assets to the app's Assets.xcassets before using tie icons", name)})
			case !exists(a.Assets, true):
				add(Check{Status: Fail, Name: at, Detail: fmt.Sprintf("asset catalog %s doesn't exist", a.Assets),
					Fix: fmt.Sprintf("set apps.%s.ios.assets to the app's Assets.xcassets", name)})
			}
		}
		if a := app.Android; a != nil {
			at := name + " android"
			switch {
			case !exists(a.Path, true):
				add(Check{Status: Fail, Name: at, Detail: fmt.Sprintf("path %s doesn't exist", a.Path),
					Fix: fmt.Sprintf("set apps.%s.android.path in tie.json to the app module's folder", name)})
			case !exists(filepath.Join(a.Path, "build.gradle.kts"), false) && !exists(filepath.Join(a.Path, "build.gradle"), false):
				add(Check{Status: Fail, Name: at, Detail: fmt.Sprintf("%s has no build.gradle(.kts)", a.Path),
					Fix: fmt.Sprintf("set apps.%s.android.path to the app module's folder, the one with build.gradle.kts", name)})
			default:
				add(Check{Status: OK, Name: at, Detail: fmt.Sprintf("%s in %s", a.ID, a.Path)})
			}
		}
	}

	if cfg.Versions != nil {
		checks = append(checks, versionChecks(cfg)...)
	}
	if cfg.Strings != nil {
		checks = append(checks, stringChecks(cfg)...)
	}
	if cfg.Icons != nil {
		checks = append(checks, iconChecks(cfg)...)
	}

	if _, err := manifest.Load(cfg.Root); err != nil {
		add(Check{Status: Fail, Name: "manifest", Detail: err.Error(), File: manifest.Path})
	}
	return checks
}

func versionChecks(cfg *config.Config) []Check {
	set, err := versions.Load(cfg)
	if err != nil {
		return []Check{{Status: Fail, Name: "versions", Detail: err.Error()}}
	}
	var checks []Check
	byApp := map[string]bool{}
	for _, p := range versions.Lint(cfg) {
		byApp[p.App+" "+p.Platform] = true
		c := Check{Status: Fail, Name: p.App + " " + p.Platform, Detail: p.Detail, File: p.File, Fix: p.Fix}
		if p.Severity == versions.Warn {
			c.Status = Warn
		}
		if p.File != "" {
			where := p.File
			if p.Line > 0 {
				where = fmt.Sprintf("%s:%d", p.File, p.Line)
			}
			c.Detail = where + ": " + p.Detail
		}
		checks = append(checks, c)
	}
	for _, name := range cfg.AppNames() {
		a := set[name]
		for platform, v := range map[string]*versions.Version{"ios": a.IOS, "android": a.Android} {
			if v != nil && !byApp[name+" "+platform] {
				checks = append(checks, Check{Status: OK, Name: name + " " + platform,
					Detail: fmt.Sprintf("version %s (build %d) from tie", v, v.Build())})
			}
		}
	}
	sort.SliceStable(checks, func(i, j int) bool { return checks[i].Name < checks[j].Name })
	return checks
}

func stringChecks(cfg *config.Config) []Check {
	cat, problems := l10n.Read(cfg)
	var checks []Check
	if cat != nil {
		checks = append(checks, Check{Status: OK, Name: "strings",
			Detail: fmt.Sprintf("%d keys in %d %s, from %s", len(cat.Keys), len(cat.Locales), plural(len(cat.Locales), "locale"), cfg.Strings.Source)})
	}
	for _, p := range append(problems, l10n.Lint(cfg, cat)...) {
		c := Check{Status: Fail, Name: "strings", Detail: p.String(), Fix: p.Fix}
		if p.Severity == l10n.Warn {
			c.Status = Warn
		}
		checks = append(checks, c)
	}
	return checks
}

func iconChecks(cfg *config.Config) []Check {
	outs, problems := icons.Plan(cfg)
	var checks []Check
	if outs != nil {
		badges := 0
		for _, name := range cfg.AppNames() {
			app := cfg.Apps[name]
			if app.IOS != nil {
				for _, b := range app.IOS.Configurations {
					if b.Badge != "" {
						badges++
					}
				}
			}
			if app.Android != nil {
				for _, b := range app.Android.BuildTypes {
					if b.Badge != "" {
						badges++
					}
				}
			}
		}
		checks = append(checks, Check{Status: OK, Name: "icons",
			Detail: fmt.Sprintf("%d %s, %d badged %s, from %s", len(cfg.Apps), plural(len(cfg.Apps), "app"), badges, plural(badges, "build"), cfg.Icons.Source)})
	}
	for _, p := range append(problems, icons.Lint(cfg)...) {
		name := "icons"
		if p.App != "" {
			name = p.App + " " + p.Platform
		}
		c := Check{Status: Fail, Name: strings.TrimSpace(name), Detail: p.String(), Fix: p.Fix}
		if p.Severity == icons.Warn {
			c.Status = Warn
		}
		checks = append(checks, c)
	}
	return checks
}

// Failed says whether any check failed.
func Failed(checks []Check) bool {
	for _, c := range checks {
		if c.Status == Fail {
			return true
		}
	}
	return false
}

// Print writes checks for people: a mark, a name and the detail, then the fix.
func Print(w io.Writer, checks []Check) {
	width := 0
	for _, c := range checks {
		width = max(width, len(c.Name))
	}
	for _, c := range checks {
		mark := [...]string{"✓", "!", "✗"}[c.Status]
		fmt.Fprintf(w, "%s %-*s  %s\n", mark, width, c.Name, c.Detail)
		if c.Fix != "" {
			fmt.Fprintf(w, "  %-*s  → %s\n", width, "", c.Fix)
		}
	}
}

// PrintJSON writes checks for scripts and agents.
func PrintJSON(w io.Writer, checks []Check) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		OK     bool    `json:"ok"`
		Checks []Check `json:"checks"`
	}{!Failed(checks), checks})
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
