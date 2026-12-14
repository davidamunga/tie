package main

import (
	"bytes"
	"fmt"
	"testing"
)

func TestPaintLine(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"✓ 15 generated files up to date\n", green + "✓" + reset + " 15 generated files up to date\n"},
		{"  ✓ ios/Notes/Version.xcconfig  created\n", "  " + green + "✓" + reset + " ios/Notes/Version.xcconfig  created\n"},
		{"✗ ios/Notes/Version.xcconfig  edited\n", red + "✗" + reset + " ios/Notes/Version.xcconfig  edited\n"},
		{"  ! strings/ found\n", "  " + yellow + "!" + reset + " strings/ found\n"},
		{"  → run tie sync versions\n", "  " + cyan + "→ run tie sync versions" + reset + "\n"},
		{"Wrote tie.json\n", "Wrote tie.json\n"},
		{"!important\n", "!important\n"},
		{"    \"notes\": [\n", "    \"notes\": [\n"},
	} {
		if got := paintLine(c.in); got != c.want {
			t.Errorf("paintLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// Lines that arrive in pieces are coloured once they are whole, and Flush writes the rest.
func TestMarkWriter(t *testing.T) {
	var out bytes.Buffer
	m := &markWriter{w: &out}
	fmt.Fprint(m, "  ✓ a")
	fmt.Fprint(m, "\n✗ b\nno newline")
	if want := "  " + green + "✓" + reset + " a\n" + red + "✗" + reset + " b\n"; out.String() != want {
		t.Fatalf("before Flush: %q", out.String())
	}
	m.Flush()
	if got := out.String(); got[len(got)-len("no newline"):] != "no newline" {
		t.Fatalf("after Flush: %q", got)
	}
}
