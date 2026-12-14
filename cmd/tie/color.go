package main

import (
	"bytes"
	"io"
	"strings"
)

// markWriter colours the marks at the start of tie's output lines, for a terminal: ✓ green,
// ✗ red, ! yellow, and a → fix line cyan. The text stays the same, so output that goes to a
// file or a pipe, which tie doesn't colour, reads the same.
type markWriter struct {
	w   io.Writer
	buf []byte
}

func (m *markWriter) Write(p []byte) (int, error) {
	m.buf = append(m.buf, p...)
	for {
		i := bytes.IndexByte(m.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := string(m.buf[:i+1])
		m.buf = m.buf[i+1:]
		if _, err := io.WriteString(m.w, paintLine(line)); err != nil {
			return len(p), err
		}
	}
}

// Flush writes what is left of a line without a newline.
func (m *markWriter) Flush() error {
	if len(m.buf) == 0 {
		return nil
	}
	_, err := io.WriteString(m.w, paintLine(string(m.buf)))
	m.buf = nil
	return err
}

// marks are the line starts that get a colour, and the colour.
var marks = []struct{ mark, color string }{
	{"✓ ", green},
	{"✗ ", red},
	{"! ", yellow},
	{"→ ", cyan},
}

// paintLine colours the mark at the start of line, after its indent. A → line is a fix, so all
// of it is coloured, to stand out from the problem above it.
func paintLine(line string) string {
	body := strings.TrimLeft(line, " ")
	indent := line[:len(line)-len(body)]
	for _, m := range marks {
		if !strings.HasPrefix(body, m.mark) {
			continue
		}
		if m.mark == "→ " {
			text := strings.TrimRight(body, "\n")
			return indent + m.color + text + reset + body[len(text):]
		}
		mark := strings.TrimSuffix(m.mark, " ")
		return indent + m.color + mark + reset + body[len(mark):]
	}
	return line
}
