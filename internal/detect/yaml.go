package detect

import (
	"strings"
)

// ymap is a YAML mapping, keeping its keys' order.
type ymap struct {
	keys []string
	vals map[string]any // string or *ymap; lists are skipped
}

// get follows a path of keys; it returns nil when any is missing.
func (m *ymap) get(path ...string) any {
	var v any = m
	for _, k := range path {
		mm, ok := v.(*ymap)
		if !ok || mm == nil {
			return nil
		}
		v = mm.vals[k]
	}
	return v
}

// parseYAML reads the block-mapping subset of YAML that XcodeGen projects use for targets and
// settings: `key: value` and `key:` with an indented mapping below. Lists, anchors and flow
// collections are kept as plain strings or skipped. That's enough to find app targets and their
// bundle ids; it isn't a YAML parser.
func parseYAML(src string) *ymap {
	type frame struct {
		indent int
		m      *ymap
	}
	root := &ymap{vals: map[string]any{}}
	stack := []frame{{-1, root}}
	var pendingKey string
	pendingIndent := -1

	for _, raw := range strings.Split(src, "\n") {
		line := stripYAMLComment(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
			continue // list items: not needed
		}
		for len(stack) > 1 && indent <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}
		if pendingKey != "" {
			if indent > pendingIndent {
				child := &ymap{vals: map[string]any{}}
				parent := stack[len(stack)-1].m
				parent.vals[pendingKey] = child
				stack = append(stack, frame{pendingIndent, child})
			}
			pendingKey = ""
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key = unquoteYAML(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		top := stack[len(stack)-1].m
		if _, seen := top.vals[key]; !seen {
			top.keys = append(top.keys, key)
		}
		if value == "" {
			top.vals[key] = &ymap{vals: map[string]any{}}
			pendingKey, pendingIndent = key, indent
			continue
		}
		top.vals[key] = unquoteYAML(value)
	}
	return root
}

func stripYAMLComment(line string) string {
	inQuote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case inQuote != 0 && c == inQuote:
			inQuote = 0
		case inQuote == 0 && (c == '"' || c == '\''):
			inQuote = c
		case inQuote == 0 && c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			return line[:i]
		}
	}
	return line
}

func unquoteYAML(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
