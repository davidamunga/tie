package l10n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	androidName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// Java and Kotlin keywords can't be an R field's name.
	javaKeywords = map[string]bool{}
)

func init() {
	for _, w := range strings.Fields("abstract assert boolean break byte case catch char class const continue default do double else enum extends final finally float for goto if implements import instanceof int interface long native new package private protected public return short static strictfp super switch synchronized this throw throws transient try void volatile while true false null") {
		javaKeywords[w] = true
	}
}

// ToIOS says whether a key goes to iOS's strings table (Info.plist keys go to their own).
func ToIOS(key string) bool {
	return !strings.HasPrefix(key, andPrefix) && !strings.HasPrefix(key, InfoPlistPrefix)
}

// ToAndroid says whether a key goes to Android.
func ToAndroid(key string) bool { return !strings.HasPrefix(key, iosPrefix) }

// DefaultAndroidName is a key's resource name: calls.room.title is calls_room_title, and an
// android.* key loses its prefix.
func DefaultAndroidName(key string) string {
	return strings.ReplaceAll(strings.TrimPrefix(key, andPrefix), ".", "_")
}

// DefaultIOSKey is a key's iOS key: the dotted key, without an ios. prefix.
func DefaultIOSKey(key string) string { return strings.TrimPrefix(key, iosPrefix) }

// names works out each key's platform name, from keys/<platform>.json or the default.
func (r *reader) names(cat *Catalog) {
	cat.AndroidNames, cat.IOSKeys = map[string]string{}, map[string]string{}
	andOver := r.readOverrides(cat, "android", ToAndroid)
	iosOver := r.readOverrides(cat, "ios", ToIOS)
	andTaken, iosTaken := map[string]string{}, map[string]string{}
	base := cat.BaseLocale()
	for _, k := range cat.Keys {
		file := base.Entries[k].File
		if ToAndroid(k) {
			name, over := andOver[k]
			if !over {
				name = DefaultAndroidName(k)
			}
			switch {
			case !androidName.MatchString(name) || javaKeywords[name]:
				fix := "rename the key"
				if over {
					fix = "change it in keys/android.json"
				}
				r.problems = append(r.problems, Problem{Severity: Fail, File: file, Key: k,
					Detail: "gives the Android resource name " + name + ", which Android rejects (letters, digits and _, not starting with a digit)",
					Fix:    fix + ", or set a name for it in keys/android.json"})
			case andTaken[name] != "":
				r.fail(file, k, "gives the Android resource name %s, like %s: rename one, or name it in keys/android.json", name, andTaken[name])
			default:
				andTaken[name] = k
				cat.AndroidNames[k] = name
			}
		}
		if ToIOS(k) {
			name, over := iosOver[k]
			if !over {
				name = DefaultIOSKey(k)
			}
			if iosTaken[name] != "" {
				r.fail(file, k, "gives the iOS key %q, like %s: rename one, or set it in keys/ios.json", name, iosTaken[name])
				continue
			}
			iosTaken[name] = k
			cat.IOSKeys[k] = name
		}
	}
}

// readOverrides reads keys/<platform>.json: {"dotted.key": "platform name"}.
func (r *reader) readOverrides(cat *Catalog, platform string, applies func(string) bool) map[string]string {
	path := filepath.Join(r.dir, keysDir, platform+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	file := r.rel(path)
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		r.fail(file, "", "not a JSON object of \"key\": \"name\": %v", err)
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		name, ok := v.(string)
		switch {
		case !ok || name == "":
			r.fail(file, k, "a name is a non-empty string")
		case cat.BaseLocale().Entries[k] == nil:
			r.fail(file, k, "not a key in %s", cat.Base)
		case !applies(k):
			r.fail(file, k, "this key doesn't go to %s", platform)
		default:
			out[k] = name
		}
	}
	return out
}

// cldr lists each language's cardinal plural forms (CLDR 44), for the languages apps are most
// often translated into. Other languages aren't checked.
var cldr = map[string][]string{}

func init() {
	for forms, langs := range map[string]string{
		"other":                       "ja zh ko th vi id ms my lo km yue jv su",
		"one other":                   "en de nl sv da nb no nn fi et el hu tr bg af sq az eu ka kk ky mn ne sw ta te ur uz ml mr gu kn hi bn fa am zu is gl fy lb",
		"one many other":              "fr es it pt ca",
		"one few many other":          "pl ru uk be lt cs sk",
		"one few other":               "hr sr bs ro",
		"one two few other":           "sl",
		"one two other":               "he",
		"zero one other":              "lv",
		"zero one two few many other": "ar cy",
		"one two few many other":      "ga",
	} {
		for _, l := range strings.Fields(langs) {
			cldr[l] = strings.Fields(forms)
		}
	}
}

// PluralForms are the plural forms a locale's language uses, and whether tie knows them.
func PluralForms(tag string) ([]string, bool) {
	lang, _, _ := strings.Cut(tag, "-")
	f, ok := cldr[lang]
	return f, ok
}
