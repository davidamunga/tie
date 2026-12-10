package main

import (
	"fmt"

	"github.com/davidamunga/tie/internal/config"
)

// importCmd takes over what a project already has: its versions, strings or icons.
func importCmd(args []string) error {
	var c common
	var accept bool
	var iosFile, androidFile, area string
	fs := newFlags("import", &c)
	fs.StringVar(&iosFile, "ios", "", "strings: the .xcstrings or .strings file to read")
	fs.StringVar(&androidFile, "android", "", "strings: the strings.xml to read")
	fs.StringVar(&area, "area", "app", "strings: the area the strings go under (strings/<locale>/<area>.json)")
	fs.BoolVar(&accept, "accept", false, "strings: merge the matches the report proposes")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageError{fmt.Errorf("import: usage: tie import versions|strings|icons")}
	}
	what := pos[0]
	if what != "strings" && (iosFile != "" || androidFile != "" || accept || area != "app") {
		return usageError{fmt.Errorf("import %s: --ios, --android, --area and --accept are for tie import strings", what)}
	}
	switch what {
	case "versions":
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
		fmt.Fprintln(stdout, "\nNext: tie sync versions, then tie doctor")
		return nil
	case "strings":
		return stringsImport(c, iosFile, androidFile, area, accept)
	case "icons":
		cfg, err := config.Load(c.config)
		if err != nil {
			return err
		}
		return iconsImport(c, cfg)
	}
	return usageError{fmt.Errorf("import: %q isn't an area: versions, strings or icons", what)}
}
