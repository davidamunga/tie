package versions

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gradle"
	"github.com/davidamunga/tie/internal/iosproj"
)

type Severity int

const (
	Fail Severity = iota
	Warn
)

// Problem is something that stops an app from using tie's version.
type Problem struct {
	App      string   `json:"app"`
	Platform string   `json:"platform"` // ios or android
	Severity Severity `json:"severity"`
	// InCheck problems fail `tie check` too: a setting that silently overrides tie's version.
	// The rest (setup not finished, or only probably wrong) are for `tie doctor`.
	InCheck bool   `json:"inCheck"`
	File    string `json:"file,omitempty"` // relative to tie.json
	Line    int    `json:"line,omitempty"`
	Detail  string `json:"detail"`
	Fix     string `json:"fix"`
}

func (s Severity) MarshalText() ([]byte, error) {
	return []byte(map[Severity]string{Fail: "fail", Warn: "warn"}[s]), nil
}

// Lint finds settings that override tie's version, and projects that don't use tie's files.
func Lint(cfg *config.Config) []Problem {
	var out []Problem
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		if app.IOS != nil {
			out = append(out, lintIOS(cfg, name, app.IOS)...)
		}
		if app.Android != nil {
			out = append(out, lintAndroid(cfg, name, app.Android)...)
		}
	}
	return out
}

func rel(cfg *config.Config, p string) string {
	r, err := filepath.Rel(cfg.Root, p)
	if err != nil {
		return filepath.ToSlash(p)
	}
	return filepath.ToSlash(r)
}

// --- iOS ---

// iosApp is an app's project and the targets that must carry its version.
type iosApp struct {
	proj    *iosproj.Project
	targets []*iosproj.Target // the app first, then its extensions
}

func openIOS(cfg *config.Config, app *config.IOSApp) (*iosApp, string) {
	file, kind, ok := iosproj.Locate(cfg.Root, cfg.Abs(app.Path))
	if !ok {
		return nil, fmt.Sprintf("couldn't find the Xcode project for %s (looked for project.yml, Project.swift or an .xcodeproj in it and the folders above)", app.Path)
	}
	proj, err := iosproj.Open(file, kind)
	if err != nil {
		return nil, err.Error()
	}
	t, ok := proj.AppTarget(app.ID)
	if !ok {
		return nil, fmt.Sprintf("%s has no app target with bundle id %s", rel(cfg, file), app.ID)
	}
	targets := append([]*iosproj.Target{t}, proj.Extensions(app.ID)...)
	return &iosApp{proj, targets}, ""
}

var versionSettings = []string{"MARKETING_VERSION", "CURRENT_PROJECT_VERSION"}

func lintIOS(cfg *config.Config, name string, app *config.IOSApp) []Problem {
	ia, why := openIOS(cfg, app)
	if ia == nil {
		return []Problem{{App: name, Platform: "ios", Severity: Warn, Detail: why + "; tie can't check how the version is used",
			Fix: fmt.Sprintf("check apps.%s.ios.path and id in tie.json", name)}}
	}
	proj := ia.proj
	projRel := rel(cfg, proj.File)
	want := cfg.Abs(XCConfigPath(app))
	var out []Problem
	add := func(p Problem) { p.App, p.Platform = name, "ios"; out = append(out, p) }

	for _, t := range ia.targets {
		// Build settings the target sets itself override every .xcconfig file.
		for _, setting := range versionSettings {
			var configs []string
			value := ""
			for _, c := range t.Configs {
				if v, ok := c.Settings[setting]; ok && v != "$(inherited)" {
					configs = append(configs, c.Name)
					value = v
				}
			}
			if len(configs) == 0 {
				continue
			}
			add(Problem{Severity: Fail, InCheck: true, File: projRel,
				Detail: fmt.Sprintf("target %s sets %s = %s (%s), which overrides %s", t.Name, setting, value, strings.Join(configs, ", "), XCConfig),
				Fix:    removeSettingFix(proj, t, setting)})
		}

		// Info.plist keys with a literal version ignore the build settings altogether.
		for key, setting := range map[string]string{"CFBundleShortVersionString": "MARKETING_VERSION", "CFBundleVersion": "CURRENT_PROJECT_VERSION"} {
			if v, ok := t.InfoProperties[key]; ok && !strings.Contains(v, "$") {
				add(Problem{Severity: Fail, InCheck: true, File: projRel,
					Detail: fmt.Sprintf("target %s's Info.plist properties set %s = %s", t.Name, key, v),
					Fix:    fmt.Sprintf("set it to $(%s)", setting)})
			}
		}
		if t.InfoPlist != "" {
			out = append(out, lintPlist(cfg, name, filepath.Join(proj.Dir, t.InfoPlist))...)
		}

		// Is Version.xcconfig used? Through the target's .xcconfig, or the project's.
		var missing []string
		var holder string // an .xcconfig the target already uses, to #include Version.xcconfig from
		for _, c := range t.Configs {
			// The target's own .xcconfig comes first; the project's applies below it.
			used := false
			for i, f := range []string{c.ConfigFile, proj.ConfigFiles[c.Name]} {
				if f == "" || (i == 1 && used) {
					continue
				}
				abs := resolveConfigFile(proj, f)
				if abs == "" {
					continue
				}
				if holder == "" && i == 0 {
					holder = abs
				}
				chain := includeChain(abs, 0)
				if sameFile(abs, want) || chain[filepath.Clean(want)] {
					used = true
				}
				// Version settings in these files override Version.xcconfig, or stand in for it.
				for f2 := range chain {
					if sameFile(f2, want) {
						continue
					}
					for _, l := range versionLines(f2) {
						add(Problem{Severity: Fail, InCheck: true, File: rel(cfg, f2), Line: l.line,
							Detail: fmt.Sprintf("sets %s, which overrides %s", l.text, XCConfig),
							Fix:    "delete the line: tie's " + XCConfig + " sets it"})
					}
				}
			}
			if !used {
				missing = append(missing, c.Name)
			}
		}
		if len(missing) > 0 && !(proj.Kind == iosproj.Tuist && strings.Contains(proj.Source, XCConfig)) {
			add(Problem{Severity: Fail, File: projRel,
				Detail: fmt.Sprintf("target %s doesn't use %s (%s)", t.Name, XCConfigPath(app), strings.Join(missing, ", ")),
				Fix:    useXCConfigFix(cfg, proj, t, holder, want)})
		}
	}
	return dedupe(out)
}

func removeSettingFix(proj *iosproj.Project, t *iosproj.Target, setting string) string {
	target := t.Name
	switch proj.Kind {
	case iosproj.XcodeGen:
		if from := t.SettingFrom[setting]; from != "" {
			return fmt.Sprintf("delete %s from %s in %s (every target using it gets tie's version)", setting, from, filepath.Base(proj.File))
		}
		return fmt.Sprintf("delete %s from targets.%s.settings in %s", setting, target, filepath.Base(proj.File))
	case iosproj.Tuist:
		return fmt.Sprintf("delete %s from target %s's settings in Project.swift", setting, target)
	}
	label := map[string]string{"MARKETING_VERSION": "Marketing Version", "CURRENT_PROJECT_VERSION": "Current Project Version"}[setting]
	return fmt.Sprintf("in Xcode, select target %s → Build Settings, find %s (%s), select its bold value and press Delete", target, label, setting)
}

func useXCConfigFix(cfg *config.Config, proj *iosproj.Project, t *iosproj.Target, holder, want string) string {
	if holder != "" {
		inc, _ := filepath.Rel(filepath.Dir(holder), want)
		return fmt.Sprintf(`add #include "%s" to %s`, filepath.ToSlash(inc), rel(cfg, holder))
	}
	fromProj, _ := filepath.Rel(proj.Dir, want)
	fromProj = filepath.ToSlash(fromProj)
	var names []string
	for _, c := range t.Configs {
		names = append(names, c.Name)
	}
	switch proj.Kind {
	case iosproj.XcodeGen:
		var parts []string
		for _, n := range names {
			parts = append(parts, n+": "+fromProj)
		}
		return fmt.Sprintf("in %s, add to targets.%s: configFiles: {%s}", filepath.Base(proj.File), t.Name, strings.Join(parts, ", "))
	case iosproj.Tuist:
		return fmt.Sprintf(`in Project.swift, give target %s settings: .settings(configurations: [.debug(name: .debug, xcconfig: "%s"), .release(name: .release, xcconfig: "%s")])`, t.Name, fromProj, fromProj)
	}
	return fmt.Sprintf("in Xcode, add %s to the project (no target), then select the project → Info → Configurations and set it as target %s's file for %s", fromProj, t.Name, strings.Join(names, ", "))
}

var plistKey = regexp.MustCompile(`<key>(CFBundleShortVersionString|CFBundleVersion)</key>\s*<string>([^<]*)</string>`)

func lintPlist(cfg *config.Config, name, path string) []Problem {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []Problem
	for _, m := range plistKey.FindAllSubmatchIndex(data, -1) {
		key, value := string(data[m[2]:m[3]]), string(data[m[4]:m[5]])
		if strings.Contains(value, "$") {
			continue
		}
		setting := map[string]string{"CFBundleShortVersionString": "MARKETING_VERSION", "CFBundleVersion": "CURRENT_PROJECT_VERSION"}[key]
		out = append(out, Problem{App: name, Platform: "ios", Severity: Fail, InCheck: true,
			File: rel(cfg, path), Line: 1 + strings.Count(string(data[:m[0]]), "\n"),
			Detail: fmt.Sprintf("sets %s to %s", key, value),
			Fix:    fmt.Sprintf("set it to $(%s)", setting)})
	}
	return out
}

// resolveConfigFile finds an .xcconfig the project names. XcodeGen and Tuist paths are relative
// to the project (and may not exist yet, before tie versions writes them); an .xcodeproj names it
// relative to its group, so look for it by name.
func resolveConfigFile(proj *iosproj.Project, name string) string {
	direct := filepath.Join(proj.Dir, filepath.FromSlash(name))
	if _, err := os.Stat(direct); err == nil || proj.Kind != iosproj.XcodeProj {
		return direct
	}
	var found []string
	filepath.WalkDir(proj.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") || d.Name() == "Pods" || d.Name() == "build" || d.Name() == "DerivedData" || filepath.Ext(d.Name()) == ".xcodeproj") {
			return fs.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(filepath.ToSlash(p), "/"+filepath.ToSlash(filepath.Clean(name))) {
			found = append(found, p)
		}
		return nil
	})
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

var includeLine = regexp.MustCompile(`(?m)^\s*#include\??\s*"([^"]+)"`)

// includeChain is file and every file it #includes, as absolute paths.
func includeChain(file string, depth int) map[string]bool {
	files := map[string]bool{filepath.Clean(file): true}
	if depth > 8 {
		return files
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return files
	}
	for _, m := range includeLine.FindAllStringSubmatch(string(data), -1) {
		inc := m[1]
		if !filepath.IsAbs(inc) {
			inc = filepath.Join(filepath.Dir(file), filepath.FromSlash(inc))
		}
		for f := range includeChain(inc, depth+1) {
			files[f] = true
		}
	}
	return files
}

type line struct {
	line int
	text string
}

var xcconfigVersion = regexp.MustCompile(`(?m)^\s*((?:MARKETING_VERSION|CURRENT_PROJECT_VERSION)(?:\[[^\]]*\])*\s*=.*?)\s*$`)

func versionLines(file string) []line {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []line
	for _, m := range xcconfigVersion.FindAllStringSubmatchIndex(string(data), -1) {
		text := string(data[m[2]:m[3]])
		if strings.HasSuffix(strings.TrimSpace(text), "$(inherited)") {
			continue
		}
		out = append(out, line{1 + strings.Count(string(data[:m[0]]), "\n"), text})
	}
	return out
}

func sameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

// dedupe drops repeats: one .xcconfig can be reached from several configurations.
func dedupe(ps []Problem) []Problem {
	seen := map[string]bool{}
	var out []Problem
	for _, p := range ps {
		k := fmt.Sprintf("%s|%d|%s", p.File, p.Line, p.Detail)
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// --- Android ---

// BuildFile is an Android app module's build file, or "" when it has none.
func BuildFile(cfg *config.Config, app *config.AndroidApp) string {
	for _, n := range []string{"build.gradle.kts", "build.gradle"} {
		p := filepath.Join(cfg.Abs(app.Path), n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// readsTie says whether a Gradle expression takes the version from tie's lines.
func readsTie(expr string) bool {
	return strings.Contains(expr, "tieVersion") || strings.Contains(expr, "tie.versionCode") || strings.Contains(expr, Properties)
}

func lintAndroid(cfg *config.Config, name string, app *config.AndroidApp) []Problem {
	var out []Problem
	add := func(p Problem) { p.App, p.Platform = name, "android"; out = append(out, p) }
	file := BuildFile(cfg, app)
	if file == "" {
		return nil // doctor reports a module without a build file
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	src := gradle.StripComments(string(data))
	fileRel := rel(cfg, file)
	for _, prop := range []string{"versionCode", "versionName"} {
		for _, a := range gradle.Assignments(src, prop) {
			if readsTie(a.Expr) {
				continue
			}
			add(Problem{Severity: Fail, InCheck: true, File: fileRel, Line: a.Line,
				Detail: fmt.Sprintf("sets %s = %s, not tie's version", prop, a.Expr),
				Fix:    "delete it, and add the lines from tie versions setup"})
		}
	}
	if !strings.Contains(src, Properties) {
		add(Problem{Severity: Fail, File: fileRel,
			Detail: "doesn't read " + Properties,
			Fix:    "add the lines from tie versions setup"})
	}

	// Convention plugins can set versions for every module.
	if root := androidRoot(cfg, cfg.Abs(app.Path)); root != "" {
		for _, dir := range []string{"build-logic", "buildSrc"} {
			filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() && (d.Name() == "build" || strings.HasPrefix(d.Name(), ".")) {
					return fs.SkipDir
				}
				ext := filepath.Ext(p)
				if d.IsDir() || (ext != ".kt" && ext != ".kts" && ext != ".gradle" && ext != ".groovy") {
					return nil
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return nil
				}
				src := gradle.StripComments(string(data))
				for _, prop := range []string{"versionCode", "versionName"} {
					for _, a := range gradle.Assignments(src, prop) {
						if !readsTie(a.Expr) {
							add(Problem{Severity: Warn, File: rel(cfg, p), Line: a.Line,
								Detail: fmt.Sprintf("sets %s = %s for the modules that apply it, which can override tie's version", prop, a.Expr),
								Fix:    "delete it, so each app module takes its version from tie"})
						}
					}
				}
				return nil
			})
		}
	}
	out = dedupe(out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Severity < out[j].Severity })
	return out
}

// androidRoot is the Gradle project (the folder with settings.gradle) an app module is in.
func androidRoot(cfg *config.Config, dir string) string {
	for {
		for _, n := range []string{"settings.gradle.kts", "settings.gradle"} {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				return dir
			}
		}
		if dir == cfg.Root || !strings.HasPrefix(dir, cfg.Root) {
			return ""
		}
		dir = filepath.Dir(dir)
	}
}
