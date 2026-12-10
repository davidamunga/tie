// Package config reads and writes tie.json, the file at a repo's root that says which apps tie
// manages and where their sources and outputs are.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	FileName = "tie.json"
	// Version is the tie.json format this tie reads and writes.
	Version = 1
	// SchemaURL is the JSON Schema for tie.json, published with every release.
	SchemaURL = "https://github.com/davidamunga/tie/releases/latest/download/tie.schema.json"
)

// Config is tie.json. Every block but apps is optional, and every app has iOS, Android or both.
type Config struct {
	Schema   string         `json:"$schema,omitempty"`
	Version  int            `json:"version"`
	Apps     map[string]App `json:"apps"`
	Strings  *Strings       `json:"strings,omitempty"`
	Versions *Versions      `json:"versions,omitempty"`
	Icons    *Icons         `json:"icons,omitempty"`

	// Path is tie.json's own path; Root is its folder, which every other path is relative to.
	Path string `json:"-"`
	Root string `json:"-"`
}

type App struct {
	IOS     *IOSApp     `json:"ios,omitempty"`
	Android *AndroidApp `json:"android,omitempty"`
}

type IOSApp struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Assets string `json:"assets,omitempty"`
	// Configurations are the Xcode build configurations, by name (Debug, Release, …).
	Configurations map[string]Build `json:"configurations,omitempty"`
}

type AndroidApp struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	// BuildTypes are the Gradle build types, by name (debug, release, …).
	BuildTypes map[string]Build `json:"buildTypes,omitempty"`
}

// Build is one Xcode configuration or Gradle build type.
type Build struct {
	IDSuffix string `json:"idSuffix,omitempty"`
	Badge    string `json:"badge,omitempty"`
}

type Strings struct {
	Source  string          `json:"source"`
	Base    string          `json:"base"`
	IOS     *IOSStrings     `json:"ios,omitempty"`
	Android *AndroidStrings `json:"android,omitempty"`
}

type IOSStrings struct {
	Out    string `json:"out"`
	Format string `json:"format,omitempty"` // xcstrings (default) or strings
	Table  string `json:"table,omitempty"`  // default Tie
}

type AndroidStrings struct {
	Out  string `json:"out"`
	File string `json:"file,omitempty"` // default tie_strings.xml
}

type Versions struct {
	Source string `json:"source"` // versions.json, or "changesets"
}

type Icons struct {
	Source string           `json:"source"`
	Badges map[string]Badge `json:"badges,omitempty"`
}

type Badge struct {
	Label string `json:"label"`
	Color string `json:"color"`
}

// Find walks up from dir to the nearest tie.json. It returns "" when there is none.
func Find(dir string) string {
	for {
		p := filepath.Join(dir, FileName)
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// ErrNotFound is returned by Load when no tie.json is found above the working directory.
var ErrNotFound = errors.New("no tie.json here or in any folder above: run tie init at the repo root")

// Load reads path, or the nearest tie.json above the working directory when path is empty.
func Load(path string) (*Config, error) {
	if path == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		if path = Find(wd); path == "" {
			logger().Debug("no tie.json in this folder or above", "from", wd)
			return nil, ErrNotFound
		}
		if r, err := filepath.Rel(wd, path); err == nil {
			logger().Debug("found", "path", filepath.ToSlash(r))
		}
	} else {
		logger().Debug("from --config", "path", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	c.Path, c.Root = abs, filepath.Dir(abs)
	logger().Debug("read tie.json", "apps", strings.Join(c.AppNames(), ","), "strings", c.Strings != nil, "versions", c.Versions != nil, "icons", c.Icons != nil)
	return c, nil
}

// Parse decodes and validates tie.json. A misspelled key is an error, not silently ignored.
func Parse(data []byte) (*Config, error) {
	// Read the version first, so a newer file gets "upgrade tie" rather than "unknown field".
	var head struct {
		Version *int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, jsonError(data, err)
	}
	switch {
	case head.Version == nil:
		return nil, fmt.Errorf(`"version" is missing: add "version": %d`, Version)
	case *head.Version > Version:
		return nil, fmt.Errorf("this tie.json is format version %d, and this tie reads up to %d: upgrade tie (brew upgrade tie)", *head.Version, Version)
	case *head.Version < 1:
		return nil, fmt.Errorf(`"version" must be %d`, Version)
	}

	c := &Config{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return nil, jsonError(data, err)
	}
	if dec.More() {
		return nil, errors.New("more than one JSON value in the file")
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// jsonError adds the line number to a syntax error, and the key to an unknown-field error.
func jsonError(data []byte, err error) error {
	var syn *json.SyntaxError
	if errors.As(err, &syn) {
		line := 1 + bytes.Count(data[:syn.Offset], []byte("\n"))
		return fmt.Errorf("line %d: %v", line, syn)
	}
	var typ *json.UnmarshalTypeError
	if errors.As(err, &typ) {
		return fmt.Errorf("%q: expected %s, found a JSON %s", typ.Field, typ.Type, typ.Value)
	}
	if msg, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return fmt.Errorf("unknown key %s (check its spelling; see %s)", msg, SchemaURL)
	}
	return err
}

var (
	appName  = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	badgeKey = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

func (c *Config) validate() error {
	var errs []string
	bad := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	path := func(where, p string) {
		switch {
		case p == "":
			bad("%s is missing", where)
		case filepath.IsAbs(p) || strings.HasPrefix(p, "/"):
			bad("%s %q must be relative to tie.json", where, p)
		}
	}

	if len(c.Apps) == 0 {
		bad(`"apps" needs at least one app (run tie init to find them)`)
	}
	for _, name := range SortedKeys(c.Apps) {
		app := c.Apps[name]
		at := "apps." + name
		if !appName.MatchString(name) {
			bad("%s: an app name is lowercase letters, digits and -, starting with a letter", at)
		}
		if app.IOS == nil && app.Android == nil {
			bad(`%s needs "ios", "android" or both`, at)
		}
		if a := app.IOS; a != nil {
			if a.ID == "" {
				bad("%s.ios.id is missing", at)
			}
			path(at+".ios.path", a.Path)
			if a.Assets != "" {
				path(at+".ios.assets", a.Assets)
			}
			for _, b := range SortedKeys(a.Configurations) {
				c.checkBadge(bad, fmt.Sprintf("%s.ios.configurations.%s", at, b), a.Configurations[b].Badge)
			}
		}
		if a := app.Android; a != nil {
			if a.ID == "" {
				bad("%s.android.id is missing", at)
			}
			path(at+".android.path", a.Path)
			for _, b := range SortedKeys(a.BuildTypes) {
				c.checkBadge(bad, fmt.Sprintf("%s.android.buildTypes.%s", at, b), a.BuildTypes[b].Badge)
			}
		}
	}

	if s := c.Strings; s != nil {
		path("strings.source", s.Source)
		if s.Base == "" {
			bad(`strings.base is missing (the locale every other locale falls back to, e.g. "en-US")`)
		}
		if s.IOS != nil {
			path("strings.ios.out", s.IOS.Out)
			if f := s.IOS.Format; f != "" && f != "xcstrings" && f != "strings" {
				bad(`strings.ios.format is "xcstrings" or "strings", not %q`, f)
			}
		}
		if s.Android != nil {
			path("strings.android.out", s.Android.Out)
		}
	}
	if v := c.Versions; v != nil && v.Source != "changesets" {
		path("versions.source", v.Source)
	}
	if ic := c.Icons; ic != nil {
		path("icons.source", ic.Source)
		for _, k := range SortedKeys(ic.Badges) {
			b := ic.Badges[k]
			if !badgeKey.MatchString(k) {
				bad("icons.badges.%s: a badge name is lowercase letters, digits and -", k)
			}
			if strings.TrimSpace(b.Label) == "" {
				bad("icons.badges.%s.label is missing", k)
			}
			if !hexColor.MatchString(b.Color) {
				bad(`icons.badges.%s.color is a hex colour like "#B42318", not %q`, k, b.Color)
			}
		}
	}

	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "\n  "))
	}
	return nil
}

func (c *Config) checkBadge(bad func(string, ...any), at, badge string) {
	if badge == "" {
		return
	}
	if c.Icons == nil {
		bad(`%s.badge is %q, but there is no "icons" block to define it`, at, badge)
		return
	}
	if _, ok := c.Icons.Badges[badge]; !ok {
		bad("%s.badge %q is not in icons.badges (one of: %s)", at, badge, strings.Join(SortedKeys(c.Icons.Badges), ", "))
	}
}

// Marshal writes tie.json with two-space indentation, keys in a stable order and a final newline.
func (c *Config) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Abs turns a tie.json-relative path into an absolute one.
func (c *Config) Abs(rel string) string {
	return filepath.Join(c.Root, filepath.FromSlash(rel))
}

// AppNames is the apps in name order.
func (c *Config) AppNames() []string { return SortedKeys(c.Apps) }

// Platforms says which platforms any app has.
func (c *Config) Platforms() (ios, android bool) {
	for _, a := range c.Apps {
		ios = ios || a.IOS != nil
		android = android || a.Android != nil
	}
	return ios, android
}

func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// logger labels config's --verbose lines. It reads slog's default each time, since the command
// sets it after its flags are parsed.
func logger() *slog.Logger { return slog.Default().With("scope", "config") }
