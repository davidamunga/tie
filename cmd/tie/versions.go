package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/manifest"
	"github.com/davidamunga/tie/internal/versions"
)

func init() {
	generators = append(generators, generator{
		name:    "versions",
		enabled: func(c *config.Config) bool { return c.Versions != nil },
		generate: func(c *config.Config) ([]gen.Output, error) {
			set, err := versions.Load(c)
			if err != nil {
				return nil, err
			}
			return versions.Generate(c, set), nil
		},
		lint: func(c *config.Config) []gen.Change {
			var out []gen.Change
			for _, p := range versions.Lint(c) {
				if !p.InCheck {
					continue
				}
				path := p.File
				if p.Line > 0 {
					path = fmt.Sprintf("%s:%d", p.File, p.Line)
				}
				out = append(out, gen.Change{Path: path, Status: gen.Overridden, Owner: "versions", Detail: p.Detail, Fix: p.Fix})
			}
			return out
		},
	})
}

// parseArgs parses flags wherever they are among the arguments, and returns the others.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(stdout, usage)
				return nil, errSilent
			}
			return nil, usageError{fmt.Errorf("%s: %w", fs.Name(), err)}
		}
		args = fs.Args()
		if len(args) == 0 {
			setupLog(flagOn(fs, "verbose"), flagOn(fs, "json"))
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func versionsCmd(args []string) error {
	var c common
	var platform string
	var force bool
	fs := newFlags("versions", &c)
	fs.StringVar(&platform, "platform", "", "ios or android: only that platform's version")
	fs.BoolVar(&force, "force", false, "replace version files tie didn't write")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if platform != "" && platform != "ios" && platform != "android" {
		return usageError{fmt.Errorf("versions: --platform is ios or android, not %q", platform)}
	}
	sub := ""
	if len(pos) > 0 {
		sub, pos = pos[0], pos[1:]
	}
	switch sub {
	case "":
		if len(pos) > 0 {
			return usageError{fmt.Errorf("versions: unexpected argument %q", pos[0])}
		}
		cfg, err := config.Load(c.config)
		if err != nil {
			return err
		}
		if cfg.Versions == nil {
			if done, err := removeOld(c, cfg, "versions"); done {
				return err
			}
		}
		set, err := versions.Load(cfg)
		if err != nil {
			return err
		}
		return writeVersions(c, cfg, set, force, "")
	case "bump", "set":
		return versionsChange(c, sub, pos, platform, force)
	case "import":
		if len(pos) > 0 {
			return usageError{fmt.Errorf("versions import: unexpected argument %q", pos[0])}
		}
		cfg, err := config.Load(c.config)
		if err != nil {
			return err
		}
		res, err := importVersions(cfg, true)
		if err != nil {
			return err
		}
		if c.json {
			return printJSON(res)
		}
		printImport(res)
		fmt.Fprintln(stdout, "\nNext: tie versions, then tie versions setup")
		return nil
	case "setup":
		if len(pos) > 0 {
			return usageError{fmt.Errorf("versions setup: unexpected argument %q", pos[0])}
		}
		return versionsSetup(c)
	}
	return usageError{fmt.Errorf("versions: unknown command %q (bump, set, import or setup)", sub)}
}

// versionsChange runs `tie versions bump <app> <part>` and `tie versions set <app> <version>`.
// With one app, <app> can be left out.
func versionsChange(c common, sub string, pos []string, platform string, force bool) error {
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	what := map[string]string{"bump": "major|minor|patch", "set": "<version>"}[sub]
	var name, arg string
	switch {
	case len(pos) == 2:
		name, arg = pos[0], pos[1]
	case len(pos) == 1 && len(cfg.Apps) == 1:
		name, arg = cfg.AppNames()[0], pos[0]
	default:
		return usageError{fmt.Errorf("versions %s: usage: tie versions %s <app> %s [--platform ios|android] (apps: %s)", sub, sub, what, strings.Join(cfg.AppNames(), ", "))}
	}
	app, ok := cfg.Apps[name]
	if !ok {
		return fmt.Errorf("unknown app %q (one of: %s)", name, strings.Join(cfg.AppNames(), ", "))
	}
	if platform == "ios" && app.IOS == nil || platform == "android" && app.Android == nil {
		return fmt.Errorf("%s has no %s app", name, platformName(platform))
	}
	set, err := versions.Load(cfg)
	if err != nil {
		return err
	}
	if cfg.Versions.Source == versions.Changesets {
		return errors.New("versions come from Changesets here (versions/<app>-<platform>/package.json): add a changeset and run changeset version, then tie versions")
	}

	a := set[name]
	change := func(v *versions.Version) (*versions.Version, error) {
		if v == nil {
			return nil, nil
		}
		var nv versions.Version
		var err error
		if sub == "bump" {
			nv, err = v.Bump(arg)
		} else {
			nv, err = versions.Parse(arg)
		}
		if err != nil {
			return nil, err
		}
		return &nv, nil
	}
	if platform != "android" {
		if a.IOS, err = change(a.IOS); err != nil {
			return err
		}
	}
	if platform != "ios" {
		if a.Android, err = change(a.Android); err != nil {
			return err
		}
	}
	set[name] = a
	if err := set.Save(cfg); err != nil {
		return err
	}
	return writeVersions(c, cfg, set, force, name)
}

func writeVersions(c common, cfg *config.Config, set versions.Set, force bool, changed string) error {
	m, err := manifest.Load(cfg.Root)
	if err != nil {
		return err
	}
	changes, runErr := gen.Run(cfg.Root, m, "versions", versions.Generate(cfg, set), gen.Options{Force: force})
	if changes != nil {
		if err := m.Save(cfg.Root, versionString()); err != nil {
			return err
		}
	}
	var problems []versions.Problem
	for _, p := range versions.Lint(cfg) {
		if p.InCheck {
			problems = append(problems, p)
		}
	}

	if c.json {
		type appVersions struct {
			IOS     string `json:"ios,omitempty"`
			Android string `json:"android,omitempty"`
		}
		out := struct {
			Versions map[string]appVersions `json:"versions"`
			Files    []gen.Change           `json:"files"`
			Problems []versions.Problem     `json:"problems"`
			Error    string                 `json:"error,omitempty"`
		}{Versions: map[string]appVersions{}, Files: nonNilChanges(changes), Problems: problems}
		for name, a := range set {
			var av appVersions
			if a.IOS != nil {
				av.IOS = a.IOS.String()
			}
			if a.Android != nil {
				av.Android = a.Android.String()
			}
			out.Versions[name] = av
		}
		if out.Problems == nil {
			out.Problems = []versions.Problem{}
		}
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

	for _, name := range cfg.AppNames() {
		if changed != "" && name != changed {
			continue
		}
		a := set[name]
		var parts []string
		if a.IOS != nil {
			parts = append(parts, fmt.Sprintf("iOS %s (build %d)", a.IOS, a.IOS.Build()))
		}
		if a.Android != nil {
			parts = append(parts, fmt.Sprintf("Android %s (build %d)", a.Android, a.Android.Build()))
		}
		fmt.Fprintf(stdout, "%s: %s\n", name, strings.Join(parts, ", "))
	}
	printChanges(changes)
	if len(problems) > 0 {
		fmt.Fprintf(stdout, "\nThese override tie's version, so builds won't use it yet:\n")
		for _, p := range problems {
			printProblem(p)
		}
		fmt.Fprintln(stdout, "\nAll the steps: tie versions setup")
	}
	return runErr
}

func printChanges(changes []gen.Change) {
	for _, ch := range changes {
		mark := "✓"
		switch ch.Status {
		case gen.Unchanged:
			continue
		case gen.Foreign, gen.Released:
			mark = "!"
		}
		fmt.Fprintf(stdout, "  %s %s  %s", mark, ch.Path, ch.Status)
		if ch.Detail != "" {
			fmt.Fprintf(stdout, ": %s", ch.Detail)
		}
		fmt.Fprintln(stdout)
		if ch.Fix != "" && ch.Status == gen.Foreign {
			fmt.Fprintf(stdout, "    → %s\n", ch.Fix)
		}
	}
}

func printProblem(p versions.Problem) {
	mark := "✗"
	if p.Severity == versions.Warn {
		mark = "!"
	}
	where := p.File
	if p.Line > 0 {
		where = fmt.Sprintf("%s:%d", p.File, p.Line)
	}
	if where != "" {
		where += ": "
	}
	fmt.Fprintf(stdout, "  %s %s%s\n    → %s\n", mark, where, p.Detail, p.Fix)
}

type importResult struct {
	Source   string            `json:"source"`
	Written  bool              `json:"written"`
	Versions map[string]string `json:"versions"`
	Notes    []string          `json:"notes"`
}

// importVersions starts tie's versions from what the projects have today: it writes
// versions.json (or uses Changesets' files when the repo has them) and adds the versions block
// to tie.json.
// With writeConfig false, the caller writes tie.json.
func importVersions(cfg *config.Config, writeConfig bool) (*importResult, error) {
	if cfg.Versions != nil {
		return nil, fmt.Errorf("tie.json already has a versions block (source %s): change versions with tie versions set or bump", cfg.Versions.Source)
	}
	res := &importResult{Versions: map[string]string{}, Notes: []string{}}

	// Changesets' layout, when every app and platform has its package.json.
	changesets := true
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		for p, has := range map[string]bool{"ios": app.IOS != nil, "android": app.Android != nil} {
			if _, err := os.Stat(cfg.Abs(versions.ChangesetsPath(name, p))); has && err != nil {
				changesets = false
			}
		}
	}
	if changesets {
		cfg.Versions = &config.Versions{Source: versions.Changesets}
		set, err := versions.Load(cfg)
		if err != nil {
			cfg.Versions = nil
			return nil, err
		}
		res.Source = versions.Changesets
		res.Notes = append(res.Notes, "versions/<app>-<platform>/package.json found: tie reads Changesets' versions, and Changesets bumps them")
		fillVersions(res, set)
	} else {
		const file = "versions.json"
		if _, err := os.Stat(cfg.Abs(file)); err == nil {
			// A versions.json in tie's format, for these apps: use it as it is.
			cfg.Versions = &config.Versions{Source: file}
			set, err := versions.Load(cfg)
			if err != nil {
				cfg.Versions = nil
				return nil, fmt.Errorf("%s already exists and isn't tie's (%v): move it, then run tie versions import", file, err)
			}
			res.Source = file
			res.Notes = append(res.Notes, file+" found: tie uses its versions")
			fillVersions(res, set)
			if writeConfig {
				data, err := cfg.Marshal()
				if err != nil {
					return nil, err
				}
				return res, os.WriteFile(cfg.Path, data, 0o644)
			}
			return res, nil
		}
		set, notes := versions.Current(cfg)
		cfg.Versions = &config.Versions{Source: file}
		if err := set.Save(cfg); err != nil {
			return nil, err
		}
		res.Source, res.Written = file, true
		res.Notes = append(res.Notes, notes...)
		fillVersions(res, set)
	}

	if !writeConfig {
		return res, nil
	}
	data, err := cfg.Marshal()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(cfg.Path, data, 0o644); err != nil {
		return nil, err
	}
	return res, nil
}

func fillVersions(res *importResult, set versions.Set) {
	for name, a := range set {
		var parts []string
		if a.IOS != nil {
			parts = append(parts, "iOS "+a.IOS.String())
		}
		if a.Android != nil {
			parts = append(parts, "Android "+a.Android.String())
		}
		res.Versions[name] = strings.Join(parts, ", ")
	}
}

func printImport(res *importResult) {
	if res.Written {
		fmt.Fprintf(stdout, "Wrote %s, from the projects' current versions:\n", res.Source)
	} else {
		fmt.Fprintf(stdout, "Versions come from %s:\n", res.Source)
	}
	for _, name := range config.SortedKeys(res.Versions) {
		fmt.Fprintf(stdout, "  %s: %s\n", name, res.Versions[name])
	}
	for _, n := range res.Notes {
		fmt.Fprintf(stdout, "  ! %s\n", n)
	}
}

func versionsSetup(c common) error {
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	if cfg.Versions == nil {
		return errors.New(`tie.json has no "versions" block: run tie versions import first`)
	}
	steps := versions.Setup(cfg)
	if c.json {
		return printJSON(struct {
			Steps []versions.Step `json:"steps"`
		}{steps})
	}
	last := ""
	for _, s := range steps {
		if head := s.App + ", " + platformName(s.Platform); head != last {
			if last != "" {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintln(stdout, head)
			last = head
		}
		mark := "•"
		if s.Done {
			mark = "✓"
		}
		where := s.File
		if s.Line > 0 {
			where = fmt.Sprintf("%s:%d", s.File, s.Line)
		}
		if where != "" && !strings.HasPrefix(s.Do, s.File) {
			fmt.Fprintf(stdout, "  %s %s: %s\n", mark, where, s.Do)
		} else {
			fmt.Fprintf(stdout, "  %s %s\n", mark, s.Do)
		}
		if s.Code != "" && !s.Done {
			for _, l := range strings.Split(strings.TrimRight(s.Code, "\n"), "\n") {
				fmt.Fprintf(stdout, "      %s\n", l)
			}
		}
	}
	fmt.Fprintln(stdout, "\nThen run tie doctor to check.")
	return nil
}
