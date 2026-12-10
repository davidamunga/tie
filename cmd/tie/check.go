package main

import (
	"fmt"
	"slices"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/doctor"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/manifest"
	"github.com/davidamunga/tie/internal/versions"
)

// A generator is one tie command that writes files: versions, strings or icons.
type generator struct {
	name     string // the command, and the owner recorded in the manifest
	enabled  func(*config.Config) bool
	generate func(*config.Config) ([]gen.Output, error)
	// lint finds project settings that override the generated files, which fail check too.
	lint func(*config.Config) []gen.Change
}

// generators are the commands that write files. Each release adds one.
var generators []generator

func doctorCmd(args []string) error {
	var c common
	fs := newFlags("doctor", &c)
	if err := parse(fs, args); err != nil {
		return err
	}
	cfg, err := config.Load(c.config)
	checks := doctor.Checks(cfg, err)
	var steps []versions.Step
	if err == nil {
		steps = setupSteps(cfg)
	}
	if c.json {
		if steps == nil {
			steps = []versions.Step{}
		}
		if err := printJSON(struct {
			OK     bool            `json:"ok"`
			Checks []doctor.Check  `json:"checks"`
			Steps  []versions.Step `json:"steps"`
		}{!doctor.Failed(checks), checks, steps}); err != nil {
			return err
		}
	} else {
		doctor.Print(stdout, checks)
		if len(steps) > 0 {
			fmt.Fprintln(stdout, "\nTo use tie's versions, a build needs these lines:")
			printSteps(steps)
		}
	}
	if doctor.Failed(checks) {
		return errSilent
	}
	return nil
}

func checkCmd(args []string) error {
	var c common
	fs := newFlags("check", &c)
	if err := parse(fs, args); err != nil {
		return err
	}
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	m, err := manifest.Load(cfg.Root)
	if err != nil {
		return err
	}

	var changes []gen.Change
	ran := 0
	known := map[string]bool{}
	for _, g := range generators {
		known[g.name] = true
		if !g.enabled(cfg) {
			// Files it wrote before its block left tie.json.
			cs, err := gen.Run(cfg.Root, m, g.name, nil, gen.Options{Check: true})
			if err != nil {
				return err
			}
			for i := range cs {
				cs[i].Detail = fmt.Sprintf("tie.json has no %s block now", g.name)
			}
			changes = append(changes, cs...)
			continue
		}
		ran++
		outs, err := g.generate(cfg)
		if err != nil {
			return fmt.Errorf("%s: %w", g.name, err)
		}
		cs, err := gen.Run(cfg.Root, m, g.name, outs, gen.Options{Check: true})
		if err != nil {
			return err
		}
		changes = append(changes, cs...)
		if g.lint != nil {
			changes = append(changes, g.lint(cfg)...)
		}
	}
	// Files a newer tie wrote, with a command this one doesn't have.
	for _, p := range config.SortedKeys(m.Files) {
		if owner := m.Files[p].Owner; !known[owner] {
			changes = append(changes, gen.Change{Path: p, Status: gen.Extra, Owner: owner,
				Detail: fmt.Sprintf("written by tie %s, which this tie (%s) doesn't have", owner, versionString()),
				Fix:    "upgrade tie (brew upgrade tie)"})
		}
	}

	failed := slices.DeleteFunc(slices.Clone(changes), func(c gen.Change) bool { return !c.Failed() })
	if c.json {
		if err := printJSON(struct {
			OK    bool         `json:"ok"`
			Files []gen.Change `json:"files"`
		}{len(failed) == 0, nonNilChanges(changes)}); err != nil {
			return err
		}
	} else {
		switch {
		case len(failed) > 0:
			for _, ch := range failed {
				fmt.Fprintf(stdout, "✗ %s  %s", ch.Path, ch.Status)
				if ch.Detail != "" {
					fmt.Fprintf(stdout, ": %s", ch.Detail)
				}
				fmt.Fprintf(stdout, "\n  → %s\n", ch.Fix)
			}
			fmt.Fprintf(stdout, "\n%d %s to fix.\n", len(failed), map[bool]string{true: "problem", false: "problems"}[len(failed) == 1])
		case ran == 0:
			fmt.Fprintln(stdout, "✓ nothing to check: tie.json has no versions, strings or icons yet")
		default:
			fmt.Fprintf(stdout, "✓ %d generated files up to date\n", len(changes))
		}
	}
	if len(failed) > 0 {
		return errSilent
	}
	return nil
}

func nonNilChanges(c []gen.Change) []gen.Change {
	if c == nil {
		return []gen.Change{}
	}
	return c
}

// removeOld deletes the files owner wrote, now that tie.json has no block for it, and says
// whether there were any: a command whose block is gone cleans up after itself once.
func removeOld(c common, cfg *config.Config, owner string) (bool, error) {
	m, err := manifest.Load(cfg.Root)
	if err != nil {
		return false, err
	}
	if len(m.Owned(owner)) == 0 {
		return false, nil
	}
	changes, err := gen.Run(cfg.Root, m, owner, nil, gen.Options{})
	if err != nil {
		return true, err
	}
	if err := m.Save(cfg.Root, versionString()); err != nil {
		return true, err
	}
	if c.json {
		return true, printJSON(struct {
			Files []gen.Change `json:"files"`
		}{nonNilChanges(changes)})
	}
	fmt.Fprintf(stdout, "tie.json has no %s block, so tie removed the files it wrote for it:\n", owner)
	printChanges(changes)
	return true, nil
}

// ownsFiles says whether the manifest lists files the area wrote.
func ownsFiles(cfg *config.Config, area string) bool {
	m, err := manifest.Load(cfg.Root)
	return err == nil && len(m.Owned(area)) > 0
}
