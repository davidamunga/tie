package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/icons"
	"github.com/davidamunga/tie/internal/manifest"
)

func init() {
	generators = append(generators, generator{
		name:    "icons",
		enabled: func(c *config.Config) bool { return c.Icons != nil },
		generate: func(c *config.Config) ([]gen.Output, error) {
			outs, problems := icons.Plan(c)
			if outs == nil {
				return nil, iconsError(problems)
			}
			return outs, nil
		},
		lint: func(c *config.Config) []gen.Change {
			var out []gen.Change
			for _, p := range icons.Lint(c) {
				if p.InCheck {
					out = append(out, gen.Change{Path: p.File, Status: gen.Overridden, Owner: "icons", Detail: p.Detail, Fix: p.Fix})
				}
			}
			return out
		},
	})
}

// iconsError lists the sources' failures as one error.
func iconsError(problems []icons.Problem) error {
	var lines []string
	for _, p := range problems {
		if p.Severity == icons.Fail {
			line := p.String()
			if p.Fix != "" {
				line += " (" + p.Fix + ")"
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 1 {
		return errors.New("icons: " + lines[0])
	}
	return fmt.Errorf("icons: %d problems:\n  %s", len(lines), strings.Join(lines, "\n  "))
}

func iconsCmd(args []string) error {
	var c common
	var force bool
	fs := newFlags("icons", &c)
	fs.BoolVar(&force, "force", false, "replace icon files tie didn't write")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	sub := ""
	if len(pos) > 0 {
		sub, pos = pos[0], pos[1:]
	}
	if len(pos) > 0 {
		return usageError{fmt.Errorf("icons: unexpected argument %q", pos[0])}
	}
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	switch sub {
	case "":
		if cfg.Icons == nil {
			if done, err := removeOld(c, cfg, "icons"); done {
				return err
			}
			return errors.New(`tie.json has no icons block: run tie icons import, or add one ("icons": {"source": "icons"})`)
		}
		return writeIcons(c, cfg, force, nil)
	case "import":
		return iconsImport(c, cfg)
	}
	return usageError{fmt.Errorf("icons: unknown command %q (import)", sub)}
}

// writeIcons writes the icons; removed lists files import deleted, to report with them.
func writeIcons(c common, cfg *config.Config, force bool, removed []string) error {
	outs, problems := icons.Plan(cfg)
	var changes []gen.Change
	var runErr error
	if outs == nil {
		runErr = iconsError(problems)
	} else {
		m, err := manifest.Load(cfg.Root)
		if err != nil {
			return err
		}
		changes, runErr = gen.Run(cfg.Root, m, "icons", outs, gen.Options{Force: force})
		if changes != nil {
			if err := m.Save(cfg.Root, versionString()); err != nil {
				return err
			}
		}
	}
	lint := icons.Lint(cfg)
	all := append(problems, lint...)
	if c.json {
		out := struct {
			Removed  []string        `json:"removed,omitempty"`
			Files    []gen.Change    `json:"files"`
			Problems []icons.Problem `json:"problems"`
			Error    string          `json:"error,omitempty"`
		}{removed, nonNilChanges(changes), all, ""}
		if out.Problems == nil {
			out.Problems = []icons.Problem{}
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
	if outs == nil {
		for _, p := range all {
			if p.Severity == icons.Warn {
				printIconProblem(p)
			}
		}
		return runErr
	}
	for _, p := range removed {
		fmt.Fprintf(stdout, "  - %s  removed\n", p)
	}
	printChanges(changes)
	if len(all) > 0 {
		fmt.Fprintln(stdout)
		for _, p := range all {
			printIconProblem(p)
		}
	}
	return runErr
}

func printIconProblem(p icons.Problem) {
	mark := "✗"
	if p.Severity == icons.Warn {
		mark = "!"
	}
	fmt.Fprintf(stdout, "  %s %s\n", mark, p.String())
	if p.Fix != "" {
		fmt.Fprintf(stdout, "    → %s\n", p.Fix)
	}
}

// iconsImport copies each app's current icon into icons/, then writes tie's icons in place of
// the project's.
func iconsImport(c common, cfg *config.Config) error {
	cfgChanged := false
	if cfg.Icons == nil {
		cfg.Icons = &config.Icons{Source: "icons"}
		cfgChanged = true
	}
	var missing []string
	for _, app := range cfg.AppNames() {
		if _, err := os.Stat(cfg.Abs(icons.SourcePath(cfg, app))); err == nil {
			if !c.json {
				fmt.Fprintf(stdout, "%s: kept %s\n", app, icons.SourcePath(cfg, app))
			}
			continue
		}
		f := icons.FindExisting(cfg, app)
		if f.Icon == nil {
			missing = append(missing, app)
			continue
		}
		wrote, err := icons.WriteSource(cfg, f)
		if err != nil {
			return err
		}
		if !c.json {
			fmt.Fprintf(stdout, "%s: %s from %s (%d×%d)\n", app, wrote[0], f.Icon.Path, f.Icon.Size, f.Icon.Size)
			for _, w := range wrote[1:] {
				fmt.Fprintf(stdout, "%s: %s\n", app, w)
			}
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
		if !c.json {
			fmt.Fprintln(stdout, "tie.json: added the icons block")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("found no icon for %s: add %s, then run tie icons --force", strings.Join(missing, ", "), icons.SourcePath(cfg, missing[0]))
	}

	// The files tie will write, ignoring the project's files they clash with: import removes those.
	srcs, problems := icons.Read(cfg)
	if srcs == nil {
		return iconsError(problems)
	}
	outs, more := icons.Generate(cfg, srcs)
	var fails []icons.Problem
	for _, p := range more {
		if p.Severity == icons.Fail && !p.Clash {
			fails = append(fails, p)
		}
	}
	if len(fails) > 0 {
		return iconsError(fails)
	}
	removed := icons.Replaced(cfg, outs)
	for _, p := range removed {
		if err := os.Remove(cfg.Abs(p)); err != nil {
			return err
		}
	}
	if !c.json {
		fmt.Fprintln(stdout)
	}
	if err := writeIcons(c, cfg, true, removed); err != nil {
		return err
	}
	if !c.json && len(cfg.Icons.Badges) == 0 {
		fmt.Fprintln(stdout, "\nNext: to tell builds apart on a device, add icons.badges to tie.json and give a configuration or build type a badge.")
	}
	return nil
}
