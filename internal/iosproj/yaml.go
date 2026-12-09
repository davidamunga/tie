package iosproj

import (
	"strings"
)

// ymap is a YAML mapping, keeping its keys' order.
type ymap struct {
	keys []string
	vals map[string]any // string, *ymap, or []string for a list of plain values
}

// list reads a value as a list: a block list of plain values, or a flow list like [A, B].
func list(v any) []string {
	switch v := v.(type) {
	case []string:
		return v
	case string:
		if strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
			var out []string
			for _, item := range strings.Split(v[1:len(v)-1], ",") {
				if item = unquoteYAML(strings.TrimSpace(item)); item != "" {
					out = append(out, item)
				}
			}
			return out
		}
		if v != "" {
			return []string{v}
		}
	}
	return nil
}

// merge returns base with over laid on top, key by key, the way XcodeGen applies a target
// template: mappings merge, and over's other values replace base's.
func merge(base, over *ymap) *ymap {
	out := &ymap{vals: map[string]any{}}
	for _, m := range []*ymap{base, over} {
		if m == nil {
			continue
		}
		for _, k := range m.keys {
			v := m.vals[k]
			if prev, ok := out.vals[k]; ok {
				pm, ok1 := prev.(*ymap)
				vm, ok2 := v.(*ymap)
				if ok1 && ok2 {
					out.vals[k] = merge(pm, vm)
					continue
				}
			} else {
				out.keys = append(out.keys, k)
			}
			out.vals[k] = v
		}
	}
	return out
}

// replaceAll returns m with old replaced by new in every string value.
func (m *ymap) replaceAll(old, new string) *ymap {
	if m == nil {
		return nil
	}
	out := &ymap{keys: m.keys, vals: map[string]any{}}
	for k, v := range m.vals {
		switch v := v.(type) {
		case string:
			out.vals[k] = strings.ReplaceAll(v, old, new)
		case *ymap:
			out.vals[k] = v.replaceAll(old, new)
		default:
			out.vals[k] = v
		}
	}
	return out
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
// settings: `key: value` and `key:` with an indented mapping below. A list of plain values is
// kept as a []string, and a one-line flow mapping of plain values as a mapping; lists of
// mappings, anchors and other flow collections are kept as plain strings or skipped. That's enough to find app targets and their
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
	var listIn *ymap // the mapping whose listKey is the list being read
	var listKey string

	for _, raw := range strings.Split(src, "\n") {
		line := stripYAMLComment(raw)
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "---" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
			item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
			if pendingKey != "" && indent >= pendingIndent {
				for len(stack) > 1 && pendingIndent < stack[len(stack)-1].indent {
					stack = stack[:len(stack)-1]
				}
				listIn, listKey, pendingKey = stack[len(stack)-1].m, pendingKey, ""
				listIn.vals[listKey] = []string{}
			}
			if listIn != nil {
				if items, ok := listIn.vals[listKey].([]string); ok {
					if _, _, isMap := strings.Cut(item, ": "); isMap || strings.HasSuffix(item, ":") || item == "" {
						delete(listIn.vals, listKey) // a list of mappings: not needed
						listIn = nil
					} else {
						listIn.vals[listKey] = append(items, unquoteYAML(item))
					}
				}
			}
			continue
		}
		listIn = nil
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
		if m := flowMap(value); m != nil {
			top.vals[key] = m
			continue
		}
		top.vals[key] = unquoteYAML(value)
	}
	return root
}

// flowMap reads a one-line flow mapping of plain values, {Debug: a.xcconfig, Release: b.xcconfig},
// or returns nil for anything else (nested collections stay plain strings).
func flowMap(v string) *ymap {
	if !strings.HasPrefix(v, "{") || !strings.HasSuffix(v, "}") || strings.ContainsAny(v[1:len(v)-1], "{}[]") {
		return nil
	}
	m := &ymap{vals: map[string]any{}}
	for _, item := range strings.Split(v[1:len(v)-1], ",") {
		k, val, ok := strings.Cut(item, ":")
		if !ok {
			if strings.TrimSpace(item) == "" {
				continue
			}
			return nil
		}
		k = unquoteYAML(strings.TrimSpace(k))
		if _, seen := m.vals[k]; !seen {
			m.keys = append(m.keys, k)
		}
		m.vals[k] = unquoteYAML(strings.TrimSpace(val))
	}
	return m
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
