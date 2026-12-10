package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"
)

// setupLog sends the internal packages' log lines to stderr when verbose is on, and drops them
// otherwise. The lines never reach stdout, so normal and --json output stay the same.
func setupLog(verbose, asJSON bool) {
	if !verbose && os.Getenv("TIE_DEBUG") == "" {
		slog.SetDefault(slog.New(slog.DiscardHandler))
		return
	}
	if asJSON {
		slog.SetDefault(slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: sawJSON})))
		return
	}
	slog.SetDefault(slog.New(&prettyHandler{w: stderr, color: wantColor(stderr), mu: &sync.Mutex{}, now: time.Now}))
}

// sawJSON gives the JSON lines saw's field names: "message" in place of slog's "msg", and the
// level in lowercase ("warn"). Then one jq filter reads the logs of both tools.
func sawJSON(groups []string, a slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return a
	}
	switch a.Key {
	case slog.MessageKey:
		a.Key = "message"
	case slog.LevelKey:
		a.Value = slog.StringValue(strings.ToLower(a.Value.String()))
	}
	return a
}

// wantColor reports whether w is a terminal that takes color: not redirected, NO_COLOR unset,
// and TERM not "dumb". /dev/null is a character device too, so it is excluded by name.
func wantColor(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

// labelWidth fits the longest label, "versions".
const labelWidth = 8

// indent lines up the later lines of a message with its first: the time, the level letter and
// the label, each followed by a space.
var indent = strings.Repeat(" ", len("15:04:05.000")+1+1+1+labelWidth+1)

const (
	reset  = "\x1b[0m"
	dim    = "\x1b[2m"
	cyan   = "\x1b[36m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	red    = "\x1b[31m"
)

// prettyHandler writes saw's line format: time, level letter, label, message, then the
// attributes. "15:04:05.000 W versions edited ios/Client/Version.xcconfig in_manifest=true ..."
// The "scope" attribute is the label, and a "path" attribute follows the message without its key.
type prettyHandler struct {
	w     io.Writer
	color bool
	mu    *sync.Mutex
	now   func() time.Time
	attrs []slog.Attr
}

func (h *prettyHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *prettyHandler) paint(color, s string) string {
	if !h.color || s == "" {
		return s
	}
	return color + s + reset
}

func (h *prettyHandler) Handle(_ context.Context, r slog.Record) error {
	scope, path := "tie", ""
	var rest []slog.Attr
	collect := func(a slog.Attr) bool {
		switch a.Key {
		case "scope":
			scope = a.Value.String()
		case "path":
			path = a.Value.String()
		default:
			rest = append(rest, a)
		}
		return true
	}
	for _, a := range h.attrs {
		collect(a)
	}
	r.Attrs(collect)

	letter, color := "D", dim
	switch {
	case r.Level >= slog.LevelError:
		letter, color = "E", red
	case r.Level >= slog.LevelWarn:
		letter, color = "W", yellow
	case r.Level >= slog.LevelInfo:
		letter, color = "I", green
	}
	t := r.Time
	if t.IsZero() {
		t = h.now()
	}
	if len(scope) > labelWidth {
		scope = scope[:labelWidth-1] + "~"
	}

	var b strings.Builder
	b.WriteString(h.paint(dim, t.Format("15:04:05.000")))
	fmt.Fprintf(&b, " %s %s ", h.paint(color, letter), h.paint(cyan, fmt.Sprintf("%-*s", labelWidth, scope)))
	msg := r.Message
	if path != "" {
		msg += " " + path
	}
	for i, line := range strings.Split(strings.TrimRight(msg, "\n"), "\n") {
		if i > 0 {
			b.WriteString("\n" + indent)
		}
		if r.Level >= slog.LevelWarn {
			line = h.paint(color, line)
		}
		b.WriteString(line)
	}
	var details []string
	for _, a := range rest {
		v := a.Value.Resolve().String()
		if v == "" || strings.ContainsAny(v, " \t\"=") {
			v = fmt.Sprintf("%q", v)
		}
		details = append(details, a.Key+"="+v)
	}
	if len(details) > 0 {
		b.WriteString("  " + h.paint(dim, strings.Join(details, " ")))
	}
	b.WriteByte('\n')

	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.w, b.String())
	return err
}

func (h *prettyHandler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.attrs = append(append([]slog.Attr{}, h.attrs...), as...)
	return &c
}

// Groups aren't used by tie's log lines, so a group's attributes are printed without its name.
func (h *prettyHandler) WithGroup(string) slog.Handler { return h }
