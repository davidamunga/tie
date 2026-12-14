package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/detect"
	"github.com/davidamunga/tie/internal/icons"
	"github.com/davidamunga/tie/internal/versions"
)

func initCmd(args []string) error {
	var c common
	var iosPaths, androidPaths listFlag
	var dryRun bool
	fs := newFlags("init", &c)
	fs.Var(&iosPaths, "ios", "an iOS project to use; pass it once for each project")
	fs.Var(&androidPaths, "android", "an Android project to use; pass it once for each project")
	fs.BoolVar(&dryRun, "dry-run", false, "print tie.json instead of writing it")
	if err := parse(fs, args); err != nil {
		return err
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
		return initAgain(c, path, iosPaths, androidPaths, dryRun)
	}
	root := filepath.Dir(path)

	res, err := detect.Find(root, detect.Options{IOS: iosPaths, Android: androidPaths})
	if err != nil {
		return err
	}
	if len(res.IOS) == 0 && len(res.Android) == 0 {
		msg := "found no iOS or Android app under " + root + ": run tie init at the repo root, or pass --ios <path> or --android <path>"
		for _, n := range res.Notes {
			msg += "\n  ! " + n
		}
		return errors.New(msg)
	}
	cfg := &config.Config{Schema: config.SchemaURL, Version: config.Version, Apps: res.Apps()}
	cfg.Path, cfg.Root = path, root

	notes := res.Notes
	notes = append(notes, adoptSources(cfg)...)
	notes = append(notes, importable(cfg)...)

	// Start the versions from what the projects have today.
	var imp *importResult
	if dryRun {
		set, vnotes := versions.Current(cfg)
		imp = &importResult{Source: "versions.json", Versions: map[string]string{}, Notes: vnotes}
		fillVersions(imp, set)
	} else if imp, err = importVersions(cfg, false); err != nil {
		notes = append(notes, "versions not imported: "+err.Error())
	}
	return finishInit(c, cfg, path, notes, dryRun, cfg.AppNames(), imp, "tie sync, then tie doctor")
}

// importable names the strings and icons the projects already have, which tie import can take
// over, when tie.json has no block for them yet.
func importable(cfg *config.Config) []string {
	var notes []string
	if cfg.Strings == nil {
		ios, android := findNativeStrings(cfg)
		var files []string
		for _, f := range []string{ios, android} {
			if f != "" {
				files = append(files, f)
			}
		}
		if len(files) > 0 {
			notes = append(notes, strings.Join(files, " and ")+": tie import strings takes over these strings, keeping their names")
		}
	}
	if cfg.Icons == nil {
		for _, name := range cfg.AppNames() {
			if f := icons.FindExisting(cfg, name); f.Icon != nil {
				notes = append(notes, fmt.Sprintf("%s: tie import icons copies this icon to icons/ and writes every size from it", f.Icon.Path))
				break
			}
		}
	}
	return notes
}

// listFlag is a flag that can be passed more than once.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ", ") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// initAgain runs when tie.json exists. With --ios or --android it adds the apps of those
// projects; without, it adds the apps of the platform tie.json doesn't have yet.
func initAgain(c common, path string, iosPaths, androidPaths []string, dryRun bool) error {
	c.config = path
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	if len(iosPaths) > 0 || len(androidPaths) > 0 {
		var platforms []string
		if len(iosPaths) > 0 {
			platforms = append(platforms, "ios")
		}
		if len(androidPaths) > 0 {
			platforms = append(platforms, "android")
		}
		return initAdd(c, platforms, iosPaths, androidPaths, dryRun, true)
	}
	ios, android := cfg.Platforms()
	switch {
	case ios && android:
		return fmt.Errorf("%s already has iOS and Android apps: to add another project's apps, run tie init --ios <path> or tie init --android <path>", rel(cfg, path))
	case ios:
		return initAdd(c, []string{"android"}, nil, nil, dryRun, false)
	}
	return initAdd(c, []string{"ios"}, nil, nil, dryRun, false)
}

// stringsFolders are where repos keep i18next strings, in the order init looks.
var stringsFolders = []string{"strings", "i18n", "locales"}

// adoptSources adds the strings and icons blocks when the repo already has those folders: a
// repo set up for tie, or one sharing them with a web app or another repo.
func adoptSources(cfg *config.Config) []string {
	var notes []string
	folder, locales := "", []string(nil)
	for _, f := range stringsFolders {
		if locales = localeDirs(cfg.Abs(f)); len(locales) > 0 {
			folder = f
			break
		}
	}
	if folder != "" {
		s := defaultStrings(cfg)
		s.Source = folder
		if !contains(locales, s.Base) {
			// The project's language as a folder: en-US for en, or the only folder there is.
			for _, l := range locales {
				if strings.HasPrefix(l, s.Base+"-") {
					s.Base = l
					break
				}
			}
			if !contains(locales, s.Base) && len(locales) == 1 {
				s.Base = locales[0]
			}
		}
		if contains(locales, s.Base) {
			cfg.Strings = s
			stringsOuts(cfg)
			if n := countApps(cfg); n > 1 {
				notes = append(notes, fmt.Sprintf("strings go to the first app's folders; with %d apps, point strings.ios.out and strings.android.out at a module they share", n))
			}
			notes = append(notes, fmt.Sprintf("%s/ found: tie writes its %d %s, with %s as the base", folder, len(locales), pluralWord(len(locales), "locale"), s.Base))
		} else {
			notes = append(notes, fmt.Sprintf("%s/ found, but none of its locales (%s) is the project's language, %s: add a strings block with the base locale", folder, strings.Join(locales, ", "), s.Base))
		}
	}
	if entries, err := os.ReadDir(cfg.Abs("icons")); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".png") {
				cfg.Icons = &config.Icons{Source: "icons"}
				notes = append(notes, "icons/ found: tie writes the apps' icons from it (add badges to tie.json)")
				break
			}
		}
	}
	return notes
}

// stringsOuts gives the strings block an output for each platform it has none for, from the
// platform's first app: iOS beside its asset catalog (the app's resources), Android in its res/.
func stringsOuts(cfg *config.Config) (added []string) {
	s := cfg.Strings
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		if a := app.IOS; a != nil && s.IOS == nil {
			out := a.Path
			if a.Assets != "" {
				out = path.Dir(a.Assets)
			}
			s.IOS = &config.IOSStrings{Out: out}
			added = append(added, "iOS strings go to "+out)
		}
		if a := app.Android; a != nil && s.Android == nil {
			s.Android = &config.AndroidStrings{Out: path.Join(a.Path, "src/main/res")}
			added = append(added, "Android strings go to "+s.Android.Out)
		}
	}
	return added
}

// countApps is the most apps tie.json has on one platform.
func countApps(cfg *config.Config) int {
	ios, android := 0, 0
	for _, a := range cfg.Apps {
		if a.IOS != nil {
			ios++
		}
		if a.Android != nil {
			android++
		}
	}
	return max(ios, android)
}

// localeDirs lists a strings folder's locale folders.
func localeDirs(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "comments" && e.Name() != "keys" && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// initAdd adds apps to an existing tie.json. Without chosen, it adds the apps of a platform
// tie.json has none of. With chosen, it adds the apps of the projects passed with --ios and
// --android that tie.json doesn't have yet.
func initAdd(c common, platforms, iosPaths, androidPaths []string, dryRun, chosen bool) error {
	cfg, err := config.Load(c.config)
	if err != nil {
		return err
	}
	if !chosen {
		for _, name := range cfg.AppNames() {
			a := cfg.Apps[name]
			if hasPlatform(a, platforms[0]) {
				return fmt.Errorf("%s already has %s apps (%s): to add another project's apps, run tie init --%s <path>", cfg.Path, platformName(platforms[0]), name, platforms[0])
			}
		}
	}
	res, err := detect.Find(cfg.Root, detect.Options{IOS: iosPaths, Android: androidPaths, Platforms: platforms})
	if err != nil {
		return err
	}

	type found struct {
		id       string
		platform string
		path     string
		ios      *config.IOSApp
		android  *config.AndroidApp
	}
	var news []found
	var already []string
	for _, a := range res.IOS {
		news = append(news, found{id: a.App.ID, platform: "ios", path: a.App.Path, ios: &a.App})
	}
	for _, a := range res.Android {
		news = append(news, found{id: a.App.ID, platform: "android", path: a.App.Path, android: &a.App})
	}
	// Leave out the apps tie.json already has.
	kept := news[:0]
	for _, f := range news {
		name := ""
		for _, n := range cfg.AppNames() {
			a := cfg.Apps[n]
			if f.ios != nil && a.IOS != nil && a.IOS.Path == f.path || f.android != nil && a.Android != nil && a.Android.Path == f.path {
				name = n
			}
		}
		if name != "" {
			already = append(already, fmt.Sprintf("%s is already in %s, as app %s", f.path, rel(cfg, cfg.Path), name))
			continue
		}
		kept = append(kept, f)
	}
	news = kept
	if len(news) == 0 {
		if len(already) > 0 {
			return fmt.Errorf("nothing to add: %s", strings.Join(already, "; "))
		}
		if chosen {
			return fmt.Errorf("found no app in the projects you passed: pass the folder of an app's .xcodeproj, project.yml, Project.swift or settings.gradle(.kts)")
		}
		flag := "--" + platforms[0]
		msg := fmt.Sprintf("%s exists and has no %s app, and tie found none under %s: to add one, pass %s <path>", rel(cfg, cfg.Path), platformName(platforms[0]), cfg.Root, flag)
		for _, n := range res.Notes {
			msg += "\n  ! " + n
		}
		return errors.New(msg)
	}

	var changed []string
	newApps := false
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
	if len(cfg.Apps) == 1 && len(news) == 1 && !hasPlatform(cfg.Apps[cfg.AppNames()[0]], news[0].platform) {
		attach(cfg.AppNames()[0], news[0])
	} else {
	next:
		for _, f := range news {
			// The same id on the other platform is the same app.
			for _, name := range cfg.AppNames() {
				a := cfg.Apps[name]
				if hasPlatform(a, f.platform) {
					continue
				}
				if a.IOS != nil && a.IOS.ID == f.id || a.Android != nil && a.Android.ID == f.id {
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
			newApps = true
		}
	}
	sort.Strings(changed)
	notes := append(res.Notes, already...)
	if cfg.Strings != nil {
		for _, n := range stringsOuts(cfg) {
			notes = append(notes, n+": tie sync writes the shared strings there")
		}
	}
	next := "tie doctor"
	if cfg.Versions != nil {
		what := "the new platform's version"
		if newApps {
			what = "the new apps' versions"
		}
		next = "add " + what + " to " + cfg.Versions.Source + ", then tie sync and tie doctor"
		if cfg.Versions.Source == versions.Changesets {
			next = "add versions/<app>-<platform>/package.json for each new app or platform, then tie sync and tie doctor"
		}
	}
	return finishInit(c, cfg, cfg.Path, notes, dryRun, changed, nil, next)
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
		fmt.Fprintf(stdout, "Would write %s:\n\n%s\n", rel(cfg, path), data)
	} else {
		fmt.Fprintf(stdout, "Wrote %s\n\n", rel(cfg, path))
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

func hasPlatform(a config.App, platform string) bool {
	if platform == "ios" {
		return a.IOS != nil
	}
	return a.Android != nil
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
