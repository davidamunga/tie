// Package iosproj reads an iOS project of any kind (a plain .xcodeproj, XcodeGen's project.yml or
// Tuist's Project.swift) into one shape: its targets, their configurations and the build settings
// each target sets itself. tie reads projects; it never writes them.
package iosproj

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/pbxproj"
)

type Kind string

const (
	XcodeProj Kind = "xcodeproj"
	XcodeGen  Kind = "xcodegen"
	Tuist     Kind = "tuist"
)

// Project is an iOS project's targets.
type Project struct {
	File string // the .xcodeproj, project.yml or Project.swift
	Kind Kind
	Dir  string // the folder paths in the project are relative to
	// Source is the project file's text, for XcodeGen and Tuist.
	Source  string
	Targets []Target
	// ConfigFiles are the project-level .xcconfig files by configuration, as the project names them.
	// Targets inherit their settings, below the target's own file and settings.
	ConfigFiles map[string]string
	// Scanned is true when the project was read with a text scan (Tuist), so it may miss things.
	Scanned bool

	// DevelopmentRegion is the project's base language ("en" unless it says otherwise).
	DevelopmentRegion string
	// KnownRegions and FileNames come from the .xcodeproj: for XcodeGen and Tuist, the one they
	// generated, when it's there (Generated is then its path). Without one, both are nil.
	KnownRegions []string
	FileNames    []string
	Generated    string
}

type TargetType string

const (
	App       TargetType = "app"
	Extension TargetType = "extension" // app extensions, ExtensionKit, widgets, watch apps
	Test      TargetType = "test"
	Other     TargetType = "other" // frameworks, libraries, bundles, tools
)

type Target struct {
	Name    string
	Type    TargetType
	Configs []Config
	// InfoPlist is the target's Info.plist, relative to Dir, or "" when Xcode generates it.
	InfoPlist string
	// InfoProperties are Info.plist keys the project file sets directly (XcodeGen's
	// info.properties, Tuist's .extendingDefault).
	InfoProperties map[string]string
	// SettingFrom says, for an XcodeGen target, which template set a build setting
	// ("targetTemplates.App.settings"); settings the target sets itself aren't in it.
	SettingFrom map[string]string
}

type Config struct {
	Name string
	// Settings are the build settings the target sets itself, which override any .xcconfig file.
	Settings map[string]string
	// ConfigFile is the target's .xcconfig file for this configuration, as the project names it,
	// or "" for none.
	ConfigFile string
}

// ID is the target's bundle id in a configuration.
func (t Target) ID(config string) string {
	for _, c := range t.Configs {
		if c.Name == config {
			return c.Settings["PRODUCT_BUNDLE_IDENTIFIER"]
		}
	}
	return ""
}

// IDs are the target's bundle ids by configuration.
func (t Target) IDs() map[string]string {
	ids := map[string]string{}
	for _, c := range t.Configs {
		if id := c.Settings["PRODUCT_BUNDLE_IDENTIFIER"]; id != "" {
			ids[c.Name] = id
		}
	}
	return ids
}

// Setting is the first value a target sets for name in any configuration, preferring Release.
func (t Target) Setting(name string) string {
	var v string
	for _, c := range t.Configs {
		if s, ok := c.Settings[name]; ok && (v == "" || c.Name == "Release") {
			v = s
		}
	}
	return v
}

// Open reads a project.
func Open(file string, kind Kind) (*Project, error) {
	p := &Project{File: file, Kind: kind, Dir: filepath.Dir(file)}
	switch kind {
	case XcodeProj:
		proj, err := pbxproj.Open(file)
		if err != nil {
			return nil, err
		}
		p.Targets = fromPbxproj(proj)
		p.DevelopmentRegion, p.KnownRegions, p.FileNames = proj.DevelopmentRegion, proj.KnownRegions, proj.FileNames
		p.ConfigFiles = map[string]string{}
		for _, c := range proj.Configs {
			if c.BaseConfig != "" {
				p.ConfigFiles[c.Name] = c.BaseConfig
			}
		}
	case XcodeGen:
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		p.Source = string(data)
		p.Targets = fromXcodeGen(p.Source)
		doc := parseYAML(p.Source)
		p.DevelopmentRegion, _ = doc.get("options", "developmentLanguage").(string)
		name, _ := doc.get("name").(string)
		p.readGenerated(name)
		p.ConfigFiles = map[string]string{}
		if files, ok := doc.get("configFiles").(*ymap); ok {
			for _, k := range files.keys {
				if v, ok := files.vals[k].(string); ok {
					p.ConfigFiles[k] = v
				}
			}
		}
	case Tuist:
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		p.Source = string(data)
		p.Targets = fromTuist(p.Source)
		p.Scanned = true
		if m := tuistRegion.FindStringSubmatch(p.Source); m != nil {
			p.DevelopmentRegion = m[1]
		}
		name := ""
		if m := tuistName.FindStringSubmatch(p.Source); m != nil {
			name = m[1]
		}
		p.readGenerated(name)
	default:
		return nil, fmt.Errorf("unknown project kind %q", kind)
	}
	if p.DevelopmentRegion == "" {
		p.DevelopmentRegion = "en"
	}
	return p, nil
}

var tuistRegion = regexp.MustCompile(`developmentRegion:\s*"([^"]+)"`)

// readGenerated reads the regions and files of the .xcodeproj that XcodeGen or Tuist generated,
// named after the project, or the only one in its folder.
func (p *Project) readGenerated(name string) {
	path := filepath.Join(p.Dir, name+".xcodeproj")
	if _, err := os.Stat(path); name == "" || err != nil {
		found, _ := filepath.Glob(filepath.Join(p.Dir, "*.xcodeproj"))
		if len(found) != 1 {
			return
		}
		path = found[0]
	}
	proj, err := pbxproj.Open(path)
	if err != nil {
		return
	}
	p.Generated, p.KnownRegions, p.FileNames = path, proj.KnownRegions, proj.FileNames
	if p.DevelopmentRegion == "" {
		p.DevelopmentRegion = proj.DevelopmentRegion
	}
}

// KindOf says what kind of project file path is, from its name.
func KindOf(path string) (Kind, bool) {
	switch {
	case filepath.Ext(path) == ".xcodeproj":
		return XcodeProj, true
	case filepath.Base(path) == "project.yml":
		return XcodeGen, true
	case filepath.Base(path) == "Project.swift":
		return Tuist, true
	}
	return "", false
}

// Locate finds the project an app folder belongs to: the nearest project.yml, Project.swift or
// .xcodeproj in dir or a folder above it, up to root.
func Locate(root, dir string) (string, Kind, bool) {
	for {
		for _, f := range []struct {
			name string
			kind Kind
		}{{"project.yml", XcodeGen}, {"Project.swift", Tuist}} {
			if info, err := os.Stat(filepath.Join(dir, f.name)); err == nil && !info.IsDir() {
				return filepath.Join(dir, f.name), f.kind, true
			}
		}
		if m, _ := filepath.Glob(filepath.Join(dir, "*.xcodeproj")); len(m) == 1 {
			return m[0], XcodeProj, true
		}
		if dir == root || !strings.HasPrefix(dir, root) {
			return "", "", false
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false
		}
		dir = parent
	}
}

// AppTarget finds the app target whose bundle id, less a configuration's suffix, is id. When
// there is one app target, that's it, whatever its id.
func (p *Project) AppTarget(id string) (*Target, bool) {
	var apps []*Target
	for i := range p.Targets {
		if p.Targets[i].Type == App {
			apps = append(apps, &p.Targets[i])
		}
	}
	for _, t := range apps {
		for _, tid := range t.IDs() {
			if tid == id || strings.HasPrefix(tid, id+".") {
				return t, true
			}
		}
	}
	if len(apps) == 1 {
		return apps[0], true
	}
	return nil, false
}

// Extensions are the extension targets of the app with this id: their bundle ids start with it.
// The App Store requires them to have the app's version.
func (p *Project) Extensions(id string) []*Target {
	var out []*Target
	for i := range p.Targets {
		t := &p.Targets[i]
		if t.Type != Extension {
			continue
		}
		for _, tid := range t.IDs() {
			if strings.HasPrefix(tid, id+".") {
				out = append(out, t)
				break
			}
		}
	}
	return out
}

func targetType(productType string) TargetType {
	pt := strings.TrimPrefix(productType, "com.apple.product-type.")
	switch {
	case pt == "application" || pt == "application.messages":
		return App
	case strings.Contains(pt, "extension") || strings.HasPrefix(pt, "application.watchapp") || strings.HasPrefix(pt, "watchkit"):
		return Extension
	case strings.Contains(pt, "test"):
		return Test
	}
	return Other
}

func fromPbxproj(proj *pbxproj.Project) []Target {
	var out []Target
	for _, t := range proj.Targets {
		tg := Target{Name: t.Name, Type: targetType(t.ProductType)}
		for _, c := range t.Configs {
			cfg := Config{Name: c.Name, Settings: map[string]string{}, ConfigFile: c.BaseConfig}
			for k, v := range c.Settings {
				switch v := v.(type) {
				case string:
					cfg.Settings[k] = v
				case []any:
					var parts []string
					for _, x := range v {
						if s, ok := x.(string); ok {
							parts = append(parts, s)
						}
					}
					cfg.Settings[k] = strings.Join(parts, " ")
				}
			}
			if f := cfg.Settings["INFOPLIST_FILE"]; f != "" && tg.InfoPlist == "" {
				tg.InfoPlist = trimSrcRoot(f)
			}
			tg.Configs = append(tg.Configs, cfg)
		}
		out = append(out, tg)
	}
	return out
}

func trimSrcRoot(p string) string {
	for _, prefix := range []string{"$(SRCROOT)/", "${SRCROOT}/", "$(PROJECT_DIR)/", "${PROJECT_DIR}/"} {
		p = strings.TrimPrefix(p, prefix)
	}
	return p
}

func fromXcodeGen(src string) []Target {
	doc := parseYAML(src)
	configs := []string{"Debug", "Release"}
	if c, ok := doc.get("configs").(*ymap); ok && len(c.keys) > 0 {
		configs = c.keys
	}
	prefix, _ := doc.get("options", "bundleIdPrefix").(string)
	targets, _ := doc.get("targets").(*ymap)
	if targets == nil {
		return nil
	}
	templates, _ := doc.get("targetTemplates").(*ymap)
	var out []Target
	for _, name := range targets.keys {
		own, _ := targets.vals[name].(*ymap)
		t := applyTemplates(own, templates, name, 0)
		typ, _ := t.get("type").(string)
		tg := Target{Name: name, Type: targetType(typ), InfoProperties: map[string]string{}, SettingFrom: map[string]string{}}
		for _, tmpl := range templateChain(own, templates, 0) {
			for _, k := range settingKeys(templates.get(tmpl).(*ymap)) {
				tg.SettingFrom[k] = "targetTemplates." + tmpl + ".settings"
			}
		}
		for _, k := range settingKeys(own) {
			delete(tg.SettingFrom, k)
		}
		settings, _ := t.get("settings").(*ymap)
		base, hasGroups := settings.get("base").(*ymap)
		if !hasGroups {
			if _, ok := settings.get("configs").(*ymap); !ok {
				base = settings // settings without base/configs groups are the base settings
			}
		}
		for _, c := range configs {
			cfg := Config{Name: c, Settings: map[string]string{}}
			if base != nil {
				for _, k := range base.keys {
					if v, ok := base.vals[k].(string); ok {
						cfg.Settings[k] = v
					}
				}
			}
			if per, ok := settings.get("configs", c).(*ymap); ok {
				for _, k := range per.keys {
					if v, ok := per.vals[k].(string); ok {
						cfg.Settings[k] = v
					}
				}
			}
			if _, ok := cfg.Settings["PRODUCT_BUNDLE_IDENTIFIER"]; !ok && prefix != "" && tg.Type == App {
				cfg.Settings["PRODUCT_BUNDLE_IDENTIFIER"] = prefix + "." + name
			}
			cfg.ConfigFile, _ = t.get("configFiles", c).(string)
			tg.Configs = append(tg.Configs, cfg)
		}
		if f, _ := t.get("info", "path").(string); f != "" {
			tg.InfoPlist = f
		} else if f := tg.Setting("INFOPLIST_FILE"); f != "" {
			tg.InfoPlist = trimSrcRoot(f)
		}
		if props, ok := t.get("info", "properties").(*ymap); ok {
			for _, k := range props.keys {
				if v, ok := props.vals[k].(string); ok {
					tg.InfoProperties[k] = v
				}
			}
		}
		out = append(out, tg)
	}
	return out
}

// templateChain lists the templates a target uses, those they use first.
func templateChain(t, templates *ymap, depth int) []string {
	var out []string
	for _, n := range list(t.get("templates")) {
		tmpl, ok := templates.get(n).(*ymap)
		if !ok || depth > 8 {
			continue
		}
		out = append(append(out, templateChain(tmpl, templates, depth+1)...), n)
	}
	return out
}

// settingKeys are the build settings a target or template sets, in any configuration.
func settingKeys(t *ymap) []string {
	settings, _ := t.get("settings").(*ymap)
	if settings == nil {
		return nil
	}
	var out []string
	groups := []*ymap{settings}
	if b, ok := settings.get("base").(*ymap); ok {
		groups = append(groups, b)
	}
	if cs, ok := settings.get("configs").(*ymap); ok {
		for _, c := range cs.keys {
			if m, ok := cs.vals[c].(*ymap); ok {
				groups = append(groups, m)
			}
		}
	}
	for _, g := range groups {
		for _, k := range g.keys {
			if _, ok := g.vals[k].(string); ok {
				out = append(out, k)
			}
		}
	}
	return out
}

// applyTemplates lays a target over the targetTemplates it names, in order, as XcodeGen does,
// with ${target_name} replaced by the target's name.
func applyTemplates(t, templates *ymap, name string, depth int) *ymap {
	names := list(t.get("templates"))
	if len(names) == 0 || templates == nil || depth > 8 {
		return t
	}
	var base *ymap
	for _, n := range names {
		tmpl, ok := templates.vals[n].(*ymap)
		if !ok {
			continue
		}
		tmpl = applyTemplates(tmpl, templates, name, depth+1)
		tmpl = tmpl.replaceAll("${target_name}", name).replaceAll("$target_name", name)
		base = merge(base, tmpl)
	}
	return merge(base, t)
}

var (
	tuistTarget   = regexp.MustCompile(`(?:\.target|Target)\s*\(`)
	tuistName     = regexp.MustCompile(`name:\s*"([^"]+)"`)
	tuistBundle   = regexp.MustCompile(`bundleId:\s*"([^"]+)"`)
	tuistProduct  = regexp.MustCompile(`product:\s*\.(\w+)`)
	tuistSetting  = regexp.MustCompile(`"([A-Z][A-Z0-9_]+)"\s*:\s*(?:\.string\()?"([^"]*)"`)
	tuistMarketVe = regexp.MustCompile(`\.marketingVersion\(\s*"([^"]*)"`)
	tuistBuildVe  = regexp.MustCompile(`\.currentProjectVersion\(\s*"([^"]*)"`)
	tuistInfoKey  = regexp.MustCompile(`"(CF[A-Za-z]+|NS[A-Za-z]+|UI[A-Za-z]+)"\s*:\s*(?:\.string\()?"([^"]*)"`)
)

var tuistProducts = map[string]TargetType{
	"app": App, "appExtension": Extension, "extensionKitExtension": Extension, "watch2App": Extension,
	"watch2Extension": Extension, "messagesExtension": Extension, "appClip": App,
	"unitTests": Test, "uiTests": Test,
}

func fromTuist(src string) []Target {
	locs := tuistTarget.FindAllStringIndex(src, -1)
	var out []Target
	for i, loc := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		chunk := src[loc[1]:end]
		name := tuistName.FindStringSubmatch(chunk)
		product := tuistProduct.FindStringSubmatch(chunk)
		if name == nil || product == nil {
			continue
		}
		typ, ok := tuistProducts[product[1]]
		if !ok {
			typ = Other
		}
		settings := map[string]string{}
		info := map[string]string{}
		for _, m := range tuistSetting.FindAllStringSubmatch(chunk, -1) {
			settings[m[1]] = m[2]
		}
		for _, m := range tuistInfoKey.FindAllStringSubmatch(chunk, -1) {
			info[m[1]] = m[2]
			delete(settings, m[1]) // an Info.plist key, not a build setting
		}
		if m := tuistMarketVe.FindStringSubmatch(chunk); m != nil {
			settings["MARKETING_VERSION"] = m[1]
		}
		if m := tuistBuildVe.FindStringSubmatch(chunk); m != nil {
			settings["CURRENT_PROJECT_VERSION"] = m[1]
		}
		if b := tuistBundle.FindStringSubmatch(chunk); b != nil {
			settings["PRODUCT_BUNDLE_IDENTIFIER"] = b[1]
		}
		tg := Target{Name: name[1], Type: typ, InfoProperties: info}
		for _, c := range []string{"Debug", "Release"} {
			s := make(map[string]string, len(settings))
			for k, v := range settings {
				s[k] = v
			}
			tg.Configs = append(tg.Configs, Config{Name: c, Settings: s})
		}
		out = append(out, tg)
	}
	return out
}

// ConfigNames are the configuration names a project's targets use, in order.
func (p *Project) ConfigNames() []string {
	seen := map[string]bool{}
	var names []string
	for _, t := range p.Targets {
		for _, c := range t.Configs {
			if !seen[c.Name] {
				seen[c.Name] = true
				names = append(names, c.Name)
			}
		}
	}
	sort.Strings(names)
	return names
}
