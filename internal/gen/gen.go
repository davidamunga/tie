// Package gen writes, or checks, the files a tie command generates. Every command builds its
// outputs in memory and hands them here, so writing and `tie check` share one code path.
package gen

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/davidamunga/tie/internal/manifest"
)

type Kind int

const (
	// Text files are compared byte for byte.
	Text Kind = iota
	// PNG files are compared by their pixels, so a change in Go's PNG encoder doesn't fail check.
	PNG
)

// Output is one generated file.
type Output struct {
	Path string // relative to tie.json, with forward slashes
	Data []byte
	Kind Kind
}

type Status string

const (
	Unchanged   Status = "unchanged"
	Created     Status = "created"
	Updated     Status = "updated"
	Overwritten Status = "overwritten" // updated, though it had been edited by hand
	Deleted     Status = "deleted"     // no longer generated
	Released    Status = "released"    // no longer generated, but edited by hand, so left in place

	// Check-only statuses: each fails `tie check`.
	Missing Status = "missing"
	Stale   Status = "stale"   // the sources changed since it was written
	Edited  Status = "edited"  // changed by hand since tie wrote it
	Foreign Status = "foreign" // exists, but tie didn't write it
	Extra   Status = "extra"   // tie wrote it, but no longer generates it
	// Overridden is a project setting that overrides what tie generates, so builds ignore it.
	Overridden Status = "overridden"
)

// Change is what happened, or in check mode what would happen, to one file.
type Change struct {
	Path   string `json:"path"`
	Status Status `json:"status"`
	Owner  string `json:"owner"`
	Detail string `json:"detail,omitempty"`
	Fix    string `json:"fix,omitempty"`
}

// Failed says whether a check found this file out of date.
func (c Change) Failed() bool {
	switch c.Status {
	case Missing, Stale, Edited, Foreign, Extra, Overridden:
		return true
	}
	return false
}

// level is how much a --verbose line about this change matters: a warning when it fails
// tie check or touched a file someone edited, info when tie wrote or deleted the file, and debug
// when nothing happened.
func (c Change) level() slog.Level {
	switch {
	case c.Failed(), c.Status == Foreign, c.Status == Overwritten, c.Status == Released:
		return slog.LevelWarn
	case c.Status == Unchanged:
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

type Options struct {
	// Check compares without writing anything, the manifest included.
	Check bool
	// Force replaces files that exist but that tie didn't write.
	Force bool
}

// ErrForeign is returned when writing would replace a file tie didn't write.
var ErrForeign = errors.New("tie didn't write these files, so it won't replace them")

// Run writes (or checks) owner's outputs under root and records them in m. Files that owner
// wrote before but no longer generates are deleted, unless they were edited by hand.
func Run(root string, m *manifest.Manifest, owner string, outs []Output, opt Options) ([]Change, error) {
	fix := "run tie sync " + owner
	var changes []Change
	seen := map[string]bool{}
	var foreign []string

	for _, o := range outs {
		if err := checkPath(o.Path); err != nil {
			return nil, err
		}
		if seen[o.Path] {
			return nil, fmt.Errorf("tie sync %s writes %s twice", owner, o.Path)
		}
		seen[o.Path] = true
		entry, inManifest := m.Files[o.Path]
		if inManifest && entry.Owner != owner {
			return nil, fmt.Errorf("%s is written by both tie sync %s and tie sync %s: give them different paths in tie.json", o.Path, entry.Owner, owner)
		}
		want, err := Hash(o.Kind, o.Data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", o.Path, err)
		}

		abs := filepath.Join(root, filepath.FromSlash(o.Path))
		current, err := os.ReadFile(abs)
		exists := err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		var have string
		if exists {
			have, _ = Hash(o.Kind, current) // an undecodable PNG hashes as "", so it differs
		}

		if exists && have != want && o.Kind == PNG && Near(current, o.Data) {
			// The same image drawn on another machine (see Near): the file stays as it is.
			slog.Debug("same image within rounding, kept", "scope", owner, "path", o.Path, "reason", "pixels differ by at most 2 of 255")
			want = have
		}

		c := Change{Path: o.Path, Owner: owner}
		switch {
		case exists && have == want:
			c.Status = Unchanged
		case exists && !inManifest && !opt.Force:
			c.Status, c.Detail = Foreign, "exists, and tie didn't write it"
			c.Fix = fmt.Sprintf("move it out of the way, or run tie sync %s --force to replace it", owner)
			foreign = append(foreign, o.Path)
		case opt.Check && !exists:
			c.Status, c.Fix = Missing, fix
		case opt.Check && inManifest && have != entry.Hash:
			c.Status, c.Detail, c.Fix = Edited, "changed by hand since tie wrote it; edit the sources instead", fix
		case opt.Check:
			c.Status, c.Detail, c.Fix = Stale, "the sources changed since it was written", fix
		default:
			if err := writeFile(abs, o.Data); err != nil {
				return nil, err
			}
			switch {
			case !exists:
				c.Status = Created
			case inManifest && have != entry.Hash:
				c.Status, c.Detail = Overwritten, "it had been edited by hand"
			default:
				c.Status = Updated
			}
		}
		if !opt.Check && c.Status != Foreign {
			m.Files[o.Path] = manifest.Entry{Owner: owner, Hash: want}
		}
		slog.Log(context.Background(), c.level(), string(c.Status), "scope", owner, "path", o.Path,
			"exists", exists, "in_manifest", inManifest, "matches_sources", exists && have == want,
			"edited_by_hand", exists && inManifest && have != entry.Hash)
		changes = append(changes, c)
	}

	// Files owner wrote before and no longer generates.
	for _, p := range m.Owned(owner) {
		if seen[p] {
			continue
		}
		entry := m.Files[p]
		abs := filepath.Join(root, filepath.FromSlash(p))
		c := Change{Path: p, Owner: owner}
		current, err := os.ReadFile(abs)
		exists := err == nil
		var have string
		if exists {
			kind := Text
			if strings.EqualFold(path.Ext(p), ".png") {
				kind = PNG
			}
			have, _ = Hash(kind, current)
		}
		switch {
		case opt.Check:
			c.Status, c.Detail, c.Fix = Extra, "no longer generated", fix+" to delete it"
		case !exists:
			c.Status = Deleted
		case have != entry.Hash:
			c.Status, c.Detail = Released, "no longer generated, but edited by hand, so left in place: delete it or keep it as your own"
		default:
			if err := os.Remove(abs); err != nil {
				return nil, err
			}
			removeEmptyDirs(root, filepath.Dir(abs))
			c.Status = Deleted
		}
		if !opt.Check {
			delete(m.Files, p)
		}
		slog.Log(context.Background(), c.level(), string(c.Status), "scope", owner, "path", p,
			"reason", "no longer generated", "exists", exists, "edited_by_hand", exists && have != entry.Hash)
		changes = append(changes, c)
	}

	slices.SortFunc(changes, func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
	if len(foreign) > 0 && !opt.Check {
		return changes, fmt.Errorf("%w: %s", ErrForeign, strings.Join(foreign, ", "))
	}
	return changes, nil
}

// checkPath keeps outputs inside the repo, since tie may later delete them.
func checkPath(p string) error {
	if p == "" || path.IsAbs(p) || filepath.IsAbs(p) || strings.Contains(p, `\`) {
		return fmt.Errorf("output path %q must be relative, with forward slashes", p)
	}
	if clean := path.Clean(p); clean != p || clean == ".." || strings.HasPrefix(clean, "../") {
		return fmt.Errorf("output path %q must be clean and inside the repo", p)
	}
	return nil
}

// Hash identifies content: the bytes of a text file, the size and pixels of a PNG.
func Hash(kind Kind, data []byte) (string, error) {
	h := sha256.New()
	switch kind {
	case PNG:
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return "", fmt.Errorf("not a PNG: %w", err)
		}
		b := img.Bounds()
		nrgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(nrgba, nrgba.Bounds(), img, b.Min, draw.Src)
		h.Write([]byte("png\x00"))
		binary.Write(h, binary.BigEndian, [2]uint32{uint32(b.Dx()), uint32(b.Dy())})
		h.Write(nrgba.Pix)
	default:
		h.Write(data)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// Near reports whether two PNGs have the same size and differ by at most 2 (of 255) in any
// channel. Go may fuse a multiply and an add into one instruction on arm64 and not on amd64, so
// the same resize can round a pixel differently on a Mac and on a Linux CI machine. Near keeps
// that from failing tie check; a real change moves pixels much further.
func Near(a, b []byte) bool {
	ia, err1 := png.Decode(bytes.NewReader(a))
	ib, err2 := png.Decode(bytes.NewReader(b))
	if err1 != nil || err2 != nil || ia.Bounds().Size() != ib.Bounds().Size() {
		return false
	}
	ra, rb := ia.Bounds(), ib.Bounds()
	for y := 0; y < ra.Dy(); y++ {
		for x := 0; x < ra.Dx(); x++ {
			r1, g1, b1, a1 := ia.At(ra.Min.X+x, ra.Min.Y+y).RGBA()
			r2, g2, b2, a2 := ib.At(rb.Min.X+x, rb.Min.Y+y).RGBA()
			for _, d := range [4][2]uint32{{r1, r2}, {g1, g2}, {b1, b2}, {a1, a2}} {
				p, q := int(d[0]>>8), int(d[1]>>8)
				if p-q > 2 || q-p > 2 {
					return false
				}
			}
		}
	}
	return true
}

// writeFile replaces path atomically, so an interrupted run never leaves half a file.
func writeFile(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".tie-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// removeEmptyDirs removes dir and its parents while they are empty, stopping at root.
func removeEmptyDirs(root, dir string) {
	for dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)) {
		if err := os.Remove(dir); err != nil { // fails when not empty
			return
		}
		dir = filepath.Dir(dir)
	}
}
