package l10n

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Native is a string read from a platform's own file, converted to i18next text.
type Native struct {
	Platform string // ios or android
	Name     string // the resource name or iOS key, which call sites use
	Plural   bool
	// Texts holds each locale's text: "text", or the plural forms.
	Texts   map[string]map[string]string
	Comment string
}

// Skipped is a string import leaves where it is, and why.
type Skipped struct {
	Platform string `json:"platform"`
	Name     string `json:"name"`
	File     string `json:"file,omitempty"`
	Reason   string `json:"reason"`
}

var errSkip = errors.New("skip")

// --- Android -------------------------------------------------------------------------------------

var androidSpec = regexp.MustCompile(`%(?:(\d+)\$)?([-#+ 0,(]*\d*(?:\.\d+)?)?([a-zA-Z%])`)

// fromAndroidFormat converts an Android format string to i18next text. In a plural, the first
// integer placeholder is the count.
func fromAndroidFormat(s string, plural bool) (string, error) {
	if strings.ContainsAny(s, "{}") {
		return "", fmt.Errorf("has { or }, which tie reads as placeholders")
	}
	next, countSeen := 0, false
	var err error
	out := androidSpec.ReplaceAllStringFunc(s, func(m string) string {
		sm := androidSpec.FindStringSubmatch(m)
		if sm[3] == "%" && sm[1] == "" && sm[2] == "" {
			return "%"
		}
		if sm[2] != "" || !strings.Contains("sd", sm[3]) {
			err = fmt.Errorf("has the placeholder %s; tie writes only %%s and %%d", m)
			return m
		}
		n := next + 1
		if sm[1] != "" {
			n, _ = strconv.Atoi(sm[1])
		}
		next = n
		if sm[3] == "d" && plural && !countSeen {
			countSeen = true
			return "{{count}}"
		}
		return "{{arg" + strconv.Itoa(n) + "}}"
	})
	return out, err
}

// unescapeAndroid undoes strings.xml escaping in a value that XML decoding has read.
func unescapeAndroid(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	} else {
		s = regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i == len(s)-1 {
			b.WriteByte(c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'u':
			if i+4 < len(s) {
				if r, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					b.WriteRune(rune(r))
					i += 4
					continue
				}
			}
			b.WriteString(`\u`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// QualifierTag turns an Android values folder into a BCP 47 tag: values-pt-rBR is pt-BR, values
// is the base. ok is false for folders that aren't a locale (values-night).
func QualifierTag(dir, base string) (string, bool) {
	name := filepath.Base(dir)
	if name == "values" {
		return base, true
	}
	q := strings.TrimPrefix(name, "values-")
	if strings.HasPrefix(q, "b+") {
		return strings.ReplaceAll(q[2:], "+", "-"), true
	}
	parts := strings.Split(q, "-")
	if !regexp.MustCompile(`^[a-z]{2,3}$`).MatchString(parts[0]) {
		return "", false
	}
	switch {
	case len(parts) == 1:
		return parts[0], true
	case len(parts) == 2 && strings.HasPrefix(parts[1], "r") && len(parts[1]) == 3:
		return parts[0] + "-" + parts[1][1:], true
	}
	return "", false
}

type androidEntry struct {
	name, comment string
	plural        bool
	forms         map[string]string
}

// readAndroidFile reads a strings.xml: <string> and <plurals>; string-arrays, styled and
// untranslatable strings are skipped.
func readAndroidFile(path string) ([]androidEntry, []Skipped, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	var out []androidEntry
	var skipped []Skipped
	comment := ""
	skip := func(name, reason string) { skipped = append(skipped, Skipped{"android", name, path, reason}) }
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", path, err)
		}
		switch t := tok.(type) {
		case xml.Comment:
			comment = strings.TrimSpace(string(t))
		case xml.StartElement:
			attr := map[string]string{}
			for _, a := range t.Attr {
				attr[a.Name.Local] = a.Value
			}
			name := attr["name"]
			switch t.Name.Local {
			case "resources":
				continue
			case "string":
				inner, styled, err := innerText(dec)
				if err != nil {
					return nil, nil, err
				}
				switch {
				case attr["translatable"] == "false":
					skip(name, "translatable=\"false\": not text to translate")
				case styled:
					skip(name, "a styled (HTML) string")
				default:
					out = append(out, androidEntry{name: name, comment: comment, forms: map[string]string{"text": unescapeAndroid(inner)}})
				}
			case "plurals":
				e := androidEntry{name: name, comment: comment, plural: true, forms: map[string]string{}}
				styled := false
				for {
					tok, err := dec.Token()
					if err != nil {
						return nil, nil, fmt.Errorf("%s: %v", path, err)
					}
					if end, ok := tok.(xml.EndElement); ok && end.Name.Local == "plurals" {
						break
					}
					if st, ok := tok.(xml.StartElement); ok && st.Name.Local == "item" {
						q := ""
						for _, a := range st.Attr {
							if a.Name.Local == "quantity" {
								q = a.Value
							}
						}
						inner, s, err := innerText(dec)
						if err != nil {
							return nil, nil, err
						}
						styled = styled || s
						e.forms[q] = unescapeAndroid(inner)
					}
				}
				if styled {
					skip(name, "a styled (HTML) string")
				} else {
					out = append(out, e)
				}
			default:
				dec.Skip()
				if name != "" {
					skip(name, "a <"+t.Name.Local+">: tie writes strings and plurals only")
				}
			}
			comment = ""
		}
	}
	return out, skipped, nil
}

// innerText reads an element's text up to its end; styled is true when it has child elements.
func innerText(dec *xml.Decoder) (string, bool, error) {
	var b strings.Builder
	styled, depth := false, 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", false, err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.StartElement:
			styled = true
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return b.String(), styled, nil
}

// ReadAndroid reads a strings.xml and the files of the same name in its sibling values-*
// folders, one per locale.
func ReadAndroid(file, base string) ([]Native, []Skipped, error) {
	res := filepath.Dir(filepath.Dir(file))
	name := filepath.Base(file)
	dirs, err := os.ReadDir(res)
	if err != nil {
		return nil, nil, err
	}
	byName := map[string]*Native{}
	var order []string
	var skipped []Skipped
	baseDone := false
	tags := []string{}
	files := map[string]string{}
	for _, d := range dirs {
		tag, ok := QualifierTag(d.Name(), base)
		if !d.IsDir() || !strings.HasPrefix(d.Name(), "values") || !ok {
			continue
		}
		p := filepath.Join(res, d.Name(), name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		tags = append(tags, tag)
		files[tag] = p
	}
	// The base first, so other locales can be checked against it.
	sort.SliceStable(tags, func(i, j int) bool { return tags[i] == base && tags[j] != base })
	for _, tag := range tags {
		entries, sk, err := readAndroidFile(files[tag])
		if err != nil {
			return nil, nil, err
		}
		if tag == base {
			skipped = append(skipped, sk...)
			baseDone = true
		}
		for _, e := range entries {
			n, ok := byName[e.name]
			if !ok {
				if tag != base {
					continue // not in the base: tie needs every key in the base
				}
				n = &Native{Platform: "android", Name: e.name, Plural: e.plural, Texts: map[string]map[string]string{}, Comment: e.comment}
				byName[e.name] = n
				order = append(order, e.name)
			}
			forms := map[string]string{}
			for f, s := range e.forms {
				text, err := fromAndroidFormat(s, e.plural)
				if err != nil {
					if tag == base {
						skipped = append(skipped, Skipped{"android", e.name, files[tag], err.Error()})
						delete(byName, e.name)
					}
					forms = nil
					break
				}
				forms[f] = text
			}
			if forms != nil && byName[e.name] != nil {
				n.Texts[tag] = forms
			}
		}
	}
	if !baseDone {
		return nil, nil, fmt.Errorf("%s: no values/%s for the base locale", res, name)
	}
	var out []Native
	for _, name := range order {
		if n := byName[name]; n != nil {
			out = append(out, *n)
		}
	}
	return out, skipped, nil
}

// --- iOS -----------------------------------------------------------------------------------------

var iosSpec = regexp.MustCompile(`%(?:(\d+)\$)?([-#+ 0]*\d*(?:\.\d+)?)?(@|lld|llu|ld|lu|li|lli|d|i|u|%|[a-zA-Z])`)

// fromIOSFormat converts an iOS format string to i18next text. In a plural the integer is the
// count; elsewhere a number placeholder can't be imported, since tie writes them as strings.
func fromIOSFormat(s string, plural bool) (string, error) {
	if strings.ContainsAny(s, "{}") {
		return "", fmt.Errorf("has { or }, which tie reads as placeholders")
	}
	next := 0
	var err error
	out := iosSpec.ReplaceAllStringFunc(s, func(m string) string {
		sm := iosSpec.FindStringSubmatch(m)
		if sm[3] == "%" && sm[1] == "" && sm[2] == "" {
			return "%"
		}
		n := next + 1
		if sm[1] != "" {
			n, _ = strconv.Atoi(sm[1])
		}
		next = n
		switch {
		case sm[2] != "":
			err = fmt.Errorf("has the placeholder %s; tie writes only %%@ and a plural's count", m)
		case sm[3] == "@":
			return "{{arg" + strconv.Itoa(n) + "}}"
		case strings.ContainsAny(sm[3], "diu") && plural:
			return "{{count}}"
		case strings.ContainsAny(sm[3], "diu"):
			err = fmt.Errorf("has a number placeholder (%s): tie writes placeholders as strings, so its call sites would break", m)
		default:
			err = fmt.Errorf("has the placeholder %s; tie writes only %%@ and a plural's count", m)
		}
		return m
	})
	return out, err
}

type xcEntry struct {
	Comment         string                    `json:"comment"`
	ExtractionState string                    `json:"extractionState"`
	ShouldTranslate *bool                     `json:"shouldTranslate"`
	Localizations   map[string]xcLocalization `json:"localizations"`
}

type xcLocalization struct {
	StringUnit    *xcUnit                              `json:"stringUnit"`
	Variations    map[string]map[string]xcLocalization `json:"variations"`
	Substitutions json.RawMessage                      `json:"substitutions"`
}

type xcUnit struct {
	State string `json:"state"`
	Value string `json:"value"`
}

// ReadXCStrings reads a String Catalog. locale maps a catalog locale to a tag.
func ReadXCStrings(file, base string) ([]Native, []Skipped, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	var doc struct {
		SourceLanguage string             `json:"sourceLanguage"`
		Strings        map[string]xcEntry `json:"strings"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("%s: %v", file, err)
	}
	tag := func(loc string) string {
		if loc == doc.SourceLanguage {
			return base
		}
		return loc
	}
	keys := make([]string, 0, len(doc.Strings))
	for k := range doc.Strings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Native
	var skipped []Skipped
	for _, k := range keys {
		e := doc.Strings[k]
		skip := func(reason string) { skipped = append(skipped, Skipped{"ios", k, file, reason}) }
		if e.ShouldTranslate != nil && !*e.ShouldTranslate {
			skip("marked don't translate")
			continue
		}
		if e.ExtractionState == "stale" {
			skip("stale: no code uses it")
			continue
		}
		n := Native{Platform: "ios", Name: k, Texts: map[string]map[string]string{}, Comment: e.Comment}
		src, ok := e.Localizations[doc.SourceLanguage]
		if !ok {
			// A key with no source text uses the key itself, as Xcode does.
			src = xcLocalization{StringUnit: &xcUnit{Value: k}}
		}
		n.Plural = src.Variations["plural"] != nil
		locs := map[string]xcLocalization{doc.SourceLanguage: src}
		for l, v := range e.Localizations {
			locs[l] = v
		}
		failed := false
		for loc, v := range locs {
			forms, err := xcForms(v, n.Plural)
			if err != nil {
				if loc == doc.SourceLanguage {
					skip(err.Error())
					failed = true
					break
				}
				continue
			}
			n.Texts[tag(loc)] = forms
		}
		if !failed {
			out = append(out, n)
		}
	}
	return out, skipped, nil
}

func xcForms(v xcLocalization, plural bool) (map[string]string, error) {
	if len(v.Substitutions) > 0 {
		return nil, errors.New("uses substitutions, which tie doesn't write")
	}
	forms := map[string]string{}
	if plural {
		p := v.Variations["plural"]
		if p == nil || len(v.Variations) > 1 {
			return nil, errors.New("varies by device or another way tie doesn't write")
		}
		for f, fv := range p {
			if fv.StringUnit == nil {
				return nil, errors.New("a nested variation tie doesn't write")
			}
			s, err := fromIOSFormat(fv.StringUnit.Value, true)
			if err != nil {
				return nil, err
			}
			forms[f] = s
		}
		return forms, nil
	}
	if v.StringUnit == nil {
		return nil, errors.New("varies by device or another way tie doesn't write")
	}
	s, err := fromIOSFormat(v.StringUnit.Value, false)
	if err != nil {
		return nil, err
	}
	forms["text"] = s
	return forms, nil
}

var stringsLine = regexp.MustCompile(`(?s)"((?:[^"\\]|\\.)*)"\s*=\s*"((?:[^"\\]|\\.)*)"\s*;`)

// ReadLegacyStrings reads <table>.strings in every .lproj folder beside the one given.
// developmentRegion names the base locale's folder.
func ReadLegacyStrings(file, base, devRegion string) ([]Native, []Skipped, error) {
	parent := filepath.Dir(filepath.Dir(file))
	name := filepath.Base(file)
	dirs, err := os.ReadDir(parent)
	if err != nil {
		return nil, nil, err
	}
	byName := map[string]*Native{}
	var order []string
	var skipped []Skipped
	unq := strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\n`, "\n", `\t`, "\t")
	for _, d := range dirs {
		if !strings.HasSuffix(d.Name(), ".lproj") || d.Name() == "Base.lproj" && devRegion == "" {
			continue
		}
		loc := strings.TrimSuffix(d.Name(), ".lproj")
		tag := loc
		if loc == devRegion || loc == "Base" {
			tag = base
		}
		data, err := os.ReadFile(filepath.Join(parent, d.Name(), name))
		if err != nil {
			continue
		}
		text := string(data)
		if utf16 := strings.HasPrefix(text, "\xff\xfe") || strings.HasPrefix(text, "\xfe\xff"); utf16 {
			return nil, nil, fmt.Errorf("%s: UTF-16; save it as UTF-8 first", filepath.Join(parent, d.Name(), name))
		}
		for _, m := range stringsLine.FindAllStringSubmatch(text, -1) {
			key, value := unq.Replace(m[1]), unq.Replace(m[2])
			n, ok := byName[key]
			if !ok {
				n = &Native{Platform: "ios", Name: key, Texts: map[string]map[string]string{}}
				byName[key] = n
				order = append(order, key)
			}
			s, err := fromIOSFormat(value, false)
			if err != nil {
				if tag == base {
					skipped = append(skipped, Skipped{"ios", key, filepath.Join(parent, d.Name(), name), err.Error()})
					n.Texts = nil
				}
				continue
			}
			if n.Texts != nil {
				n.Texts[tag] = map[string]string{"text": s}
			}
		}
	}
	var out []Native
	for _, k := range order {
		if n := byName[k]; n.Texts != nil && n.Texts[base] != nil {
			out = append(out, *n)
		}
	}
	return out, skipped, nil
}

// --- planning --------------------------------------------------------------------------------------

// Match is one string both platforms have, by its base text.
type Match struct {
	Key     string `json:"key"`
	Android string `json:"android"`
	IOS     string `json:"ios"`
	Text    string `json:"text"`
}

// Planned is one source key import writes.
type Planned struct {
	Key     string
	Plural  bool
	Texts   map[string]map[string]string
	Comment string
	Android string // the native name, when it isn't the default
	IOS     string
}

// Report is strings/import-report.json.
type Report struct {
	Area        string    `json:"area"`
	Matches     []Match   `json:"matches"`
	AndroidOnly []string  `json:"androidOnly"`
	IOSOnly     []string  `json:"iosOnly"`
	Skipped     []Skipped `json:"skipped"`
	// IOSCallSites are the iOS keys whose code must now read the tie table.
	IOSCallSites []string `json:"iosCallSites"`
}

var camelWord = regexp.MustCompile(`[A-Za-z0-9]+`)

// camel makes a key part from a native name: room_title and "Room title" are roomTitle.
func camel(s string) string {
	words := camelWord.FindAllString(s, -1)
	var b strings.Builder
	for i, w := range words {
		if i == 0 {
			b.WriteString(strings.ToLower(w[:1]) + w[1:])
			continue
		}
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	out := b.String()
	if len(out) > 40 {
		out = out[:40]
	}
	if out == "" || unicode.IsDigit(rune(out[0])) {
		out = "s" + out
	}
	return out
}

var dottedKey = regexp.MustCompile(`^[a-z][A-Za-z0-9]*(\.[a-z][A-Za-z0-9]*)+$`)

// keyFor makes a source key for a native name, under prefix (the area, or ios.<area>).
func keyFor(prefix, area, native string, taken map[string]bool) string {
	part := camel(native)
	if dottedKey.MatchString(native) {
		part = strings.TrimPrefix(native, area+".")
	}
	key := prefix + "." + part
	for i := 2; taken[key] || taken[key+"_"]; i++ {
		key = prefix + "." + part + strconv.Itoa(i)
	}
	taken[key] = true
	return key
}

func baseText(n Native, base string) string {
	t := n.Texts[base]
	if !n.Plural {
		return t["text"]
	}
	return t["other"] + "\x00" + t["one"]
}

// PlanImport decides the source keys: with both platforms, strings with the same base text
// become one key and the rest platform-only keys; with one platform, every string is shared.
func PlanImport(area, base string, ios, android []Native, taken map[string]bool) ([]Planned, Report) {
	rep := Report{Area: area, Matches: []Match{}, AndroidOnly: []string{}, IOSOnly: []string{}, Skipped: []Skipped{}, IOSCallSites: []string{}}
	var out []Planned
	both := len(ios) > 0 && len(android) > 0
	usedIOS := map[int]bool{}
	byText := map[string][]int{}
	for i, n := range ios {
		byText[baseText(n, base)] = append(byText[baseText(n, base)], i)
	}
	add := func(prefix string, a, i *Native) {
		native := ""
		var texts map[string]map[string]string
		var plural bool
		comment := ""
		for _, n := range []*Native{i, a} { // Android's translations win over iOS's
			if n == nil {
				continue
			}
			native, plural = n.Name, n.Plural
			if texts == nil {
				texts = map[string]map[string]string{}
			}
			for t, f := range n.Texts {
				texts[t] = f
			}
			if n.Comment != "" {
				comment = n.Comment
			}
		}
		if a != nil {
			native = a.Name
		}
		key := keyFor(prefix, area, native, taken)
		p := Planned{Key: key, Plural: plural, Texts: texts, Comment: comment}
		if a != nil && DefaultAndroidName(key) != a.Name {
			p.Android = a.Name
		}
		if i != nil {
			if DefaultIOSKey(key) != i.Name {
				p.IOS = i.Name
			}
			rep.IOSCallSites = append(rep.IOSCallSites, i.Name)
		}
		out = append(out, p)
	}
	for ai := range android {
		a := &android[ai]
		var match *Native
		for _, ii := range byText[baseText(*a, base)] {
			if !usedIOS[ii] && ios[ii].Plural == a.Plural {
				usedIOS[ii] = true
				match = &ios[ii]
				break
			}
		}
		switch {
		case match != nil:
			add(area, a, match)
			last := out[len(out)-1]
			rep.Matches = append(rep.Matches, Match{Key: last.Key, Android: a.Name, IOS: match.Name, Text: baseText(*a, base)})
		case both:
			add("android."+area, a, nil)
			rep.AndroidOnly = append(rep.AndroidOnly, a.Name)
		default:
			add(area, a, nil)
		}
	}
	for ii := range ios {
		if usedIOS[ii] {
			continue
		}
		prefix := area
		if both {
			prefix = "ios." + area
			rep.IOSOnly = append(rep.IOSOnly, ios[ii].Name)
		}
		add(prefix, nil, &ios[ii])
	}
	for i := range rep.Matches {
		rep.Matches[i].Text = strings.ReplaceAll(rep.Matches[i].Text, "\x00", " / ")
	}
	return out, rep
}

// --- writing -------------------------------------------------------------------------------------

// fileArea is the area file a key goes in: ios.json for ios.*, android.json for android.*.
func fileArea(key, area string) string {
	switch {
	case strings.HasPrefix(key, iosPrefix):
		return "ios"
	case strings.HasPrefix(key, andPrefix):
		return "android"
	}
	return area
}

// WriteImport writes the planned keys into the source folder: each locale's area file, the
// comments and keys/*.json, merging with what's there. It writes nothing when a key is already
// in a file it would change.
func WriteImport(srcDir, area string, planned []Planned) ([]string, error) {
	type file struct {
		path   string
		leaves map[string]string
	}
	files := map[string]*file{}
	comments := map[string]map[string]string{}
	overrides := map[string]map[string]string{"android": {}, "ios": {}}
	get := func(p string) (*file, error) {
		if f, ok := files[p]; ok {
			return f, nil
		}
		f := &file{path: p, leaves: map[string]string{}}
		if data, err := os.ReadFile(p); err == nil {
			ls, err := readLeaves(data)
			if err != nil {
				return nil, fmt.Errorf("%s: %v", p, err)
			}
			for _, l := range ls {
				f.leaves[l.key] = l.text
			}
		}
		files[p] = f
		return f, nil
	}
	for _, p := range planned {
		fa := fileArea(p.Key, area)
		for tag, forms := range p.Texts {
			f, err := get(filepath.Join(srcDir, tag, fa+".json"))
			if err != nil {
				return nil, err
			}
			for form, text := range forms {
				leaf := p.Key
				if p.Plural {
					leaf += "_" + form
				}
				if _, ok := f.leaves[leaf]; ok {
					return nil, fmt.Errorf("%s already has %s: import another area, or remove it first", f.path, leaf)
				}
				f.leaves[leaf] = text
			}
		}
		if p.Comment != "" {
			if comments[fa] == nil {
				comments[fa] = map[string]string{}
			}
			comments[fa][p.Key] = p.Comment
		}
		if p.Android != "" {
			overrides["android"][p.Key] = p.Android
		}
		if p.IOS != "" {
			overrides["ios"][p.Key] = p.IOS
		}
	}

	type out struct {
		path string
		data []byte
	}
	var writes []out
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		tree := map[string]any{}
		keys := make([]string, 0, len(files[p].leaves))
		for k := range files[p].leaves {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := setLeaf(tree, strings.Split(k, "."), files[p].leaves[k]); err != nil {
				return nil, fmt.Errorf("%s: %v", p, err)
			}
		}
		writes = append(writes, out{p, marshal(tree)})
	}
	mergeFlat := func(p string, add map[string]string) error {
		if len(add) == 0 {
			return nil
		}
		m := map[string]any{}
		if data, err := os.ReadFile(p); err == nil {
			if err := json.Unmarshal(data, &m); err != nil {
				return fmt.Errorf("%s: %v", p, err)
			}
		}
		for k, v := range add {
			if prev, ok := m[k]; ok && prev != v {
				return fmt.Errorf("%s already has %s", p, k)
			}
			m[k] = v
		}
		writes = append(writes, out{p, marshal(m)})
		return nil
	}
	for fa, c := range comments {
		if err := mergeFlat(filepath.Join(srcDir, commentsDir, fa+".json"), c); err != nil {
			return nil, err
		}
	}
	for platform, o := range overrides {
		if err := mergeFlat(filepath.Join(srcDir, keysDir, platform+".json"), o); err != nil {
			return nil, err
		}
	}
	var written []string
	for _, w := range writes {
		if err := os.MkdirAll(filepath.Dir(w.path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(w.path, w.data, 0o644); err != nil {
			return nil, err
		}
		written = append(written, w.path)
	}
	sort.Strings(written)
	return written, nil
}

func setLeaf(tree map[string]any, path []string, text string) error {
	if len(path) == 1 {
		if _, ok := tree[path[0]]; ok {
			return fmt.Errorf("%s is both a text and a group of keys", path[0])
		}
		tree[path[0]] = text
		return nil
	}
	sub, ok := tree[path[0]].(map[string]any)
	if !ok {
		if _, isText := tree[path[0]]; isText {
			return fmt.Errorf("%s is both a text and a group of keys", path[0])
		}
		sub = map[string]any{}
		tree[path[0]] = sub
	}
	return setLeaf(sub, path[1:], text)
}

func marshal(v any) []byte {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return []byte(b.String())
}

// RemoveAndroid deletes the named <string> and <plurals> from a hand-written strings.xml and the
// files of the same name in its sibling values-* folders, now that tie writes them.
func RemoveAndroid(file string, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	res := filepath.Dir(filepath.Dir(file))
	matches, _ := filepath.Glob(filepath.Join(res, "values*", filepath.Base(file)))
	var changed []string
	for _, f := range matches {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		s := string(data)
		for _, n := range names {
			q := regexp.QuoteMeta(n)
			// The element, and a comment on the line above it, which describes it.
			re := regexp.MustCompile(`(?s)(?:\n[ \t]*<!--(?:[^-]|-[^-])*-->)?\n?[ \t]*<(string|plurals)\s+name="` + q + `"[^>]*?(?:/>|>.*?</(?:string|plurals)>)`)
			s = re.ReplaceAllString(s, "")
		}
		if s != string(data) {
			if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
				return nil, err
			}
			changed = append(changed, f)
		}
	}
	return changed, nil
}
