// Package l10n reads the strings source (i18next v4 JSON, one folder per locale) and writes each
// platform's strings files from it: a String Catalog (or .strings and .stringsdict) for iOS, and
// strings.xml for Android.
package l10n

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
)

// Severity says whether a problem stops tie from writing the files.
type Severity int

const (
	Fail Severity = iota
	Warn
)

func (s Severity) MarshalText() ([]byte, error) {
	if s == Warn {
		return []byte("warn"), nil
	}
	return []byte("fail"), nil
}

// Problem is something wrong in the source, or in a project, that tie found.
type Problem struct {
	Severity Severity `json:"severity"`
	File     string   `json:"file,omitempty"` // relative to tie.json
	Line     int      `json:"line,omitempty"`
	Key      string   `json:"key,omitempty"`
	Detail   string   `json:"detail"`
	Fix      string   `json:"fix,omitempty"`
	// InCheck is true for project problems tie check reports, not only tie doctor.
	InCheck bool `json:"inCheck,omitempty"`
}

func (p Problem) String() string {
	where := p.File
	if p.Line > 0 {
		where = fmt.Sprintf("%s:%d", where, p.Line)
	}
	if p.Key != "" {
		where += " " + p.Key
	}
	if where == "" {
		return p.Detail
	}
	return where + ": " + p.Detail
}

// Kind is what a placeholder holds.
type Kind int

const (
	Text  Kind = iota // a string the code passes in
	Count             // {{count}}: the number that picks a plural's form
)

// Arg is a placeholder of an entry, in the order the platforms number them.
type Arg struct {
	Name string
	Kind Kind
}

// Part is a piece of a string: literal text, or a placeholder when Arg is set.
type Part struct {
	Text string
	Arg  string
}

// Plural forms, in CLDR order. i18next writes them as key_one, key_other.
var pluralForms = []string{"zero", "one", "two", "few", "many", "other"}

// Entry is one key of one locale: a text, or a plural with a text per form.
type Entry struct {
	Key    string
	Plural bool
	Forms  map[string]string // "text", or the plural forms
	Parsed map[string][]Part
	File   string // where it was read, relative to tie.json
}

// FormNames are the entry's forms in CLDR order ("text" for a text).
func (e *Entry) FormNames() []string {
	if !e.Plural {
		return []string{"text"}
	}
	var out []string
	for _, f := range pluralForms {
		if _, ok := e.Forms[f]; ok {
			out = append(out, f)
		}
	}
	return out
}

// Locale is one folder of the source.
type Locale struct {
	Tag     string
	Entries map[string]*Entry
}

// Catalog is the whole source, checked.
type Catalog struct {
	Base     string
	Locales  []*Locale // the base first, then the others by tag
	Args     map[string][]Arg
	Comments map[string]string
	// Keys are the base's keys, sorted.
	Keys []string
	// AndroidNames and IOSKeys give each key's name on the platform; a key that doesn't go to a
	// platform (ios.* on Android) isn't in its map.
	AndroidNames map[string]string
	IOSKeys      map[string]string
}

// BaseLocale is the base locale.
func (c *Catalog) BaseLocale() *Locale { return c.Locales[0] }

const (
	commentsDir = "comments"
	keysDir     = "keys"
	iosPrefix   = "ios."
	andPrefix   = "android."
	// InfoPlistPrefix keys are Info.plist text: ios.infoPlist.NSCameraUsageDescription.
	InfoPlistPrefix = "ios.infoPlist."
)

var (
	tagPattern     = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	segmentPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
	placeholder    = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	argName        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pluralLeaf     = regexp.MustCompile(`^(.+)_(zero|one|two|few|many|other)$`)
	ordinalLeaf    = regexp.MustCompile(`_ordinal_(zero|one|two|few|many|other)$`)
	plistKey       = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]+$`)
)

// Read reads and checks the source that tie.json's strings block names. It returns the catalog
// only when nothing failed; problems may hold warnings either way.
func Read(cfg *config.Config) (*Catalog, []Problem) {
	s := cfg.Strings
	r := &reader{cfg: cfg, dir: cfg.Abs(s.Source)}
	cat := r.read(s.Base)
	for _, p := range r.problems {
		if p.Severity == Fail {
			return nil, r.problems
		}
	}
	return cat, r.problems
}

type reader struct {
	cfg      *config.Config
	dir      string
	problems []Problem
}

func (r *reader) rel(path string) string {
	if rel, err := filepath.Rel(r.cfg.Root, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return path
}

func (r *reader) fail(file, key, format string, a ...any) {
	r.problems = append(r.problems, Problem{Severity: Fail, File: file, Key: key, Detail: fmt.Sprintf(format, a...)})
}

func (r *reader) warn(file, key, format string, a ...any) {
	r.problems = append(r.problems, Problem{Severity: Warn, File: file, Key: key, Detail: fmt.Sprintf(format, a...)})
}

func (r *reader) read(base string) *Catalog {
	srcRel := r.rel(r.dir)
	dirs, err := os.ReadDir(r.dir)
	if err != nil {
		r.fail(srcRel, "", "can't read the strings folder: %v", errors.Unwrap(err))
		return nil
	}
	var tags []string
	for _, d := range dirs {
		name := d.Name()
		switch {
		case strings.HasPrefix(name, "."), name == commentsDir, name == keysDir, name == "import-report.json":
		case !d.IsDir():
			r.warn(srcRel+"/"+name, "", "ignored: the strings folder holds a folder per locale (en-US/), comments/ and keys/")
		case !tagPattern.MatchString(name):
			r.fail(srcRel+"/"+name, "", "a locale folder's name is a BCP 47 tag, like en-US or pt-BR")
		case name != base:
			tags = append(tags, name)
		}
	}
	if _, err := os.Stat(filepath.Join(r.dir, base)); err != nil {
		r.fail(srcRel+"/"+base, "", "the base locale's folder is missing (strings.base in tie.json is %s)", base)
		return nil
	}
	sort.Strings(tags)

	cat := &Catalog{Base: base, Args: map[string][]Arg{}, Comments: map[string]string{}}
	for _, tag := range append([]string{base}, tags...) {
		cat.Locales = append(cat.Locales, r.readLocale(tag))
	}
	b := cat.BaseLocale()
	for k := range b.Entries {
		cat.Keys = append(cat.Keys, k)
	}
	sort.Strings(cat.Keys)

	for _, k := range cat.Keys {
		e := b.Entries[k]
		cat.Args[k] = r.argsOf(e)
		if e.Plural {
			if _, ok := e.Forms["other"]; !ok {
				r.fail(e.File, k, "a plural needs %s_other", last(k))
			}
		}
		if strings.HasPrefix(k, iosPrefix) && strings.HasPrefix(k, InfoPlistPrefix) {
			name := strings.TrimPrefix(k, InfoPlistPrefix)
			switch {
			case !plistKey.MatchString(name):
				if guess := infoPlistKey(name); guess != "" {
					r.fail(e.File, k, "ios.infoPlist keys end with the Info.plist key: rename it %s%s", InfoPlistPrefix, guess)
				} else {
					r.fail(e.File, k, "ios.infoPlist keys end with the Info.plist key, e.g. %sNSCameraUsageDescription", InfoPlistPrefix)
				}
			case e.Plural || len(cat.Args[k]) > 0:
				r.fail(e.File, k, "Info.plist text takes no placeholders or plural forms")
			}
		}
		// key_suffix next to key: i18next's context, which tie doesn't support.
		if i := strings.LastIndex(k, "_"); i > 0 {
			if _, ok := b.Entries[k[:i]]; ok {
				r.warn(e.File, k, "%s is also a key: if this is i18next context (_%s), tie doesn't support it and writes it as a key of its own", k[:i], k[i+1:])
			}
		}
	}
	r.checkPluralForms(b)
	for _, l := range cat.Locales[1:] {
		r.checkLocale(cat, l)
		r.checkPluralForms(l)
	}
	r.readComments(cat)
	r.platformOnly(cat)
	r.names(cat)
	return cat
}

func last(key string) string { return key[strings.LastIndex(key, ".")+1:] }

// readLocale reads one locale's area files.
func (r *reader) readLocale(tag string) *Locale {
	l := &Locale{Tag: tag, Entries: map[string]*Entry{}}
	dir := filepath.Join(r.dir, tag)
	files, err := os.ReadDir(dir)
	if err != nil {
		r.fail(r.rel(dir), "", "%v", errors.Unwrap(err))
		return l
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".") {
			continue
		}
		file := r.rel(filepath.Join(dir, f.Name()))
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
			r.fail(file, "", "a locale folder holds only <area>.json files")
			continue
		}
		area := strings.TrimSuffix(f.Name(), ".json")
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			r.fail(file, "", "%v", err)
			continue
		}
		leaves, err := readLeaves(data)
		if err != nil {
			r.fail(file, "", "%v", err)
			continue
		}
		grouped := map[string]*Entry{}
		var order []string
		for _, lf := range leaves {
			if ordinalLeaf.MatchString(lf.key) {
				r.fail(file, lf.key, "i18next ordinal plurals (_ordinal_one) aren't supported")
				continue
			}
			key, form := lf.key, "text"
			if m := pluralLeaf.FindStringSubmatch(lf.key); m != nil {
				key, form = m[1], m[2]
			}
			if !r.validKey(file, key) {
				continue
			}
			if !strings.HasPrefix(key, area+".") {
				r.fail(file, key, "keys in %s.json sit under %s", area, area)
				continue
			}
			e, ok := grouped[key]
			if !ok {
				e = &Entry{Key: key, Plural: form != "text", Forms: map[string]string{}, Parsed: map[string][]Part{}, File: file}
				grouped[key] = e
				order = append(order, key)
			}
			if e.Plural != (form != "text") {
				r.fail(file, key, "both a text and plural forms (%s_one)", last(key))
				continue
			}
			if strings.TrimSpace(lf.text) == "" {
				r.fail(file, lf.key, "empty")
				continue
			}
			parts, err := parse(lf.text)
			if err != nil {
				r.fail(file, lf.key, "%v", err)
				continue
			}
			e.Forms[form], e.Parsed[form] = lf.text, parts
		}
		for _, k := range order {
			if prev, ok := l.Entries[k]; ok {
				r.fail(file, k, "also in %s", prev.File)
				continue
			}
			l.Entries[k] = grouped[k]
		}
	}
	return l
}

func (r *reader) validKey(file, key string) bool {
	segs := strings.Split(key, ".")
	if len(segs) < 2 {
		r.fail(file, key, "a key has at least two parts, the area first: calls.title")
		return false
	}
	for _, s := range segs {
		if !segmentPattern.MatchString(s) {
			r.fail(file, key, "each part of a key is letters, digits, _ or -")
			return false
		}
	}
	return true
}

type leaf struct{ key, text string }

// readLeaves reads an i18next file's strings as dotted keys, in file order.
func readLeaves(data []byte) ([]leaf, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if t, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("not JSON: %v", err)
	} else if t != json.Delim('{') {
		return nil, errors.New("an i18next file is an object of objects and strings")
	}
	var out []leaf
	var walk func(prefix string) error
	walk = func(prefix string) error {
		seen := map[string]bool{}
		for dec.More() {
			t, err := dec.Token()
			if err != nil {
				return fmt.Errorf("not JSON: %v", err)
			}
			name := t.(string)
			key := prefix + name
			if seen[name] {
				return fmt.Errorf("%s: twice", key)
			}
			seen[name] = true
			v, err := dec.Token()
			if err != nil {
				return fmt.Errorf("not JSON: %v", err)
			}
			switch v := v.(type) {
			case string:
				out = append(out, leaf{key, v})
			case json.Delim:
				if v != '{' {
					return fmt.Errorf("%s: arrays aren't supported; use an object of keys", key)
				}
				if err := walk(key + "."); err != nil {
					return err
				}
			default:
				return fmt.Errorf("%s: a value is a string or an object of keys, not %v", key, v)
			}
		}
		_, err := dec.Token() // }
		return err
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("not JSON: more after the object")
	}
	return out, nil
}

// parse splits a text into literal parts and {{placeholders}}.
func parse(text string) ([]Part, error) {
	if strings.Contains(text, "$t(") {
		return nil, errors.New("i18next nesting ($t(...)) isn't supported")
	}
	var out []Part
	lastEnd := 0
	for _, m := range placeholder.FindAllStringSubmatchIndex(text, -1) {
		lit := text[lastEnd:m[0]]
		if strings.ContainsAny(lit, "{}") {
			return nil, fmt.Errorf("a brace that isn't part of a {{placeholder}}: %q", text)
		}
		if lit != "" {
			out = append(out, Part{Text: lit})
		}
		inner := strings.TrimSpace(text[m[2]:m[3]])
		switch {
		case strings.Contains(inner, ","):
			return nil, fmt.Errorf("{{%s}}: format hints aren't supported; format the value in code and pass a string", inner)
		case strings.HasPrefix(inner, "-"):
			return nil, fmt.Errorf("{{%s}}: unescaped placeholders aren't supported", inner)
		case !argName.MatchString(inner):
			return nil, fmt.Errorf("{{%s}}: a placeholder's name is letters, digits and _", inner)
		}
		out = append(out, Part{Arg: inner})
		lastEnd = m[1]
	}
	lit := text[lastEnd:]
	if strings.ContainsAny(lit, "{}") {
		return nil, fmt.Errorf("a brace that isn't part of a {{placeholder}}: %q", text)
	}
	if lit != "" {
		out = append(out, Part{Text: lit})
	}
	return out, nil
}

func kindOf(name string) Kind {
	if name == "count" {
		return Count
	}
	return Text
}

// argsOf lists an entry's placeholders in the order its main text (other, for a plural) first
// uses them, then any only other forms use. A plural's count comes last when no form shows it.
func (r *reader) argsOf(e *Entry) []Arg {
	main := "text"
	if e.Plural {
		main = "other"
	}
	var out []Arg
	seen := map[string]bool{}
	add := func(parts []Part) {
		for _, p := range parts {
			if p.Arg != "" && !seen[p.Arg] {
				seen[p.Arg] = true
				out = append(out, Arg{p.Arg, kindOf(p.Arg)})
			}
		}
	}
	add(e.Parsed[main])
	for _, f := range e.FormNames() {
		add(e.Parsed[f])
	}
	if e.Plural && !seen["count"] {
		out = append(out, Arg{"count", Count})
	}
	return out
}

func (r *reader) checkLocale(cat *Catalog, l *Locale) {
	base := cat.BaseLocale()
	var missing []string
	for _, k := range cat.Keys {
		if _, ok := l.Entries[k]; !ok {
			missing = append(missing, k)
		}
	}
	keys := make([]string, 0, len(l.Entries))
	for k := range l.Entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		e := l.Entries[k]
		src, ok := base.Entries[k]
		if !ok {
			r.fail(e.File, k, "not a key in %s", cat.Base)
			continue
		}
		if src.Plural != e.Plural {
			what := "a text"
			if src.Plural {
				what = "a plural"
			}
			r.fail(e.File, k, "%s in %s", what, cat.Base)
			continue
		}
		want := map[string]bool{}
		for _, a := range cat.Args[k] {
			want[a.Name] = true
		}
		has := map[string]bool{}
		for _, f := range e.FormNames() {
			for _, p := range e.Parsed[f] {
				if p.Arg == "" {
					continue
				}
				if !want[p.Arg] {
					r.fail(e.File, k, "{{%s}} isn't a placeholder of the %s text", p.Arg, cat.Base)
				}
				has[p.Arg] = true
			}
		}
		for _, a := range cat.Args[k] {
			// A plural may leave out its count ("one file"); any other dropped placeholder loses what it showed.
			if a.Kind != Count && !has[a.Name] {
				r.fail(e.File, k, "drops {{%s}}, which the %s text shows", a.Name, cat.Base)
			}
		}
		if e.Plural {
			if _, ok := e.Forms["other"]; !ok {
				r.fail(e.File, k, "a plural needs %s_other", last(k))
			}
		}
	}
	if len(missing) > 0 {
		more := ""
		if len(missing) > 3 {
			missing, more = missing[:3], ", …"
		}
		n := len(cat.Keys) - len(l.Entries)
		what := fmt.Sprintf("%d keys fall back", n)
		if n == 1 {
			what = "1 key falls back"
		}
		r.warn(r.rel(filepath.Join(r.dir, l.Tag)), "", "%s to %s (%s%s)", what, cat.Base, strings.Join(missing, ", "), more)
	}
}

// checkPluralForms warns when a plural lacks a form its language uses, or has one it never uses.
func (r *reader) checkPluralForms(l *Locale) {
	forms, known := PluralForms(l.Tag)
	if !known {
		return
	}
	need := map[string]bool{}
	for _, f := range forms {
		need[f] = true
	}
	keys := make([]string, 0, len(l.Entries))
	for k, e := range l.Entries {
		if e.Plural {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		e := l.Entries[k]
		var lacks, extra []string
		for _, f := range forms {
			if _, ok := e.Forms[f]; !ok {
				lacks = append(lacks, f)
			}
		}
		for _, f := range e.FormNames() {
			if !need[f] && f != "zero" { // i18next's _zero is for 0 in any language
				extra = append(extra, f)
			}
		}
		if len(lacks) > 0 {
			r.warn(e.File, k, "%s uses the plural forms %s; this lacks %s, so those numbers show %s_other", l.Tag, strings.Join(forms, ", "), strings.Join(lacks, ", "), last(k))
		}
		if len(extra) > 0 {
			r.warn(e.File, k, "%s has no %s plural form, so %s is never shown", l.Tag, strings.Join(extra, ", "), strings.Join(extra, ", "))
		}
	}
}

// readComments reads comments/<area>.json: {"dotted.key": "comment"}.
func (r *reader) readComments(cat *Catalog) {
	dir := filepath.Join(r.dir, commentsDir)
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".") {
			continue
		}
		file := r.rel(filepath.Join(dir, f.Name()))
		if !strings.HasSuffix(f.Name(), ".json") {
			r.fail(file, "", "comments/ holds only <area>.json files")
			continue
		}
		var m map[string]any
		data, _ := os.ReadFile(filepath.Join(dir, f.Name()))
		if err := json.Unmarshal(data, &m); err != nil {
			r.fail(file, "", "not a JSON object of \"key\": \"comment\": %v", err)
			continue
		}
		for k, v := range m {
			c, ok := v.(string)
			switch {
			case !ok || strings.TrimSpace(c) == "":
				r.fail(file, k, "a comment is text")
			case cat.BaseLocale().Entries[k] == nil:
				r.fail(file, k, "not a key in %s (a plural's comment goes on its key, without _one)", cat.Base)
			default:
				cat.Comments[k] = c
			}
		}
	}
}

// platformOnly warns about ios.* or android.* keys for a platform with no strings output.
func (r *reader) platformOnly(cat *Catalog) {
	s := r.cfg.Strings
	for prefix, configured := range map[string]bool{iosPrefix: s.IOS != nil, andPrefix: s.Android != nil} {
		if configured {
			continue
		}
		var keys []string
		for _, k := range cat.Keys {
			if strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		if len(keys) > 0 {
			platform := map[string]string{iosPrefix: "ios", andPrefix: "android"}[prefix]
			r.warn(r.rel(filepath.Join(r.dir, cat.Base)), "", "%d %s keys are ignored: tie.json has no strings.%s (%s)", len(keys), strings.TrimSuffix(prefix, "."), platform, keys[0])
		}
	}
}

// usageKeys are the Info.plist keys apps most often translate: the permission prompts.
var usageKeys = []string{
	"NSBluetoothAlwaysUsageDescription", "NSCalendarsUsageDescription", "NSCalendarsFullAccessUsageDescription",
	"NSCameraUsageDescription", "NSContactsUsageDescription", "NSFaceIDUsageDescription",
	"NSHealthShareUsageDescription", "NSHealthUpdateUsageDescription", "NSLocalNetworkUsageDescription",
	"NSLocationAlwaysAndWhenInUseUsageDescription", "NSLocationWhenInUseUsageDescription",
	"NSMicrophoneUsageDescription", "NSMotionUsageDescription", "NSPhotoLibraryAddUsageDescription",
	"NSPhotoLibraryUsageDescription", "NSRemindersUsageDescription", "NSSpeechRecognitionUsageDescription",
	"NSUserTrackingUsageDescription", "CFBundleDisplayName", "CFBundleName",
}

// infoPlistKey is the Info.plist key a friendlier name stands for (faceIdUsage:
// NSFaceIDUsageDescription), or "" when it isn't one tie knows.
func infoPlistKey(name string) string {
	n := strings.ToLower(name)
	for _, k := range usageKeys {
		l := strings.ToLower(k)
		if n == l || "ns"+n+"description" == l || "ns"+n == l || "cfbundle"+n == l {
			return k
		}
	}
	return ""
}
