package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/l10n"
	"github.com/davidamunga/tie/internal/manifest"
)

func init() {
	generators = append(generators, generator{
		name:    "strings",
		enabled: func(c *config.Config) bool { return c.Strings != nil },
		generate: func(c *config.Config) ([]gen.Output, error) {
			cat, problems := l10n.Read(c)
			if cat == nil {
				return nil, sourceError(problems)
			}
			return l10n.Generate(c, cat), nil
		},
		lint: func(c *config.Config) []gen.Change {
			cat, _ := l10n.Read(c)
			var out []gen.Change
			for _, p := range l10n.Lint(c, cat) {
				if p.InCheck {
					out = append(out, gen.Change{Path: p.File, Status: gen.Overridden, Owner: "strings", Detail: p.Detail, Fix: p.Fix})
				}
			}
			return out
		},
	})
}

// sourceError lists the source's failures as one error.
func sourceError(problems []l10n.Problem) error {
	var lines []string
	for _, p := range problems {
		if p.Severity == l10n.Fail {
			line := p.String()
			if p.Fix != "" {
				line += " (" + p.Fix + ")"
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 1 {
		return errors.New("strings: " + lines[0])
	}
	return fmt.Errorf("strings: %d problems in the source:\n  %s", len(lines), strings.Join(lines, "\n  "))
}

func stringsCmd(args []string) error {
	var c common
	var force, accept bool
	var iosFile, androidFile, area string
	fs := newFlags("strings", &c)
	fs.BoolVar(&force, "force", false, "replace strings files tie didn't write")
	fs.StringVar(&iosFile, "ios", "", "import: the .xcstrings or .strings file to read")
	fs.StringVar(&androidFile, "android", "", "import: the strings.xml to read")
	fs.StringVar(&area, "area", "app", "import: the area the strings go under (strings/<locale>/<area>.json)")
	fs.BoolVar(&accept, "accept", false, "import: merge the matches the report proposes")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	sub := ""
	if len(pos) > 0 {
		sub, pos = pos[0], pos[1:]
	}
	if len(pos) > 0 {
		return usageError{fmt.Errorf("strings: unexpected argument %q", pos[0])}
	}
	switch sub {
	case "":
		cfg, err := config.Load(c.config)
		if err != nil {
			return err
		}
		if cfg.Strings == nil {
			if done, err := removeOld(c, cfg, "strings"); done {
				return err
			}
			return errors.New(`tie.json has no strings block: run tie strings import, or add one ("strings": {"source": "strings", "base": "en-US", ...})`)
		}
		return writeStrings(c, cfg, force)
	case "import":
		return stringsImport(c, iosFile, androidFile, area, accept)
	}
	return usageError{fmt.Errorf("strings: unknown command %q (import)", sub)}
}

func writeStrings(c common, cfg *config.Config, force bool) error {
	cat, problems := l10n.Read(cfg)
	if cat == nil {
		if c.json {
			printJSON(struct {
				Problems []l10n.Problem `json:"problems"`
			}{problems})
			return errSilent
		}
		return sourceError(problems)
	}
	m, err := manifest.Load(cfg.Root)
	if err != nil {
		return err
	}
	changes, runErr := gen.Run(cfg.Root, m, "strings", l10n.Generate(cfg, cat), gen.Options{Force: force})
	if changes != nil {
		if err := m.Save(cfg.Root, versionString()); err != nil {
			return err
		}
	}
	lint := l10n.Lint(cfg, cat)
	if c.json {
		out := struct {
			Keys     int            `json:"keys"`
			Locales  []string       `json:"locales"`
			Files    []gen.Change   `json:"files"`
			Problems []l10n.Problem `json:"problems"`
			Error    string         `json:"error,omitempty"`
		}{len(cat.Keys), tags(cat), nonNilChanges(changes), append(nonNilProblems(problems), lint...), ""}
		if runErr != nil {
			out.Error = runErr.Error()
		}
		if err := printJSON(out); err != nil {
			return err
		}
		if runErr != nil {
			return errSilent
		}
		return nil
	}
	fmt.Fprintf(stdout, "%d keys in %s\n", len(cat.Keys), strings.Join(tags(cat), ", "))
	printChanges(changes)
	all := append(problems, lint...)
	if len(all) > 0 {
		fmt.Fprintln(stdout)
		for _, p := range all {
			printL10nProblem(p)
		}
	}
	return runErr
}

func tags(cat *l10n.Catalog) []string {
	var out []string
	for _, l := range cat.Locales {
		out = append(out, l.Tag)
	}
	return out
}

func nonNilProblems(ps []l10n.Problem) []l10n.Problem {
	if ps == nil {
		return []l10n.Problem{}
	}
	return ps
}

func printL10nProblem(p l10n.Problem) {
	mark := "✗"
	if p.Severity == l10n.Warn {
		mark = "!"
	}
	fmt.Fprintf(stdout, "  %s %s\n", mark, p.String())
	if p.Fix != "" {
		fmt.Fprintf(stdout, "    → %s\n", p.Fix)
	}
}

// --- import ----------------------------------------------------------------------------------------

func stringsImport(c common, iosFile, androidFile, area string, accept bool) error {
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	if !segmentOK(area) {
		return usageError{fmt.Errorf("strings import: --area is a key part, like calls or settings, not %q", area)}
	}
	added, cfgChanged := false, false
	if cfg.Strings == nil {
		cfg.Strings = defaultStrings(cfg)
		added, cfgChanged = true, true
	}
	s := cfg.Strings
	base := s.Base
	if iosFile == "" && androidFile == "" {
		iosFile, androidFile = findNativeStrings(cfg)
		if iosFile == "" && androidFile == "" {
			return errors.New("found no strings to import: give --ios <.xcstrings or .strings file> and/or --android <strings.xml>")
		}
	}
	var ios, android []l10n.Native
	var skipped []l10n.Skipped
	if androidFile != "" {
		a, sk, err := l10n.ReadAndroid(cfg.Abs(androidFile), base)
		if err != nil {
			return err
		}
		android, skipped = a, append(skipped, sk...)
		if s.Android == nil {
			s.Android = &config.AndroidStrings{Out: rel(cfg, filepath.Dir(filepath.Dir(cfg.Abs(androidFile))))}
			cfgChanged = true
		}
	}
	if iosFile != "" {
		var i []l10n.Native
		var sk []l10n.Skipped
		var err error
		if strings.HasSuffix(iosFile, ".xcstrings") {
			i, sk, err = l10n.ReadXCStrings(cfg.Abs(iosFile), base)
		} else {
			dev := "en"
			if p := l10n.IOSProject(cfg); p != nil {
				dev = p.DevelopmentRegion
			}
			i, sk, err = l10n.ReadLegacyStrings(cfg.Abs(iosFile), base, dev)
		}
		if err != nil {
			return err
		}
		ios, skipped = i, append(skipped, sk...)
		if s.IOS == nil {
			dir := filepath.Dir(cfg.Abs(iosFile))
			if strings.HasSuffix(dir, ".lproj") {
				dir = filepath.Dir(dir)
			}
			s.IOS = &config.IOSStrings{Out: rel(cfg, dir)}
			cfgChanged = true
		}
	}

	// Keys already in the source can't be taken again.
	taken := map[string]bool{}
	if !added {
		if cat, _ := l10n.Read(cfg); cat != nil {
			for _, k := range cat.Keys {
				taken[k] = true
			}
		}
	}
	planned, report := l10n.PlanImport(area, base, ios, android, taken)
	for i := range skipped {
		skipped[i].File = rel(cfg, skipped[i].File)
	}
	report.Skipped = skipped
	if report.Skipped == nil {
		report.Skipped = []l10n.Skipped{}
	}
	src := cfg.Abs(s.Source)
	reportPath := filepath.Join(src, "import-report.json")

	// With both platforms, the matches are a proposal until --accept.
	if len(ios) > 0 && len(android) > 0 && !accept {
		if err := os.MkdirAll(src, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(reportPath, marshalJSON(report), 0o644); err != nil {
			return err
		}
		if c.json {
			return printJSON(struct {
				Report  string      `json:"report"`
				Written bool        `json:"written"`
				Result  l10n.Report `json:"result"`
			}{rel(cfg, reportPath), false, report})
		}
		fmt.Fprintf(stdout, "%d strings match on both platforms, %d are Android only, %d iOS only, %d left where they are.\n",
			len(report.Matches), len(report.AndroidOnly), len(report.IOSOnly), len(report.Skipped))
		fmt.Fprintf(stdout, "Wrote %s. Check the matches, then run:\n  tie strings import --accept", rel(cfg, reportPath))
		if iosFile != "" {
			fmt.Fprintf(stdout, " --ios %s", iosFile)
		}
		if androidFile != "" {
			fmt.Fprintf(stdout, " --android %s", androidFile)
		}
		fmt.Fprintf(stdout, " --area %s\n", area)
		return nil
	}

	written, err := l10n.WriteImport(src, area, planned)
	if err != nil {
		return err
	}
	// The hand-written Android files lose what tie now writes, so the names aren't defined twice.
	var removedFrom []string
	if androidFile != "" {
		var names []string
		for _, n := range android {
			names = append(names, n.Name)
		}
		removedFrom, err = l10n.RemoveAndroid(cfg.Abs(androidFile), names)
		if err != nil {
			return err
		}
	}
	if cfgChanged {
		data, err := cfg.Marshal()
		if err != nil {
			return err
		}
		if err := os.WriteFile(cfg.Path, data, 0o644); err != nil {
			return err
		}
	}
	if len(ios) > 0 && len(android) > 0 {
		os.WriteFile(reportPath, marshalJSON(report), 0o644)
	}

	for i := range written {
		written[i] = rel(cfg, written[i])
	}
	for i := range removedFrom {
		removedFrom[i] = rel(cfg, removedFrom[i])
	}
	if c.json {
		return printJSON(struct {
			Written     []string    `json:"written"`
			RemovedFrom []string    `json:"removedFrom"`
			Result      l10n.Report `json:"result"`
		}{written, nonNilStrings(removedFrom), report})
	}
	fmt.Fprintf(stdout, "Imported %d strings into %s/ (area %s):\n", len(planned), s.Source, area)
	for _, w := range written {
		fmt.Fprintf(stdout, "  ✓ %s\n", w)
	}
	for _, r := range removedFrom {
		fmt.Fprintf(stdout, "  ✓ %s: removed the strings tie now writes\n", r)
	}
	if added {
		fmt.Fprintln(stdout, "  ✓ tie.json: added the strings block")
	}
	if len(report.Skipped) > 0 {
		fmt.Fprintf(stdout, "\nLeft where they are (%d):\n", len(report.Skipped))
		for _, sk := range report.Skipped {
			fmt.Fprintf(stdout, "  ! %s %s: %s\n", sk.Platform, sk.Name, sk.Reason)
		}
	}
	if len(report.IOSCallSites) > 0 {
		fmt.Fprintf(stdout, "\niOS code that reads these %d strings must now name the %s table (tableName: %q, or table: %q),\nthen delete them from the old table:\n", len(report.IOSCallSites), l10n.Table(s), l10n.Table(s), l10n.Table(s))
		for i, k := range report.IOSCallSites {
			if i == 10 {
				fmt.Fprintf(stdout, "  … and %d more (in the report: tie strings import --json)\n", len(report.IOSCallSites)-10)
				break
			}
			fmt.Fprintf(stdout, "  %q\n", k)
		}
	}
	fmt.Fprintln(stdout, "\nNext: tie strings, then tie doctor")
	return nil
}

func segmentOK(s string) bool {
	if s == "" || s == "ios" || s == "android" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// defaultStrings is the strings block import adds: the base from the iOS project's development
// region, or en.
func defaultStrings(cfg *config.Config) *config.Strings {
	base := "en"
	if p := l10n.IOSProject(cfg); p != nil && p.DevelopmentRegion != "" {
		base = p.DevelopmentRegion
	}
	return &config.Strings{Source: "strings", Base: base}
}

// findNativeStrings looks for the first app's strings: Localizable.xcstrings (or
// en.lproj/Localizable.strings) under the iOS app, and res/values/strings.xml in the Android app.
func findNativeStrings(cfg *config.Config) (ios, android string) {
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		if a := app.Android; a != nil && android == "" {
			p := filepath.Join(a.Path, "src", "main", "res", "values", "strings.xml")
			if _, err := os.Stat(cfg.Abs(p)); err == nil {
				android = p
			}
		}
		if a := app.IOS; a != nil && ios == "" {
			var found []string
			filepath.WalkDir(cfg.Abs(a.Path), func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "build") {
					return filepath.SkipDir
				}
				if d.Name() == "Localizable.xcstrings" || d.Name() == "Localizable.strings" && filepath.Base(filepath.Dir(p)) == "en.lproj" {
					found = append(found, p)
				}
				return nil
			})
			sort.Strings(found)
			if len(found) > 0 {
				ios = rel(cfg, found[0])
			}
		}
	}
	return ios, android
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// rel is a path relative to tie.json, with forward slashes.
func rel(cfg *config.Config, p string) string {
	if r, err := filepath.Rel(cfg.Root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

func marshalJSON(v any) []byte {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return []byte(b.String())
}
