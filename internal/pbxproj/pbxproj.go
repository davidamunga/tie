// Package pbxproj reads an Xcode project.pbxproj: its app targets, their build configurations
// and settings, and the project's regions. tie only reads it; it never writes the project.
package pbxproj

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Project is the parts of an .xcodeproj tie needs.
type Project struct {
	Path              string // the .xcodeproj folder
	DevelopmentRegion string
	KnownRegions      []string
	Targets           []Target
	// Configs are the project-level build configurations, which targets inherit from.
	Configs []Config
	// FileNames is the name of every file and folder the project references (Assets.xcassets, …),
	// plus every synchronized folder's path.
	FileNames []string
}

type Target struct {
	Name        string
	ProductType string // e.g. com.apple.product-type.application
	Configs     []Config
}

// IsApp says whether the target builds an app (not a framework, extension or test bundle).
func (t Target) IsApp() bool {
	return t.ProductType == "com.apple.product-type.application"
}

type Config struct {
	Name string
	// Settings are the build settings set in the project file. A value is a string, or a []any
	// for a list. Settings from an .xcconfig file are not included.
	Settings map[string]any
	// BaseConfig is the .xcconfig file this configuration is based on, if any, by path.
	BaseConfig string
}

// Setting returns a string setting, and whether it is set.
func (c Config) Setting(name string) (string, bool) {
	v, ok := c.Settings[name]
	if !ok {
		return "", false
	}
	s, isString := v.(string)
	return s, isString
}

// Open reads the project.pbxproj inside an .xcodeproj folder.
func Open(xcodeproj string) (*Project, error) {
	data, err := os.ReadFile(filepath.Join(xcodeproj, "project.pbxproj"))
	if err != nil {
		return nil, err
	}
	p, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(xcodeproj, "project.pbxproj"), err)
	}
	p.Path = xcodeproj
	return p, nil
}

// Decode reads a project.pbxproj's contents.
func Decode(data []byte) (*Project, error) {
	v, err := Parse(data)
	if err != nil {
		return nil, err
	}
	top, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("not a project file: the top level is not a dictionary")
	}
	objects, _ := top["objects"].(map[string]any)
	obj := func(id any) map[string]any {
		s, _ := id.(string)
		o, _ := objects[s].(map[string]any)
		return o
	}
	str := func(o map[string]any, k string) string { s, _ := o[k].(string); return s }
	list := func(o map[string]any, k string) []any { l, _ := o[k].([]any); return l }

	root := obj(top["rootObject"])
	if root == nil || str(root, "isa") != "PBXProject" {
		return nil, errors.New("not a project file: no PBXProject root object")
	}
	configs := func(listID any) []Config {
		var out []Config
		for _, id := range list(obj(listID), "buildConfigurations") {
			c := obj(id)
			settings, _ := c["buildSettings"].(map[string]any)
			cfg := Config{Name: str(c, "name"), Settings: settings}
			if ref := obj(c["baseConfigurationReference"]); ref != nil {
				cfg.BaseConfig = str(ref, "path")
			}
			out = append(out, cfg)
		}
		return out
	}

	p := &Project{
		DevelopmentRegion: str(root, "developmentRegion"),
		Configs:           configs(root["buildConfigurationList"]),
	}
	for _, r := range list(root, "knownRegions") {
		if s, ok := r.(string); ok {
			p.KnownRegions = append(p.KnownRegions, s)
		}
	}
	for _, id := range list(root, "targets") {
		t := obj(id)
		p.Targets = append(p.Targets, Target{
			Name:        str(t, "name"),
			ProductType: str(t, "productType"),
			Configs:     configs(t["buildConfigurationList"]),
		})
	}
	for _, o := range objects {
		o, _ := o.(map[string]any)
		switch str(o, "isa") {
		case "PBXFileReference", "PBXGroup", "PBXVariantGroup", "PBXFileSystemSynchronizedRootGroup":
			if path := str(o, "path"); path != "" {
				p.FileNames = append(p.FileNames, path)
			}
		}
	}
	sort.Strings(p.FileNames)
	return p, nil
}

// Parse reads an old-style (OpenStep) property list, the format of project.pbxproj. Dictionaries
// become map[string]any, arrays []any, and every scalar a string.
func Parse(data []byte) (any, error) {
	r := &reader{s: string(data)}
	v, err := r.value()
	if err != nil {
		return nil, err
	}
	r.space()
	if r.i < len(r.s) {
		return nil, r.errorf("unexpected %q after the end of the property list", r.s[r.i])
	}
	return v, nil
}

type reader struct {
	s string
	i int
}

func (r *reader) errorf(format string, a ...any) error {
	line := 1 + strings.Count(r.s[:min(r.i, len(r.s))], "\n")
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, a...))
}

// space skips whitespace and comments.
func (r *reader) space() {
	for r.i < len(r.s) {
		switch {
		case strings.HasPrefix(r.s[r.i:], "/*"):
			end := strings.Index(r.s[r.i+2:], "*/")
			if end < 0 {
				r.i = len(r.s)
				return
			}
			r.i += 2 + end + 2
		case strings.HasPrefix(r.s[r.i:], "//"):
			end := strings.IndexByte(r.s[r.i:], '\n')
			if end < 0 {
				r.i = len(r.s)
				return
			}
			r.i += end + 1
		case strings.ContainsRune(" \t\r\n", rune(r.s[r.i])):
			r.i++
		default:
			return
		}
	}
}

func (r *reader) expect(c byte) error {
	r.space()
	if r.i >= len(r.s) {
		return r.errorf("expected %q, found the end of the file", c)
	}
	if r.s[r.i] != c {
		return r.errorf("expected %q, found %q", c, r.s[r.i])
	}
	r.i++
	return nil
}

func (r *reader) value() (any, error) {
	r.space()
	if r.i >= len(r.s) {
		return nil, r.errorf("unexpected end of the file")
	}
	switch r.s[r.i] {
	case '{':
		r.i++
		m := map[string]any{}
		for {
			r.space()
			if r.i < len(r.s) && r.s[r.i] == '}' {
				r.i++
				return m, nil
			}
			key, err := r.scalar()
			if err != nil {
				return nil, err
			}
			if err := r.expect('='); err != nil {
				return nil, err
			}
			v, err := r.value()
			if err != nil {
				return nil, err
			}
			m[key] = v
			if err := r.expect(';'); err != nil {
				return nil, err
			}
		}
	case '(':
		r.i++
		var l []any
		for {
			r.space()
			if r.i < len(r.s) && r.s[r.i] == ')' {
				r.i++
				return l, nil
			}
			v, err := r.value()
			if err != nil {
				return nil, err
			}
			l = append(l, v)
			r.space()
			if r.i < len(r.s) && r.s[r.i] == ',' {
				r.i++
				continue
			}
			if err := r.expect(')'); err != nil {
				return nil, err
			}
			return l, nil
		}
	case '<':
		end := strings.IndexByte(r.s[r.i:], '>')
		if end < 0 {
			return nil, r.errorf("unterminated data")
		}
		v := r.s[r.i : r.i+end+1]
		r.i += end + 1
		return v, nil
	default:
		return r.scalar()
	}
}

func unquoted(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_$+/:.-", c) >= 0
}

// scalar reads a quoted or unquoted string.
func (r *reader) scalar() (string, error) {
	r.space()
	if r.i >= len(r.s) {
		return "", r.errorf("unexpected end of the file")
	}
	if r.s[r.i] != '"' {
		start := r.i
		for r.i < len(r.s) && unquoted(r.s[r.i]) {
			r.i++
		}
		if r.i == start {
			return "", r.errorf("unexpected %q", r.s[r.i])
		}
		return r.s[start:r.i], nil
	}
	r.i++
	var b strings.Builder
	for r.i < len(r.s) {
		c := r.s[r.i]
		switch c {
		case '"':
			r.i++
			return b.String(), nil
		case '\\':
			if r.i+1 >= len(r.s) {
				return "", r.errorf("unterminated string")
			}
			r.i++
			e := r.s[r.i]
			r.i++
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'a':
				b.WriteByte('\a')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'v':
				b.WriteByte('\v')
			case 'U':
				if r.i+4 > len(r.s) {
					return "", r.errorf("bad \\U escape")
				}
				n, err := strconv.ParseUint(r.s[r.i:r.i+4], 16, 32)
				if err != nil {
					return "", r.errorf("bad \\U escape")
				}
				b.WriteRune(rune(n))
				r.i += 4
			case '0', '1', '2', '3', '4', '5', '6', '7':
				j := r.i - 1
				for r.i < len(r.s) && r.i-j < 3 && r.s[r.i] >= '0' && r.s[r.i] <= '7' {
					r.i++
				}
				n, _ := strconv.ParseUint(r.s[j:r.i], 8, 8)
				b.WriteByte(byte(n))
			default: // \" \\ \' and anything else stand for themselves
				b.WriteByte(e)
			}
		default:
			b.WriteByte(c)
			r.i++
		}
	}
	return "", r.errorf("unterminated string")
}
