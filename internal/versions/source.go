package versions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/davidamunga/tie/internal/config"
)

// Changesets is the versions.source value that reads versions/<app>-<platform>/package.json,
// the layout Changesets bumps.
const Changesets = "changesets"

// App is one app's versions; a platform the app doesn't have is nil.
type App struct {
	IOS     *Version
	Android *Version
	// Other keeps the versions of platforms this tie.json doesn't have, as written: a
	// versions.json shared by an iOS repo and an Android repo has both, and each repo writes the
	// other's back unchanged.
	Other map[string]string
}

// Set is every app's versions, by app name.
type Set map[string]App

// Load reads the versions source tie.json names. Every app and platform in tie.json must have a
// version, and the source can't name apps tie.json doesn't have. It can name a platform an app
// doesn't have here (the file may be shared with the other platform's repo): tie keeps it.
func Load(cfg *config.Config) (Set, error) {
	if cfg.Versions == nil {
		return nil, errors.New(`tie.json has no "versions" block: run tie versions import to start from the projects' current versions`)
	}
	if cfg.Versions.Source == Changesets {
		return loadChangesets(cfg)
	}
	path := cfg.Abs(cfg.Versions.Source)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s doesn't exist: run tie versions import to create it", cfg.Versions.Source)
	}
	if err != nil {
		return nil, err
	}
	set, err := parse(cfg, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.Versions.Source, err)
	}
	return set, nil
}

func parse(cfg *config.Config, data []byte) (Set, error) {
	var raw map[string]map[string]string
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf(`%v (expected {"<app>": {"ios": "1.0.0", "android": "1.0.0"}})`, err)
	}
	var errs []string
	set := Set{}
	for _, name := range config.SortedKeys(raw) {
		if _, ok := cfg.Apps[name]; !ok {
			errs = append(errs, fmt.Sprintf("%s isn't an app in tie.json (apps: %s)", name, strings.Join(cfg.AppNames(), ", ")))
		}
	}
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		entry, ok := raw[name]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s has no versions: add \"%s\": {%s}", name, name, skeleton(app)))
			continue
		}
		var a App
		for _, p := range config.SortedKeys(entry) {
			s := entry[p]
			var dst **Version
			switch {
			case p == "ios" && app.IOS != nil:
				dst = &a.IOS
			case p == "android" && app.Android != nil:
				dst = &a.Android
			case p == "ios" || p == "android":
				if _, err := Parse(s); err != nil {
					errs = append(errs, fmt.Sprintf("%s.%s: %v", name, p, err))
					continue
				}
				if a.Other == nil {
					a.Other = map[string]string{}
				}
				a.Other[p] = s
				continue
			default:
				errs = append(errs, fmt.Sprintf("%s.%s: unknown key (use ios and android)", name, p))
				continue
			}
			v, err := Parse(s)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s.%s: %v", name, p, err))
				continue
			}
			*dst = &v
		}
		if app.IOS != nil && a.IOS == nil && entry["ios"] == "" {
			errs = append(errs, fmt.Sprintf(`%s has no iOS version: add "ios": "1.0.0"`, name))
		}
		if app.Android != nil && a.Android == nil && entry["android"] == "" {
			errs = append(errs, fmt.Sprintf(`%s has no Android version: add "android": "1.0.0"`, name))
		}
		set[name] = a
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n  "))
	}
	return set, nil
}

func skeleton(app config.App) string {
	var parts []string
	if app.IOS != nil {
		parts = append(parts, `"ios": "1.0.0"`)
	}
	if app.Android != nil {
		parts = append(parts, `"android": "1.0.0"`)
	}
	return strings.Join(parts, ", ")
}

// Marshal writes versions.json: one line per app, apps in name order, so a bump is a one-line diff.
func (s Set) Marshal() []byte {
	var b bytes.Buffer
	b.WriteString("{\n")
	names := config.SortedKeys(s)
	for i, name := range names {
		a := s[name]
		var parts []string
		if a.IOS != nil {
			parts = append(parts, fmt.Sprintf(`"ios": %q`, a.IOS.String()))
		} else if v, ok := a.Other["ios"]; ok {
			parts = append(parts, fmt.Sprintf(`"ios": %q`, v))
		}
		if a.Android != nil {
			parts = append(parts, fmt.Sprintf(`"android": %q`, a.Android.String()))
		} else if v, ok := a.Other["android"]; ok {
			parts = append(parts, fmt.Sprintf(`"android": %q`, v))
		}
		fmt.Fprintf(&b, "  %q: { %s }", name, strings.Join(parts, ", "))
		if i < len(names)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("}\n")
	return b.Bytes()
}

// Save writes versions.json. Changesets sources are read-only: Changesets bumps them.
func (s Set) Save(cfg *config.Config) error {
	if cfg.Versions.Source == Changesets {
		return errors.New("versions come from Changesets here (versions/<app>-<platform>/package.json): add a changeset and run changeset version")
	}
	return os.WriteFile(cfg.Abs(cfg.Versions.Source), s.Marshal(), 0o644)
}

// ChangesetsPath is where Changesets keeps an app's version for a platform.
func ChangesetsPath(app, platform string) string {
	return filepath.ToSlash(filepath.Join("versions", app+"-"+platform, "package.json"))
}

func loadChangesets(cfg *config.Config) (Set, error) {
	set := Set{}
	var errs []string
	read := func(name, platform string) *Version {
		rel := ChangesetsPath(name, platform)
		data, err := os.ReadFile(cfg.Abs(rel))
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", rel, err))
			return nil
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(data, &pkg); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", rel, err))
			return nil
		}
		v, err := Parse(pkg.Version)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", rel, err))
			return nil
		}
		return &v
	}
	for _, name := range cfg.AppNames() {
		app := cfg.Apps[name]
		var a App
		if app.IOS != nil {
			a.IOS = read(name, "ios")
		}
		if app.Android != nil {
			a.Android = read(name, "android")
		}
		set[name] = a
	}
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "\n  "))
	}
	return set, nil
}

// SourceFor names where an app's version for a platform comes from, for messages.
func SourceFor(cfg *config.Config, app, platform string) string {
	if cfg.Versions.Source == Changesets {
		return ChangesetsPath(app, platform)
	}
	return cfg.Versions.Source
}

func platformName(p string) string {
	if p == "ios" {
		return "iOS"
	}
	return "Android"
}
