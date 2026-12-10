package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/versions"
)

// areas are what tie sync writes, in the order it writes them.
var areas = []string{"versions", "strings", "icons"}

func hasBlock(cfg *config.Config, area string) bool {
	switch area {
	case "versions":
		return cfg.Versions != nil
	case "strings":
		return cfg.Strings != nil
	}
	return cfg.Icons != nil
}

// syncCmd writes each area's files from its source: every area tie.json has a block for, or the
// ones named.
func syncCmd(args []string) error {
	var c common
	var force bool
	fs := newFlags("sync", &c)
	fs.BoolVar(&force, "force", false, "replace files tie didn't write")
	named, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	for _, a := range named {
		if !slices.Contains(areas, a) {
			return usageError{fmt.Errorf("sync: %q isn't an area: versions, strings or icons", a)}
		}
	}
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}

	// The areas to run: the named ones, or those with a block, and any whose block left tie.json
	// but whose files are still there, to remove them.
	todo := named
	if len(todo) == 0 {
		for _, a := range areas {
			if hasBlock(cfg, a) || ownsFiles(cfg, a) {
				todo = append(todo, a)
			}
		}
		if len(todo) == 0 {
			return errors.New("tie.json has no versions, strings or icons block: tie import versions, strings or icons adds one")
		}
	}

	results := map[string]json.RawMessage{}
	var errs []error
	for i, area := range todo {
		run := func() error { return syncArea(c, cfg, area, force) }
		if c.json {
			out, err := capture(run)
			if len(bytes.TrimSpace(out)) > 0 {
				results[area] = json.RawMessage(out)
			}
			if err != nil && !errors.Is(err, errSilent) {
				errs = append(errs, err)
			} else if err != nil {
				errs = append(errs, errSilent)
			}
			continue
		}
		if len(todo) > 1 {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintln(stdout, strings.ToUpper(area[:1])+area[1:])
		}
		if err := run(); err != nil {
			errs = append(errs, err)
		}
	}
	if c.json {
		if err := printJSON(results); err != nil {
			return err
		}
		for _, err := range errs {
			if !errors.Is(err, errSilent) {
				// A failure that printed no JSON of its own: say it on stderr.
				fmt.Fprintln(stderr, "tie:", err)
			}
		}
		if len(errs) > 0 {
			return errSilent
		}
		return nil
	}
	return errors.Join(errs...)
}

// syncArea writes one area's files, or removes them when its block left tie.json.
func syncArea(c common, cfg *config.Config, area string, force bool) error {
	if !hasBlock(cfg, area) {
		if done, err := removeOld(c, cfg, area); done {
			return err
		}
		return fmt.Errorf("tie.json has no %s block: tie import %s adds one", area, area)
	}
	switch area {
	case "versions":
		set, err := versions.Load(cfg)
		if err != nil {
			return err
		}
		return writeVersions(c, cfg, set, force, "")
	case "strings":
		return writeStrings(c, cfg, force)
	}
	return writeIcons(c, cfg, force, nil)
}

// capture runs fn with stdout going to a buffer, and returns what it printed.
func capture(fn func() error) ([]byte, error) {
	var buf bytes.Buffer
	old := stdout
	stdout = io.Writer(&buf)
	defer func() { stdout = old }()
	err := fn()
	return buf.Bytes(), err
}
