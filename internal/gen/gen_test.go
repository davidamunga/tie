package gen

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/davidamunga/tie/internal/manifest"
)

func statuses(changes []Change) map[string]Status {
	m := map[string]Status{}
	for _, c := range changes {
		m[c.Path] = c.Status
	}
	return m
}

func read(t *testing.T, root, p string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, p))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, root, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, p), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func text(p, s string) Output { return Output{Path: p, Data: []byte(s)} }

func run(t *testing.T, root string, m *manifest.Manifest, outs []Output, opt Options) map[string]Status {
	t.Helper()
	changes, err := Run(root, m, "versions", outs, opt)
	if err != nil {
		t.Fatal(err)
	}
	return statuses(changes)
}

func TestWriteThenCheck(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	outs := []Output{text("ios/Version.xcconfig", "A"), text("android/app/version.properties", "B")}

	got := run(t, root, m, outs, Options{})
	if got["ios/Version.xcconfig"] != Created || got["android/app/version.properties"] != Created {
		t.Fatalf("first write: %v", got)
	}
	if read(t, root, "ios/Version.xcconfig") != "A" {
		t.Fatal("content not written")
	}
	if e := m.Files["ios/Version.xcconfig"]; e.Owner != "versions" || e.Hash == "" {
		t.Fatalf("manifest entry = %+v", e)
	}

	got = run(t, root, m, outs, Options{Check: true})
	for p, s := range got {
		if s != Unchanged {
			t.Errorf("check after write: %s is %s", p, s)
		}
	}
}

func TestCheckFindsEveryKindOfDrift(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	run(t, root, m, []Output{text("a", "1"), text("b", "1"), text("c", "1"), text("gone", "1")}, Options{})

	write(t, root, "b", "edited by hand")
	os.Remove(filepath.Join(root, "c"))
	write(t, root, "foreign", "someone else's")

	// The sources changed: a is now 2; gone is no longer generated; d and foreign are new.
	outs := []Output{text("a", "2"), text("b", "1"), text("c", "1"), text("d", "1"), text("foreign", "tie's")}
	before := len(m.Files)
	changes, err := Run(root, m, "versions", outs, Options{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Status{"a": Stale, "b": Edited, "c": Missing, "d": Missing, "foreign": Foreign, "gone": Extra}
	got := statuses(changes)
	for p, s := range want {
		if got[p] != s {
			t.Errorf("%s: %s, want %s", p, got[p], s)
		}
	}
	for _, c := range changes {
		if !c.Failed() {
			t.Errorf("%s (%s) should fail the check", c.Path, c.Status)
		}
		if c.Fix == "" {
			t.Errorf("%s has no fix", c.Path)
		}
	}
	if read(t, root, "a") != "1" || len(m.Files) != before {
		t.Error("check must not write files or change the manifest")
	}
}

func TestWriteReplacesEditedAndDeletesUnused(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	run(t, root, m, []Output{text("a", "1"), text("res/values-fr/s.xml", "1"), text("kept", "1")}, Options{})
	write(t, root, "a", "edited")
	write(t, root, "kept", "edited")

	got := run(t, root, m, []Output{text("a", "2")}, Options{})
	if got["a"] != Overwritten {
		t.Errorf("a: %s", got["a"])
	}
	if got["res/values-fr/s.xml"] != Deleted {
		t.Errorf("unused file: %s", got["res/values-fr/s.xml"])
	}
	if _, err := os.Stat(filepath.Join(root, "res")); !os.IsNotExist(err) {
		t.Error("empty folders left behind after deleting")
	}
	if got["kept"] != Released || read(t, root, "kept") != "edited" {
		t.Errorf("an unused file edited by hand should be left alone: %s", got["kept"])
	}
	if _, ok := m.Files["kept"]; ok {
		t.Error("a released file should leave the manifest")
	}
}

func TestWriteRefusesForeignFiles(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	write(t, root, "res/values/strings.xml", "mine")
	_, err := Run(root, m, "strings", []Output{text("res/values/strings.xml", "tie's"), text("other", "x")}, Options{})
	if !errors.Is(err, ErrForeign) {
		t.Fatalf("err = %v, want ErrForeign", err)
	}
	if read(t, root, "res/values/strings.xml") != "mine" {
		t.Fatal("a foreign file was replaced")
	}
	if _, ok := m.Files["res/values/strings.xml"]; ok {
		t.Fatal("a foreign file was recorded as tie's")
	}

	if _, err := Run(root, m, "strings", []Output{text("res/values/strings.xml", "tie's")}, Options{Force: true}); err != nil {
		t.Fatal(err)
	}
	if read(t, root, "res/values/strings.xml") != "tie's" {
		t.Fatal("--force did not replace it")
	}
}

func TestIdenticalForeignFileIsAdopted(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	write(t, root, "a", "same")
	if got := run(t, root, m, []Output{text("a", "same")}, Options{}); got["a"] != Unchanged {
		t.Fatalf("a: %s", got["a"])
	}
	if _, ok := m.Files["a"]; !ok {
		t.Fatal("not recorded")
	}
}

func TestOwnersDoNotClash(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	run(t, root, m, []Output{text("a", "1")}, Options{})
	if _, err := Run(root, m, "strings", []Output{text("a", "1")}, Options{}); err == nil {
		t.Fatal("two commands writing one file should be an error")
	}
	// Another owner's run leaves versions' files alone.
	if _, err := Run(root, m, "strings", nil, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Files["a"]; !ok {
		t.Fatal("strings deleted a file versions owns")
	}
}

func TestBadPaths(t *testing.T) {
	for _, p := range []string{"", "/etc/x", "../x", "a/../../x", "a//b", `a\b`} {
		if _, err := Run(t.TempDir(), manifest.New(), "x", []Output{text(p, "")}, Options{}); err == nil {
			t.Errorf("%q: want an error", p)
		}
	}
}

func encodePNG(t *testing.T, img image.Image, level png.CompressionLevel) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: level}).Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPNGsCompareByPixels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.NRGBA{200, 10, 10, 255})
	fast := encodePNG(t, img, png.BestSpeed)
	small := encodePNG(t, img, png.BestCompression)
	if bytes.Equal(fast, small) {
		t.Skip("the encoder produced identical bytes; nothing to test")
	}

	root, m := t.TempDir(), manifest.New()
	if _, err := Run(root, m, "icons", []Output{{Path: "icon.png", Data: fast, Kind: PNG}}, Options{}); err != nil {
		t.Fatal(err)
	}
	changes, err := Run(root, m, "icons", []Output{{Path: "icon.png", Data: small, Kind: PNG}}, Options{Check: true})
	if err != nil {
		t.Fatal(err)
	}
	if changes[0].Status != Unchanged {
		t.Fatalf("same pixels, different bytes: %s", changes[0].Status)
	}

	img.Set(2, 2, color.NRGBA{0, 0, 0, 255})
	changed := encodePNG(t, img, png.BestSpeed)
	changes, _ = Run(root, m, "icons", []Output{{Path: "icon.png", Data: changed, Kind: PNG}}, Options{Check: true})
	if changes[0].Status != Stale {
		t.Fatalf("one pixel changed: %s", changes[0].Status)
	}

	if _, err := Hash(PNG, []byte("not a png")); err == nil {
		t.Fatal("want an error for a bad PNG")
	}
}

// A PNG drawn on another machine, a rounding step off in places, is the same file; a hand edit
// after that is still caught.
func TestPNGsDrawnElsewhereAreUnchanged(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	mine := encodePNG(t, img, png.BestCompression)
	img.Pix[0], img.Pix[5] = 202, 198 // within 2
	theirs := encodePNG(t, img, png.BestCompression)

	root, m := t.TempDir(), manifest.New()
	if _, err := Run(root, m, "icons", []Output{{Path: "icon.png", Data: theirs, Kind: PNG}}, Options{}); err != nil {
		t.Fatal(err)
	}
	changes, _ := Run(root, m, "icons", []Output{{Path: "icon.png", Data: mine, Kind: PNG}}, Options{})
	if changes[0].Status != Unchanged {
		t.Fatalf("write: %s", changes[0].Status)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "icon.png")); !bytes.Equal(got, theirs) {
		t.Fatal("the file was rewritten")
	}
	changes, _ = Run(root, m, "icons", []Output{{Path: "icon.png", Data: mine, Kind: PNG}}, Options{Check: true})
	if changes[0].Status != Unchanged {
		t.Fatalf("check: %s", changes[0].Status)
	}

	img.Pix[0] = 220 // a real change
	os.WriteFile(filepath.Join(root, "icon.png"), encodePNG(t, img, png.BestCompression), 0o644)
	changes, _ = Run(root, m, "icons", []Output{{Path: "icon.png", Data: mine, Kind: PNG}}, Options{Check: true})
	if changes[0].Status != Edited {
		t.Fatalf("edited: %s", changes[0].Status)
	}
}

func TestManifestSaveIsStable(t *testing.T) {
	root, m := t.TempDir(), manifest.New()
	run(t, root, m, []Output{text("a", "1")}, Options{})
	if err := m.Save(root, "0.0.1"); err != nil {
		t.Fatal(err)
	}
	first := read(t, root, manifest.Path)

	// A newer tie with nothing to change leaves the manifest as it was.
	m2, err := manifest.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	run(t, root, m2, []Output{text("a", "1")}, Options{})
	if err := m2.Save(root, "0.0.2"); err != nil {
		t.Fatal(err)
	}
	if read(t, root, manifest.Path) != first {
		t.Fatal("manifest changed with nothing generated differently")
	}
}
