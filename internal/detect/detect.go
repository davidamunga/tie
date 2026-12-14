// Package detect finds the iOS and Android apps in a repo by their project files, not by folder
// names: an .xcodeproj, XcodeGen's project.yml or Tuist's Project.swift for iOS, and Gradle
// modules that apply the Android application plugin for Android.
package detect

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gradle"
	"github.com/davidamunga/tie/internal/iosproj"
)

// maxDepth is how many folders below the root detection looks for project files.
const maxDepth = 5

// skipDirs are never searched: dependencies, build output and tool caches. Hidden folders
// (.git, .gradle, .claude/worktrees, …) are skipped too: they hold caches and copies of the repo.
var skipDirs = map[string]bool{
	"node_modules": true, "Pods": true, "Carthage": true, "DerivedData": true, "build": true,
	"Build": true, "vendor": true, "Tuist": true,
}

// lookInside are the skipped folders that can hold a project of the repo's own. When a platform
// has no app, detection looks in them, and in folders below maxDepth, to say what it skipped.
var lookInside = map[string]bool{"build": true, "Build": true, "vendor": true}

type Options struct {
	// IOS and Android, when set, are the projects to use for that platform (a folder, an
	// .xcodeproj, project.yml, Project.swift or settings.gradle(.kts)), instead of searching.
	IOS, Android []string
	// Platforms limits detection to "ios" or "android"; empty means both.
	Platforms []string
}

type IOSApp struct {
	Target  string
	Project string // the project file, relative to the root
	App     config.IOSApp
}

type AndroidApp struct {
	Module  string // the module's Gradle path, e.g. :app
	Project string // settings.gradle(.kts), relative to the root
	App     config.AndroidApp
}

type Result struct {
	IOS     []IOSApp
	Android []AndroidApp
	// Notes are things detection guessed or couldn't read, to check in tie.json.
	Notes []string
}

// AmbiguousError is returned when a platform has more than one project with apps in it.
type AmbiguousError struct {
	Platform   string
	Candidates []string
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("found %d %s projects with apps: %s. Pass --%s <path> to choose one, or pass it once for each project to use",
		len(e.Candidates), e.Platform, strings.Join(e.Candidates, ", "), e.Platform)
}

// Find looks for apps under root.
func Find(root string, opt Options) (*Result, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	want := func(p string) bool { return len(opt.Platforms) == 0 || slices.Contains(opt.Platforms, p) }
	res := &Result{}
	if want("ios") {
		if err := findIOS(root, opt.IOS, res); err != nil {
			return nil, err
		}
	}
	if want("android") {
		if err := findAndroid(root, opt.Android, res); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// walk calls fn for every file and folder under root, to maxDepth, skipping skipDirs and the
// insides of Xcode bundles.
func walk(root string, fn func(path string, d fs.DirEntry)) { walkSkipping(root, fn, nil) }

// walkSkipping is walk, and calls skipped for each folder in lookInside, and each folder at
// maxDepth, that it doesn't search.
func walkSkipping(root string, fn func(path string, d fs.DirEntry), skipped func(path, why string)) {
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		depth := strings.Count(rel, string(filepath.Separator))
		if d.IsDir() && p != root {
			if skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") || depth >= maxDepth {
				if skipped != nil && !strings.HasPrefix(d.Name(), ".") {
					if lookInside[d.Name()] {
						skipped(p, "tie doesn't search "+d.Name()+" folders")
					} else if depth >= maxDepth && !skipDirs[d.Name()] {
						skipped(p, fmt.Sprintf("it's more than %d folders down", maxDepth))
					}
				}
				return fs.SkipDir
			}
			fn(p, d)
			switch filepath.Ext(d.Name()) {
			case ".xcodeproj", ".xcworkspace", ".xcassets", ".app", ".framework", ".bundle":
				return fs.SkipDir
			}
			return nil
		}
		fn(p, d)
		return nil
	})
}

func rel(root, p string) string {
	r, err := filepath.Rel(root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

// --- iOS ---

type iosProject struct {
	file string // .xcodeproj, project.yml or Project.swift
	kind iosproj.Kind
}

func findIOS(root string, overrides []string, res *Result) error {
	var projects []iosProject
	var skipped []skippedDir
	if len(overrides) > 0 {
		for _, o := range overrides {
			p, err := iosOverride(root, o)
			if err != nil {
				return err
			}
			if !slices.Contains(projects, p) {
				projects = append(projects, p)
			}
		}
	} else {
		projects = iosProjects(root, func(p, why string) { skipped = append(skipped, skippedDir{p, why}) }, true)
	}

	var withApps []string
	var found []IOSApp
	for _, p := range projects {
		apps, notes, err := readIOS(root, p)
		if err != nil {
			if len(overrides) > 0 {
				return err
			}
			logger().Debug("skipped", "path", rel(root, p.file), "reason", "tie couldn't read it", "error", err)
			res.Notes = append(res.Notes, fmt.Sprintf("skipped %s: %v", rel(root, p.file), err))
			continue
		}
		if len(apps) == 0 {
			logger().Debug("skipped", "path", rel(root, p.file), "reason", "no application target")
			continue
		}
		for _, a := range apps {
			logger().Info("found an iOS app", "project", rel(root, p.file), "target", a.Target, "id", a.App.ID, "path", a.App.Path)
		}
		withApps = append(withApps, rel(root, p.file))
		found = append(found, apps...)
		res.Notes = append(res.Notes, notes...)
	}
	if len(withApps) > 1 && len(overrides) == 0 {
		return &AmbiguousError{"ios", withApps}
	}
	res.IOS = found
	if len(found) == 0 {
		for _, s := range skipped {
			for _, p := range iosProjects(s.path, nil, false) {
				res.Notes = append(res.Notes, skippedNote(root, p.file, s.why, "ios"))
			}
		}
	}
	return nil
}

// iosProjects finds the iOS projects under dir. Without logSkips it logs nothing: it is looking
// in a folder that detection skipped.
func iosProjects(dir string, skipped func(path, why string), logSkips bool) []iosProject {
	// A folder with project.yml or Project.swift is that generator's project; an .xcodeproj
	// next to it is its output, so it isn't a project of its own.
	var projects, xcodeprojs []iosProject
	generated := map[string]bool{}
	walkSkipping(dir, func(p string, d fs.DirEntry) {
		parent := filepath.Dir(p)
		switch {
		case d.Name() == "project.yml" && !d.IsDir() && contains(p, "targets:"):
			projects = append(projects, iosProject{p, iosproj.XcodeGen})
			generated[parent] = true
		case d.Name() == "Project.swift" && !d.IsDir():
			projects = append(projects, iosProject{p, iosproj.Tuist})
			generated[parent] = true
		case d.IsDir() && filepath.Ext(d.Name()) == ".xcodeproj":
			xcodeprojs = append(xcodeprojs, iosProject{p, iosproj.XcodeProj})
		}
	}, skipped)
	for _, x := range xcodeprojs {
		if generated[filepath.Dir(x.file)] {
			if logSkips {
				logger().Debug("skipped", "path", rel(dir, x.file), "reason", "XcodeGen or Tuist generates it from the project file beside it")
			}
			continue
		}
		projects = append(projects, x)
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].file < projects[j].file })
	return projects
}

// skippedDir is a folder detection didn't search, and why.
type skippedDir struct{ path, why string }

// skippedNote tells the user about a project in a folder detection didn't search.
func skippedNote(root, file, why, platform string) string {
	r := rel(root, file)
	logger().Info("skipped", "path", r, "reason", why)
	return fmt.Sprintf("%s: not searched, because %s. If it's your app, run tie init --%s %s", r, why, platform, r)
}

func iosOverride(root, path string) (iosProject, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return iosProject{}, fmt.Errorf("--ios %s: %w", path, err)
	}
	if kind, ok := iosproj.KindOf(path); ok {
		return iosProject{path, kind}, nil
	}
	if info.IsDir() {
		for _, name := range []string{"project.yml", "Project.swift"} {
			if _, err := os.Stat(filepath.Join(path, name)); err == nil {
				kind, _ := iosproj.KindOf(name)
				return iosProject{filepath.Join(path, name), kind}, nil
			}
		}
		matches, _ := filepath.Glob(filepath.Join(path, "*.xcodeproj"))
		if len(matches) == 1 {
			return iosProject{matches[0], iosproj.XcodeProj}, nil
		}
		return iosProject{}, fmt.Errorf("--ios %s: expected one .xcodeproj, project.yml or Project.swift in it, found %d .xcodeproj", path, len(matches))
	}
	return iosProject{}, fmt.Errorf("--ios %s: not an .xcodeproj, project.yml, Project.swift or a folder with one", path)
}

func readIOS(root string, p iosProject) ([]IOSApp, []string, error) {
	proj, err := iosproj.Open(p.file, p.kind)
	if err != nil {
		return nil, nil, err
	}
	var apps []iosproj.Target
	for _, t := range proj.Targets {
		if t.Type == iosproj.App {
			apps = append(apps, t)
		}
	}
	// XcodeGen projects that keep their targets in included files: read the generated project.
	if len(apps) == 0 && p.kind == iosproj.XcodeGen {
		if gen, _ := filepath.Glob(filepath.Join(proj.Dir, "*.xcodeproj")); len(gen) == 1 {
			if g, err := iosproj.Open(gen[0], iosproj.XcodeProj); err == nil {
				proj = g
				for _, t := range g.Targets {
					if t.Type == iosproj.App {
						apps = append(apps, t)
					}
				}
			}
		}
	}
	var notes []string
	where := rel(root, p.file)
	if proj.Scanned && len(apps) > 0 {
		notes = append(notes, fmt.Sprintf("%s: read with a simple scan of Project.swift; check the ids and configurations in tie.json", where))
	}

	var out []IOSApp
	for _, t := range apps {
		app := config.IOSApp{Configurations: map[string]config.Build{}}
		ids := t.IDs()
		app.ID = baseID(ids)
		if app.ID == "" {
			app.ID = "com.example." + strings.ToLower(t.Name)
			logger().Debug("couldn't read the bundle id", "path", where, "target", t.Name,
				"reason", "no PRODUCT_BUNDLE_IDENTIFIER in the target's configurations", "configurations", len(t.Configs))
			notes = append(notes, fmt.Sprintf("%s: couldn't read the bundle id of target %s; set apps.*.ios.id in tie.json", where, t.Name))
		} else if strings.Contains(app.ID, "$") {
			notes = append(notes, fmt.Sprintf("%s: target %s's bundle id %q uses a build setting; replace it with the literal id in tie.json", where, t.Name, app.ID))
		}
		for _, c := range t.Configs {
			b := config.Build{}
			if id := ids[c.Name]; id != "" && id != app.ID {
				if suffix, ok := strings.CutPrefix(id, app.ID); ok && strings.HasPrefix(suffix, ".") {
					b.IDSuffix = suffix
				} else {
					notes = append(notes, fmt.Sprintf("%s: target %s's %s configuration has id %s, which isn't %s plus a suffix; tie.json can only give a suffix", where, t.Name, c.Name, id, app.ID))
				}
			}
			app.Configurations[c.Name] = b
		}

		appDir := proj.Dir
		infoDir := ""
		if t.InfoPlist != "" {
			infoDir = filepath.Dir(t.InfoPlist)
		}
		switch {
		case infoDir != "" && infoDir != "." && isDir(filepath.Join(proj.Dir, infoDir)):
			appDir = filepath.Join(proj.Dir, infoDir)
		case isDir(filepath.Join(proj.Dir, t.Name)):
			appDir = filepath.Join(proj.Dir, t.Name)
		}
		app.Path = rel(root, appDir)
		if assets := findAssets(appDir, t.Setting("ASSETCATALOG_COMPILER_APPICON_NAME")); assets != "" {
			app.Assets = rel(root, assets)
		}
		out = append(out, IOSApp{Target: t.Name, Project: where, App: app})
	}
	return out, notes, nil
}

// baseID picks the app's id: the Release configuration's, else the shortest, so that the
// other configurations' ids are it plus a suffix.
func baseID(ids map[string]string) string {
	if id, ok := ids["Release"]; ok {
		return id
	}
	var all []string
	for _, id := range ids {
		all = append(all, id)
	}
	if len(all) == 0 {
		return ""
	}
	sort.Slice(all, func(i, j int) bool { return len(all[i]) < len(all[j]) || len(all[i]) == len(all[j]) && all[i] < all[j] })
	return all[0]
}

// findAssets finds the asset catalog that holds the app icon, under dir.
func findAssets(dir, icon string) string {
	if icon == "" {
		icon = "AppIcon"
	}
	var first, withIcon string
	walk(dir, func(p string, d fs.DirEntry) {
		if !d.IsDir() || filepath.Ext(d.Name()) != ".xcassets" {
			return
		}
		if first == "" {
			first = p
		}
		if withIcon == "" && isDir(filepath.Join(p, icon+".appiconset")) {
			withIcon = p
		}
	})
	if withIcon != "" {
		return withIcon
	}
	return first
}

// --- Android ---

var (
	appPlugin   = regexp.MustCompile(`android[.-]application\b`)
	appID       = regexp.MustCompile(`\bapplicationId\s*(?:=\s*)?["']([^"']+)["']`)
	namespaceRe = regexp.MustCompile(`\bnamespace\s*(?:=\s*)?["']([^"']+)["']`)
)

func findAndroid(root string, overrides []string, res *Result) error {
	var settings []string
	var skipped []skippedDir
	if len(overrides) > 0 {
		for _, o := range overrides {
			s, err := androidOverride(root, o)
			if err != nil {
				return err
			}
			if !slices.Contains(settings, s) {
				settings = append(settings, s)
			}
		}
	} else {
		settings = gradleProjects(root, func(p, why string) { skipped = append(skipped, skippedDir{p, why}) }, true)
	}

	var withApps []string
	var found []AndroidApp
	for _, s := range settings {
		apps, notes := readAndroid(root, s)
		if len(apps) == 0 {
			logger().Debug("skipped", "path", rel(root, s), "reason", "no module applies the Android application plugin")
			continue
		}
		for _, a := range apps {
			logger().Info("found an Android app", "path", a.App.Path, "project", rel(root, s), "module", a.Module, "id", a.App.ID)
		}
		withApps = append(withApps, rel(root, s))
		found = append(found, apps...)
		res.Notes = append(res.Notes, notes...)
	}
	if len(withApps) > 1 && len(overrides) == 0 {
		return &AmbiguousError{"android", withApps}
	}
	res.Android = found
	if len(found) == 0 {
		for _, s := range skipped {
			for _, p := range gradleProjects(s.path, nil, false) {
				if apps, _ := readAndroid(root, p); len(apps) > 0 {
					res.Notes = append(res.Notes, skippedNote(root, filepath.Dir(p), s.why, "android"))
				}
			}
		}
	}
	return nil
}

// gradleProjects finds the settings files of the Gradle projects under dir, leaving out
// included builds. Without logSkips it logs nothing: it is looking in a folder detection skipped.
func gradleProjects(dir string, skipped func(path, why string), logSkips bool) []string {
	var settings []string
	walkSkipping(dir, func(p string, d fs.DirEntry) {
		if !d.IsDir() && (d.Name() == "settings.gradle" || d.Name() == "settings.gradle.kts") {
			settings = append(settings, p)
		}
	}, skipped)
	sort.Strings(settings)
	// A settings file inside another project's folder is an included build (build-logic).
	var top []string
	for _, s := range settings {
		nested := false
		for _, t := range top {
			if strings.HasPrefix(s, filepath.Dir(t)+string(filepath.Separator)) {
				nested = true
			}
		}
		if nested {
			if logSkips {
				logger().Debug("skipped", "path", rel(dir, s), "reason", "an included build of the Gradle project above it")
			}
			continue
		}
		top = append(top, s)
	}
	return top
}

func androidOverride(root, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("--android %s: %w", path, err)
	}
	if !info.IsDir() {
		if b := filepath.Base(path); b == "settings.gradle" || b == "settings.gradle.kts" {
			return path, nil
		}
		return "", fmt.Errorf("--android %s: not a settings.gradle(.kts) or a folder with one", path)
	}
	for _, name := range []string{"settings.gradle.kts", "settings.gradle"} {
		if _, err := os.Stat(filepath.Join(path, name)); err == nil {
			return filepath.Join(path, name), nil
		}
	}
	return "", fmt.Errorf("--android %s: no settings.gradle(.kts) in it", path)
}

func readAndroid(root, settings string) ([]AndroidApp, []string) {
	dir := filepath.Dir(settings)
	var apps []AndroidApp
	var notes []string
	shared, sharedFrom := conventionBuildTypes(dir)
	walk(dir, func(p string, d fs.DirEntry) {
		if d.IsDir() || (d.Name() != "build.gradle" && d.Name() != "build.gradle.kts") {
			return
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return
		}
		src := gradle.StripComments(string(data))
		if !appPlugin.MatchString(src) {
			return
		}
		moduleDir := filepath.Dir(p)
		if moduleDir == dir {
			return // the root build file declares plugins for the modules
		}
		module := ":" + strings.ReplaceAll(rel(dir, moduleDir), "/", ":")
		app := config.AndroidApp{Path: rel(root, moduleDir), BuildTypes: map[string]config.Build{
			"debug": {}, "release": {},
		}}
		where := rel(root, p)
		if m := appID.FindStringSubmatch(src); m != nil {
			app.ID = m[1]
			logger().Debug("read the applicationId", "path", where, "id", app.ID)
		} else if m := namespaceRe.FindStringSubmatch(src); m != nil {
			app.ID = m[1]
			logger().Debug("no applicationId, used the namespace", "path", where, "id", app.ID)
			notes = append(notes, fmt.Sprintf("%s: no applicationId, so used the namespace %s; check apps.*.android.id in tie.json", where, m[1]))
		} else {
			app.ID = "com.example." + strings.ToLower(filepath.Base(moduleDir))
			logger().Debug("couldn't read the applicationId", "path", where,
				"reason", "no literal applicationId or namespace in the module's build file")
			notes = append(notes, fmt.Sprintf("%s: couldn't read the applicationId (set in a convention plugin?); set apps.*.android.id in tie.json", where))
		}
		if strings.Contains(app.ID, "$") {
			notes = append(notes, fmt.Sprintf("%s: the applicationId %q is computed; replace it with the literal id in tie.json", where, app.ID))
		}
		for name, b := range shared {
			app.BuildTypes[name] = b
		}
		if body, ok := gradle.Block(src, "buildTypes"); ok {
			for name, b := range gradle.BuildTypes(body) {
				app.BuildTypes[name] = b
			}
		}
		apps = append(apps, AndroidApp{Module: module, Project: rel(root, settings), App: app})
	})
	if len(apps) > 0 && sharedFrom != "" {
		notes = append(notes, fmt.Sprintf("%s: read the apps' build types from this convention plugin; check them in tie.json", rel(root, sharedFrom)))
	}
	return apps, notes
}

// conventionBuildTypes reads the build types a convention plugin in build-logic/ or buildSrc/
// declares for application modules, which their own build files then don't. It returns them and
// the script they're in, or nothing when no script or more than one declares them.
func conventionBuildTypes(gradleRoot string) (map[string]config.Build, string) {
	var found []string
	var types map[string]config.Build
	for _, sub := range []string{"build-logic", "buildSrc"} {
		filepath.WalkDir(filepath.Join(gradleRoot, sub), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && (d.Name() == "build" || d.Name() == ".gradle") {
				return filepath.SkipDir
			}
			if d.IsDir() || !(strings.HasSuffix(p, ".kts") || strings.HasSuffix(p, ".gradle") || strings.HasSuffix(p, ".kt")) {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			src := gradle.StripComments(string(data))
			if !strings.Contains(src, "ApplicationExtension") && !appPlugin.MatchString(src) {
				return nil
			}
			if body, ok := gradle.Block(src, "buildTypes"); ok {
				found = append(found, p)
				types = gradle.BuildTypes(body)
			}
			return nil
		})
	}
	if len(found) != 1 {
		return nil, ""
	}
	return types, found[0]
}

// --- shared ---

func contains(path, s string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), s)
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// ErrNothingFound is returned by Apps when there are no apps.
var ErrNothingFound = errors.New("found no iOS or Android app: pass --ios <path> or --android <path>")

// logger labels detection's --verbose lines.
func logger() *slog.Logger { return slog.Default().With("scope", "detect") }
