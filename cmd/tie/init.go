package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/detect"
	"github.com/davidamunga/tie/internal/versions"
)

func initCmd(args []string) error {
	var c common
	var iosPath, androidPath, add string
	var dryRun bool
	fs := newFlags("init", &c)
	fs.StringVar(&iosPath, "ios", "", "the iOS project to use")
	fs.StringVar(&androidPath, "android", "", "the Android project to use")
	fs.StringVar(&add, "add", "", "add a platform to an existing tie.json: ios or android")
	fs.BoolVar(&dryRun, "dry-run", false, "print tie.json instead of writing it")
	if err := parse(fs, args); err != nil {
		return err
	}
	if add != "" {
		return initAdd(c, add, iosPath, androidPath, dryRun)
	}

	path := c.config
	if path == "" {
		wd, err := getwd()
		if err != nil {
			return err
		}
		path = filepath.Join(wd, config.FileName)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists. To add a platform: tie init --add ios|android. To start again, delete it first", path)
	}
	root := filepath.Dir(path)

	res, err := detect.Find(root, detect.Options{IOS: iosPath, Android: androidPath})
	if err != nil {
		return err
	}
	if len(res.IOS) == 0 && len(res.Android) == 0 {
		return errors.New("found no iOS or Android app under " + root + ": run tie init at the repo root, or pass --ios <path> or --android <path>")
	}
	cfg := &config.Config{Schema: config.SchemaURL, Version: config.Version, Apps: res.Apps()}
	cfg.Path, cfg.Root = path, root

	// Start the versions from what the projects have today.
	var imp *importResult
	notes := res.Notes
	if dryRun {
		set, vnotes := versions.Current(cfg)
		imp = &importResult{Source: "versions.json", Versions: map[string]string{}, Notes: vnotes}
		fillVersions(imp, set)
	} else if imp, err = importVersions(cfg, false); err != nil {
		notes = append(notes, "versions not imported: "+err.Error())
	}
	return finishInit(c, cfg, path, notes, dryRun, cfg.AppNames(), imp, "tie versions, then tie doctor")
}

// initAdd adds a platform's apps to an existing tie.json.
func initAdd(c common, platform, iosPath, androidPath string, dryRun bool) error {
	if platform != "ios" && platform != "android" {
		return usageError{fmt.Errorf("init: --add is ios or android, not %q", platform)}
	}
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	for _, name := range cfg.AppNames() {
		a := cfg.Apps[name]
		if platform == "ios" && a.IOS != nil || platform == "android" && a.Android != nil {
			return fmt.Errorf("%s already has %s apps (%s): edit it to add more", cfg.Path, platformName(platform), name)
		}
	}
	res, err := detect.Find(cfg.Root, detect.Options{IOS: iosPath, Android: androidPath, Platforms: []string{platform}})
	if err != nil {
		return err
	}

	type found struct {
		id      string
		ios     *config.IOSApp
		android *config.AndroidApp
	}
	var news []found
	for _, a := range res.IOS {
		news = append(news, found{id: a.App.ID, ios: &a.App})
	}
	for _, a := range res.Android {
		news = append(news, found{id: a.App.ID, android: &a.App})
	}
	if len(news) == 0 {
		flag := "--" + platform
		return fmt.Errorf("found no %s app under %s: pass %s <path>", platformName(platform), cfg.Root, flag)
	}

	var changed []string
	attach := func(name string, f found) {
		app := cfg.Apps[name]
		if f.ios != nil {
			app.IOS = f.ios
		} else {
			app.Android = f.android
		}
		cfg.Apps[name] = app
		changed = append(changed, name)
	}
	if len(cfg.Apps) == 1 && len(news) == 1 {
		attach(cfg.AppNames()[0], news[0])
	} else {
	next:
		for _, f := range news {
			for _, name := range cfg.AppNames() {
				a := cfg.Apps[name]
				if a.IOS != nil && a.IOS.ID == f.id && f.android != nil || a.Android != nil && a.Android.ID == f.id && f.ios != nil {
					attach(name, f)
					continue next
				}
			}
			name := detect.AppName(f.id)
			for i, base := 2, name; ; i++ {
				if _, taken := cfg.Apps[name]; !taken {
					break
				}
				name = fmt.Sprintf("%s-%d", base, i)
			}
			cfg.Apps[name] = config.App{}
			attach(name, f)
		}
	}
	sort.Strings(changed)
	next := "tie doctor"
	if cfg.Versions != nil {
		next = "add the new platform's version to " + cfg.Versions.Source + ", then tie versions and tie doctor"
		if cfg.Versions.Source == versions.Changesets {
			next = "add versions/<app>-" + platform + "/package.json, then tie versions and tie doctor"
		}
	}
	return finishInit(c, cfg, cfg.Path, res.Notes, dryRun, changed, nil, next)
}

func finishInit(c common, cfg *config.Config, path string, notes []string, dryRun bool, changed []string, imp *importResult, next string) error {
	data, err := cfg.Marshal()
	if err != nil {
		return err
	}
	// Check what we write reads back: detection must never produce a tie.json tie rejects.
	if _, err := config.Parse(data); err != nil {
		return fmt.Errorf("tie made a tie.json it can't read (please report this): %w", err)
	}
	if !dryRun {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}

	if c.json {
		return printJSON(struct {
			Path     string         `json:"path"`
			Written  bool           `json:"written"`
			Apps     []string       `json:"apps"`
			Notes    []string       `json:"notes"`
			Config   *config.Config `json:"config"`
			Versions *importResult  `json:"versions,omitempty"`
		}{path, !dryRun, changed, nonNil(notes), cfg, imp})
	}

	if dryRun {
		fmt.Fprintf(stdout, "Would write %s:\n\n%s\n", path, data)
	} else {
		fmt.Fprintf(stdout, "Wrote %s\n\n", path)
	}
	for _, name := range changed {
		app := cfg.Apps[name]
		fmt.Fprintf(stdout, "  %s\n", name)
		if a := app.IOS; a != nil {
			fmt.Fprintf(stdout, "    ios      %-28s %s  %s\n", a.ID, a.Path, builds(a.Configurations))
		}
		if a := app.Android; a != nil {
			fmt.Fprintf(stdout, "    android  %-28s %s  %s\n", a.ID, a.Path, builds(a.BuildTypes))
		}
	}
	if len(notes) > 0 {
		fmt.Fprintln(stdout, "\nCheck these in tie.json:")
		for _, n := range notes {
			fmt.Fprintf(stdout, "  ! %s\n", n)
		}
	}
	if imp != nil {
		fmt.Fprintln(stdout)
		if dryRun {
			fmt.Fprintln(stdout, "Would write versions.json:")
			for _, name := range config.SortedKeys(imp.Versions) {
				fmt.Fprintf(stdout, "  %s: %s\n", name, imp.Versions[name])
			}
			for _, n := range imp.Notes {
				fmt.Fprintf(stdout, "  ! %s\n", n)
			}
		} else {
			printImport(imp)
		}
	}
	if !dryRun {
		fmt.Fprintf(stdout, "\nNext: %s\n", next)
	}
	return nil
}

// builds lists configurations or build types with their id suffixes: (Debug .debug, Release).
func builds(m map[string]config.Build) string {
	var parts []string
	for _, name := range config.SortedKeys(m) {
		if s := m[name].IDSuffix; s != "" {
			parts = append(parts, name+" "+s)
		} else {
			parts = append(parts, name)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func platformName(p string) string {
	if p == "ios" {
		return "iOS"
	}
	return "Android"
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
