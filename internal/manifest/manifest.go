// Package manifest reads and writes .tie/manifest.json: every file tie generated, which command
// owns it, and a hash of what tie wrote. It is how `tie check` tells a stale file (the source
// changed) from one edited by hand, since some outputs (JSON, .xcstrings) can't carry a comment.
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
)

// Path is the manifest's place, relative to tie.json.
const Path = ".tie/manifest.json"

const formatVersion = 1

type Manifest struct {
	Version int `json:"version"`
	// Tie is the tie release that last wrote the manifest.
	Tie   string           `json:"tie"`
	Files map[string]Entry `json:"files"`
}

type Entry struct {
	// Owner is the command that writes the file, e.g. "strings"; `tie <owner>` regenerates it.
	Owner string `json:"owner"`
	// Hash is gen.Hash of the content tie wrote: of the bytes for text, of the pixels for PNGs.
	Hash string `json:"hash"`
}

func New() *Manifest { return &Manifest{Version: formatVersion, Files: map[string]Entry{}} }

// Load reads the manifest under root. A missing manifest is an empty one: nothing generated yet.
func Load(root string) (*Manifest, error) {
	p := filepath.Join(root, filepath.FromSlash(Path))
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	m := New()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("%s: %w (it is tie's own file: restore it from git, or delete it and run every tie command)", Path, err)
	}
	if m.Version > formatVersion {
		return nil, fmt.Errorf("%s was written by a newer tie (%s): upgrade tie", Path, m.Tie)
	}
	if m.Files == nil {
		m.Files = map[string]Entry{}
	}
	return m, nil
}

// Save writes the manifest under root, in a stable order so it diffs cleanly. When no file
// changed it writes nothing, so upgrading tie alone doesn't change the repo.
func (m *Manifest) Save(root, tieVersion string) error {
	if old, err := Load(root); err == nil && maps.Equal(old.Files, m.Files) {
		if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(Path))); statErr == nil {
			return nil
		}
	}
	m.Version, m.Tie = formatVersion, tieVersion
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	p := filepath.Join(root, filepath.FromSlash(Path))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, buf.Bytes(), 0o644)
}

// Owned lists the files owner wrote.
func (m *Manifest) Owned(owner string) []string {
	var paths []string
	for p, e := range m.Files {
		if e.Owner == owner {
			paths = append(paths, p)
		}
	}
	return paths
}
