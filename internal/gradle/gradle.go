// Package gradle scans Gradle build files as text: enough to find blocks, build types and
// assignments, without running Gradle.
package gradle

import (
	"regexp"
	"sort"
	"strings"

	"github.com/davidamunga/tie/internal/config"
)

var (
	idSuffix  = regexp.MustCompile(`\bapplicationIdSuffix\s*(?:=\s*)?["']([^"']+)["']`)
	buildType = regexp.MustCompile(`(?:(?:getByName|create|register|maybeCreate|named)\s*\(\s*["'](\w+)["']\s*\)|\b(\w+))\s*\{`)
)

// Block returns the contents of the first `name { … }` in src.
func Block(src, name string) (string, bool) {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*\{`)
	loc := re.FindStringIndex(src)
	if loc == nil {
		return "", false
	}
	end := MatchBrace(src, loc[1]-1)
	if end < 0 {
		return "", false
	}
	return src[loc[1]:end], true
}

// MatchBrace returns the index of the brace closing the one at open, or -1.
func MatchBrace(src string, open int) int {
	depth := 0
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		case '"', '\'':
			i = skipString(src, i)
		}
	}
	return -1
}

func skipString(src string, i int) int {
	q := src[i]
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case q:
			return j
		}
	}
	return len(src)
}

// BuildTypes reads each `name { … }` directly inside a buildTypes block.
func BuildTypes(body string) map[string]config.Build {
	out := map[string]config.Build{}
	for i := 0; i < len(body); {
		loc := buildType.FindStringSubmatchIndex(body[i:])
		if loc == nil {
			break
		}
		name := ""
		if loc[2] >= 0 {
			name = body[i+loc[2] : i+loc[3]]
		} else {
			name = body[i+loc[4] : i+loc[5]]
		}
		open := i + loc[1] - 1
		end := MatchBrace(body, open)
		if end < 0 {
			break
		}
		if name != "all" && name != "configureEach" && name != "withType" {
			b := config.Build{}
			if m := idSuffix.FindStringSubmatch(body[open:end]); m != nil {
				b.IDSuffix = m[1]
			}
			out[name] = b
		}
		i = end + 1
	}
	return out
}

// StripComments removes // and /* */ comments from Gradle source, leaving strings and line
// numbers alone.
func StripComments(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		switch {
		case src[i] == '"' || src[i] == '\'':
			j := skipString(src, i)
			b.WriteString(src[i:min(j+1, len(src))])
			i = j
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			// Keep the comment's line breaks, so line numbers still match the file.
			b.WriteString(strings.Repeat("\n", strings.Count(src[i:i+2+end], "\n")))
			i += end + 3
		default:
			b.WriteByte(src[i])
		}
	}
	return b.String()
}

// Assignment is a property set in a build file, e.g. versionCode = 7.
type Assignment struct {
	Line int    // 1-based
	Expr string // what it's set to, as written
}

// Assignments finds where name is set in Gradle source (with comments stripped), in Kotlin
// (name = x) and Groovy (name x, name = x, setName(x)) forms.
func Assignments(src, name string) []Assignment {
	lead := `(?m)(?:^[ \t]*|[{;(][ \t]*)(?:[\w.]+\.)?`
	assign := regexp.MustCompile(lead + regexp.QuoteMeta(name) + `[ \t]*(?:=[ \t]*|[ \t]+)([^\n;}]+)`)
	setter := regexp.MustCompile(lead + `set` + strings.ToUpper(name[:1]) + regexp.QuoteMeta(name[1:]) + `\s*\(([^\n;}]*)\)`)
	var out []Assignment
	for _, re := range []*regexp.Regexp{assign, setter} {
		for _, m := range re.FindAllStringSubmatchIndex(src, -1) {
			expr := strings.TrimSpace(src[m[2]:m[3]])
			if expr == "" || strings.HasPrefix(expr, "{") {
				continue // a block, not an assignment
			}
			out = append(out, Assignment{Line: 1 + strings.Count(src[:m[2]], "\n"), Expr: expr})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}
