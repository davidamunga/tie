package l10n

import (
	"path"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/iosproj"
)

const (
	DefaultTable       = "Tie"
	DefaultAndroidFile = "tie_strings.xml"
	LocalesConfigFile  = "tie_locales_config.xml"
	FormatXCStrings    = "xcstrings"
	FormatStrings      = "strings"
)

// Table is the iOS strings table's name.
func Table(s *config.Strings) string {
	if s.IOS != nil && s.IOS.Table != "" {
		return s.IOS.Table
	}
	return DefaultTable
}

// Format is the iOS output format: xcstrings or strings.
func Format(s *config.Strings) string {
	if s.IOS != nil && s.IOS.Format != "" {
		return s.IOS.Format
	}
	return FormatXCStrings
}

// AndroidFile is the strings file's name in each values folder.
func AndroidFile(s *config.Strings) string {
	if s.Android != nil && s.Android.File != "" {
		return s.Android.File
	}
	return DefaultAndroidFile
}

// TablePath is the iOS String Catalog's path, relative to tie.json (xcstrings format).
func TablePath(s *config.Strings) string { return path.Join(s.IOS.Out, Table(s)+".xcstrings") }

// IOSProject opens the project of the first iOS app, or returns nil.
func IOSProject(cfg *config.Config) *iosproj.Project {
	for _, name := range cfg.AppNames() {
		a := cfg.Apps[name].IOS
		if a == nil {
			continue
		}
		file, kind, ok := iosproj.Locate(cfg.Root, cfg.Abs(a.Path))
		if !ok {
			continue
		}
		if p, err := iosproj.Open(file, kind); err == nil {
			return p
		}
	}
	return nil
}

// Language is a tag's language subtag: en for en-US.
func Language(tag string) string {
	lang, _, _ := strings.Cut(tag, "-")
	return lang
}

// IOSLocales maps each tag to its name on iOS. The base takes the project's development region
// when that is the base or its language (en for en-US), so a device in any English falls back
// to it; every other tag is used as it is.
func IOSLocales(cat *Catalog, devRegion string) map[string]string {
	out := map[string]string{}
	for _, l := range cat.Locales {
		out[l.Tag] = l.Tag
	}
	if devRegion != "" && (devRegion == cat.Base || devRegion == Language(cat.Base)) {
		out[cat.Base] = devRegion
	}
	return out
}

// Generate makes every strings file.
func Generate(cfg *config.Config, cat *Catalog) []gen.Output {
	s := cfg.Strings
	source := strings.TrimSuffix(s.Source, "/") + "/"
	var outs []gen.Output
	add := func(p string, data []byte) { outs = append(outs, gen.Output{Path: p, Data: data}) }

	if s.IOS != nil {
		dev := ""
		if p := IOSProject(cfg); p != nil {
			dev = p.DevelopmentRegion
		}
		locales := IOSLocales(cat, dev)
		table, infoKeys := Table(s), cat.InfoPlistKeys()
		var iosApps []*config.IOSApp
		for _, name := range cfg.AppNames() {
			if a := cfg.Apps[name].IOS; a != nil {
				iosApps = append(iosApps, a)
			}
		}
		if Format(s) == FormatXCStrings {
			add(TablePath(s), XCStrings(cat, locales))
			if len(infoKeys) > 0 {
				for _, a := range iosApps {
					add(path.Join(a.Path, "InfoPlist.xcstrings"), InfoPlistXCStrings(cat, locales))
				}
			}
		} else {
			plurals := false
			for k := range cat.IOSKeys {
				plurals = plurals || cat.BaseLocale().Entries[k].Plural
			}
			for _, l := range cat.Locales {
				lproj := locales[l.Tag] + ".lproj"
				add(path.Join(s.IOS.Out, lproj, table+".strings"), LegacyStrings(cat, l, source, false))
				if plurals {
					add(path.Join(s.IOS.Out, lproj, table+".stringsdict"), LegacyStringsdict(cat, l, source))
				}
				if len(infoKeys) > 0 {
					for _, a := range iosApps {
						add(path.Join(a.Path, lproj, "InfoPlist.strings"), LegacyStrings(cat, l, source, true))
					}
				}
			}
		}
	}

	if s.Android != nil {
		for _, l := range cat.Locales {
			has := false
			for k := range l.Entries {
				has = has || cat.AndroidNames[k] != ""
			}
			if has || l.Tag == cat.Base {
				add(path.Join(s.Android.Out, ValuesDir(l.Tag, cat.Base), AndroidFile(s)), AndroidXML(cat, l, source))
			}
		}
		if len(cat.Locales) > 1 {
			add(path.Join(s.Android.Out, "xml", LocalesConfigFile), LocalesConfig(cat, source))
		}
	}
	return outs
}
