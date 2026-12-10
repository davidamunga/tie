package versions

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gradle"
)

// GradleSnippet is the lines an app module's build file needs to take its version from tie.
// CI can pass -Ptie.versionCode=<n> to set its own build number.
func GradleSnippet(kotlin bool) string {
	if kotlin {
		return `// tie: the version comes from version.properties, which tie versions writes.
val tieVersion = file("version.properties").readLines()
    .filter { "=" in it && !it.startsWith("#") }
    .associate { it.substringBefore("=").trim() to it.substringAfter("=").trim() }

android {
    defaultConfig {
        versionName = tieVersion.getValue("versionName")
        versionCode = (findProperty("tie.versionCode") as String?)?.toInt()
            ?: tieVersion.getValue("versionCode").toInt()
    }
}
`
	}
	return `// tie: the version comes from version.properties, which tie versions writes.
def tieVersion = new Properties()
file('version.properties').withInputStream { tieVersion.load(it) }

android {
    defaultConfig {
        versionName tieVersion.getProperty('versionName')
        versionCode((findProperty('tie.versionCode') ?: tieVersion.getProperty('versionCode')).toInteger())
    }
}
`
}

// Step is one thing to do so an app uses tie's version.
type Step struct {
	App      string `json:"app"`
	Platform string `json:"platform"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Do       string `json:"do"`
	Code     string `json:"code,omitempty"`
	Done     bool   `json:"done"`
}

// Setup lists, per app, what to change so its projects use tie's version files, and how CI sets
// its own build number. Steps already done are marked Done.
func Setup(cfg *config.Config) []Step {
	problems := Lint(cfg)
	var steps []Step
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		if a := app.IOS; a != nil {
			wired := true
			for _, p := range problems {
				if p.App == name && p.Platform == "ios" {
					steps = append(steps, Step{App: name, Platform: "ios", File: p.File, Line: p.Line, Do: p.Detail + ": " + p.Fix})
					if strings.Contains(p.Detail, "doesn't use") {
						wired = false
					}
				}
			}
			if wired {
				steps = append(steps, Step{App: name, Platform: "ios", Do: fmt.Sprintf("use %s in the app target and its extensions", XCConfigPath(a)), Done: true})
			}
			steps = append(steps, Step{App: name, Platform: "ios",
				Do:   "in CI, set the build number when you build (optional; tie's is major*1000000 + minor*1000 + patch)",
				Code: "xcodebuild archive ... CURRENT_PROJECT_VERSION=$BUILD_NUMBER"})
		}
		if a := app.Android; a != nil {
			file := BuildFile(cfg, a)
			reads := false
			for _, p := range problems {
				if p.App != name || p.Platform != "android" {
					continue
				}
				if strings.Contains(p.Detail, "doesn't read") {
					continue // the snippet below
				}
				steps = append(steps, Step{App: name, Platform: "android", File: p.File, Line: p.Line, Do: p.Detail + ": " + p.Fix})
			}
			if file != "" {
				data, _ := os.ReadFile(file)
				reads = strings.Contains(gradle.StripComments(string(data)), Properties)
				steps = append(steps, Step{App: name, Platform: "android", File: rel(cfg, file), Done: reads,
					Do:   "add these lines after the plugins block",
					Code: GradleSnippet(strings.HasSuffix(file, ".kts"))})
			}
			steps = append(steps, Step{App: name, Platform: "android",
				Do:   "in CI, set the build number when you build (optional; tie's is major*1000000 + minor*1000 + patch)",
				Code: "./gradlew bundleRelease -Ptie.versionCode=$BUILD_NUMBER"})
		}
	}
	return steps
}

// Current reads each app's version as its projects have it today, for import. Versions it can't
// read are 1.0.0, with a note.
func Current(cfg *config.Config) (Set, []string) {
	set := Set{}
	var notes []string
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		var a App
		if app.IOS != nil {
			v, build, where := currentIOS(cfg, app.IOS)
			a.IOS = noteVersion(&notes, name, "iOS", v, where)
			notes = append(notes, buildNote(build, a.IOS, where, "CURRENT_PROJECT_VERSION")...)
		}
		if app.Android != nil {
			v, build, where := currentAndroid(cfg, app.Android)
			a.Android = noteVersion(&notes, name, "Android", v, where)
			notes = append(notes, buildNote(build, a.Android, where, "versionCode")...)
		}
		set[name] = a
	}
	return set, notes
}

func noteVersion(notes *[]string, app, platform, found, where string) *Version {
	if found == "" {
		*notes = append(*notes, fmt.Sprintf("%s %s: couldn't read its current version, so it starts at 1.0.0", app, platform))
		return &Version{1, 0, 0}
	}
	v, ok := Lenient(found)
	if !ok {
		*notes = append(*notes, fmt.Sprintf("%s %s: %s has version %q, which isn't MAJOR.MINOR.PATCH, so it starts at 1.0.0", app, platform, where, found))
		return &Version{1, 0, 0}
	}
	if v.String() != found {
		*notes = append(*notes, fmt.Sprintf("%s %s: %s has version %s, written as %s", app, platform, where, found, v))
	}
	return &v
}

// buildNote warns when the project's build number is above the one tie will write: the stores
// reject a build number lower than one already uploaded.
func buildNote(build string, v *Version, where, setting string) []string {
	n, err := strconv.Atoi(build)
	if err != nil || n <= v.Build() {
		return nil
	}
	return []string{fmt.Sprintf("%s has %s %d, above tie's %d for %s: the stores need build numbers to go up, so set a higher one in CI (tie versions setup)", where, setting, n, v.Build(), v)}
}

func currentIOS(cfg *config.Config, app *config.IOSApp) (version, build, where string) {
	ia, why := openIOS(cfg, app)
	if ia == nil {
		logger().Debug("couldn't read the current version", "path", app.Path, "reason", why)
		return "", "", ""
	}
	t := ia.targets[0]
	where = rel(cfg, ia.proj.File)
	version, build = t.Setting("MARKETING_VERSION"), t.Setting("CURRENT_PROJECT_VERSION")
	if version == "" || strings.Contains(version, "$") {
		version = t.InfoProperties["CFBundleShortVersionString"]
	}
	if (version == "" || strings.Contains(version, "$")) && t.InfoPlist != "" {
		if data, err := os.ReadFile(filepath.Join(ia.proj.Dir, t.InfoPlist)); err == nil {
			for _, m := range plistKey.FindAllStringSubmatch(string(data), -1) {
				if m[1] == "CFBundleShortVersionString" {
					version, where = m[2], rel(cfg, filepath.Join(ia.proj.Dir, t.InfoPlist))
				}
			}
		}
	}
	if strings.Contains(version, "$") {
		logger().Debug("couldn't read the current version", "path", where, "target", t.Name,
			"reason", "the version is a build setting, not a literal", "found", version)
		version = ""
	} else if version == "" {
		logger().Debug("couldn't read the current version", "path", where, "target", t.Name,
			"reason", "no MARKETING_VERSION, and no CFBundleShortVersionString in the Info.plist")
	} else {
		logger().Debug("read the current version", "path", where, "target", t.Name, "version", version, "build", build)
	}
	return version, build, where
}

var quoted = regexp.MustCompile(`^["']([^"']*)["']$`)

func currentAndroid(cfg *config.Config, app *config.AndroidApp) (version, build, where string) {
	file := BuildFile(cfg, app)
	if file == "" {
		logger().Debug("couldn't read the current version", "path", app.Path, "reason", "no build.gradle or build.gradle.kts in the module")
		return "", "", ""
	}
	data, err := os.ReadFile(file)
	if err != nil {
		logger().Debug("couldn't read the current version", "path", rel(cfg, file), "reason", err.Error())
		return "", "", ""
	}
	src := gradle.StripComments(string(data))
	where = rel(cfg, file)
	for _, a := range gradle.Assignments(src, "versionName") {
		if m := quoted.FindStringSubmatch(a.Expr); m != nil {
			version = m[1]
			break
		}
	}
	for _, a := range gradle.Assignments(src, "versionCode") {
		if _, err := strconv.Atoi(a.Expr); err == nil {
			build = a.Expr
			break
		}
	}
	switch names := gradle.Assignments(src, "versionName"); {
	case version != "":
		logger().Debug("read the current version", "path", where, "version", version, "build", build)
	case len(names) > 0:
		logger().Debug("couldn't read the current version", "path", where,
			"reason", "versionName isn't a quoted literal", "found", names[0].Expr)
	default:
		logger().Debug("couldn't read the current version", "path", where,
			"reason", "no versionName in the module's build file (set in a convention plugin or a version catalog?)")
	}
	return version, build, where
}

func logger() *slog.Logger { return slog.Default().With("scope", "versions") }
