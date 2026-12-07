package icons

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"golang.org/x/image/draw"
)

var red = color.RGBA{0xb4, 0x23, 0x18, 0xff}

func solid(size int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

// The set tie writes is the one Xcode writes, so opening the catalog in Xcode changes nothing.
func TestContentsJSON(t *testing.T) {
	want := `{
  "images" : [
    {
      "filename" : "icon-1024.png",
      "idiom" : "universal",
      "platform" : "ios",
      "size" : "1024x1024"
    },
    {
      "appearances" : [
        {
          "appearance" : "luminosity",
          "value" : "tinted"
        }
      ],
      "filename" : "icon-1024-tinted.png",
      "idiom" : "universal",
      "platform" : "ios",
      "size" : "1024x1024"
    }
  ],
  "info" : {
    "author" : "xcode",
    "version" : 1
  }
}
`
	if got := string(contentsJSON(false, true)); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestTextColor(t *testing.T) {
	if TextColor(red) != (color.RGBA{0xff, 0xff, 0xff, 0xff}) {
		t.Error("white text on red")
	}
	if TextColor(color.RGBA{0xfe, 0xc8, 0x4d, 0xff}) != (color.RGBA{0, 0, 0, 0xff}) {
		t.Error("black text on yellow")
	}
	// One of the two always reaches WCAG's 4.5:1, so no band colour is refused.
	for v := 0; v < 256; v += 5 {
		for _, c := range []color.RGBA{{uint8(v), uint8(v), uint8(v), 0xff}, {uint8(v), 0x80, uint8(255 - v), 0xff}} {
			if r := Contrast(TextColor(c), c); r < 4.5 {
				t.Errorf("%v: %.2f", c, r)
			}
		}
	}
}

// The label on an adaptive layer stays inside the 66dp circle every launcher mask shows.
func TestBadgeInSafeZone(t *testing.T) {
	b := Badge{Label: "internal", Color: red}
	layer := b.Layer(layerSize, false)
	r := 66.0 / 108 / 2 * layerSize
	text := 0
	for y := 0; y < layerSize; y++ {
		for x := 0; x < layerSize; x++ {
			c := layer.RGBAAt(x, y)
			if c.A == 0 || c == red {
				continue
			}
			text++
			if d := math.Hypot(float64(x)+0.5-layerSize/2, float64(y)+0.5-layerSize/2); d > r {
				t.Fatalf("label pixel (%d,%d) is %.0f from the centre, outside the safe zone's %.0f", x, y, d, r)
			}
		}
	}
	if text < 200 {
		t.Errorf("only %d label pixels", text)
	}

	// The monochrome layer is opaque where the band is and clear where the label is.
	mono := b.Layer(layerSize, true)
	y := int((Adaptive.BandTop + 0.01) * layerSize)
	if mono.RGBAAt(2, y).A != 0xff {
		t.Error("the monochrome band isn't opaque")
	}
	clear := 0
	for yy := int(Adaptive.BandTop * layerSize); yy < int(Adaptive.BandBottom*layerSize); yy++ {
		for x := 0; x < layerSize; x++ {
			if mono.RGBAAt(x, yy).A == 0 {
				clear++
			}
		}
	}
	if clear < 200 {
		t.Errorf("the label isn't cut out of the monochrome band (%d clear pixels)", clear)
	}
}

func TestCircle(t *testing.T) {
	c := Circle(solid(48, red))
	if c.RGBAAt(0, 0).A != 0 || c.RGBAAt(24, 24) != red || c.RGBAAt(24, 0).A == 0 {
		t.Error("not a circle")
	}
}

// --- sources and outputs --------------------------------------------------------------------------

type project struct {
	t    *testing.T
	root string
}

func newProject(t *testing.T) *project { return &project{t, t.TempDir()} }

func (p *project) file(rel, content string) {
	abs := filepath.Join(p.root, rel)
	os.MkdirAll(filepath.Dir(abs), 0o755)
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) png(rel string, img image.Image) { p.file(rel, string(Encode(img))) }

func (p *project) config(json string) *config.Config {
	p.file("tie.json", json)
	cfg, err := config.Load(filepath.Join(p.root, "tie.json"))
	if err != nil {
		p.t.Fatal(err)
	}
	return cfg
}

const androidConfig = `{"version": 1,
  "apps": {"notes": {"android": {"id": "com.example.notes", "path": "app", "buildTypes": {"debug": {"badge": "debug"}, "release": {}}}}},
  "icons": {"source": "icons", "badges": {"debug": {"label": "debug", "color": "#B42318"}}}}`

func paths(outs []gen.Output) []string {
	var out []string
	for _, o := range outs {
		out = append(out, o.Path)
	}
	sort.Strings(out)
	return out
}

func problemList(ps []Problem) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.String())
	}
	return strings.Join(out, "\n")
}

func TestReadProblems(t *testing.T) {
	p := newProject(t)
	cfg := p.config(`{"version": 1, "apps": {
	  "a": {"ios": {"id": "a", "path": "a", "assets": "a/Assets.xcassets"}},
	  "b": {"android": {"id": "b", "path": "b"}},
	  "c": {"android": {"id": "c", "path": "c"}},
	  "d": {"android": {"id": "d", "path": "d"}},
	  "e": {"ios": {"id": "e", "path": "e"}}},
	  "icons": {"source": "icons"}}`)
	p.png("icons/a.png", solid(600, red))                             // small for iOS: warns
	p.png("icons/b.png", solid(600, red))                             // fine for Android
	p.png("icons/c.png", image.NewRGBA(image.Rect(0, 0, 600, 500)))   // not square
	p.png("icons/d.png", solid(256, red))                             // too small
	p.png("icons/b/foreground.png", solid(432, red))                  // no background
	p.file("icons/b/notes.txt", "")                                   // ignored
	p.png("icons/e.png", image.NewRGBA(image.Rect(0, 0, 1024, 1024))) // transparent
	srcs, problems := Read(cfg)
	if srcs != nil {
		t.Error("Read returned sources despite failures")
	}
	got := problemList(problems)
	for _, want := range []string{
		"icons/a.png: is 600×600, so tie scales it up to 1024×1024",
		"icons/c.png: is 600×500; it must be square",
		"icons/d.png: is 256×256; it must be at least 512×512",
		"icons/b/background.png: missing",
		"icons/b/notes.txt: ignored",
		"icons/e.png: has transparent pixels",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "icons/b.png") {
		t.Errorf("warned about an Android-only icon of 600:\n%s", got)
	}
}

// An app that keeps its own adaptive icon (a vector foreground): on minSdk 26 tie writes only the
// badged layer over it and the Play Store icon.
func TestAndroidKeepsAdaptiveIcon(t *testing.T) {
	p := newProject(t)
	cfg := p.config(androidConfig)
	p.png("icons/notes.png", solid(1024, red))
	p.file("app/build.gradle.kts", "android {\n  defaultConfig {\n    minSdk = 26\n  }\n}\n")
	p.file("app/src/main/AndroidManifest.xml", `<manifest><application android:icon="@mipmap/ic_launcher" android:roundIcon="@mipmap/ic_launcher_round" /></manifest>`)
	adaptive := `<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@color/bg" />
    <foreground android:drawable="@drawable/fg" />
    <monochrome android:drawable="@drawable/mono" />
</adaptive-icon>`
	p.file("app/src/main/res/mipmap-anydpi-v26/ic_launcher.xml", adaptive)
	p.file("app/src/main/res/mipmap-anydpi-v26/ic_launcher_round.xml", adaptive)
	outs, problems := Plan(cfg)
	if outs == nil {
		t.Fatal(problemList(problems))
	}
	want := []string{
		"app/play-store-icon.png",
		"app/src/debug/res/drawable-nodpi/tie_badge.png",
		"app/src/debug/res/drawable-nodpi/tie_badge_monochrome.png",
		"app/src/debug/res/mipmap-anydpi-v26/ic_launcher.xml",
		"app/src/debug/res/mipmap-anydpi-v26/ic_launcher_round.xml",
	}
	if got := paths(outs); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s", strings.Join(got, "\n"))
	}
	for _, o := range outs {
		if o.Path == "app/src/debug/res/mipmap-anydpi-v26/ic_launcher.xml" {
			want := `<?xml version="1.0" encoding="utf-8"?>
` + Header + `
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@color/bg" />
    <foreground>
        <layer-list>
            <item android:drawable="@drawable/fg" />
            <item android:drawable="@drawable/tie_badge" />
        </layer-list>
    </foreground>
    <monochrome>
        <layer-list>
            <item android:drawable="@drawable/mono" />
            <item android:drawable="@drawable/tie_badge_monochrome" />
        </layer-list>
    </monochrome>
</adaptive-icon>
`
			if string(o.Data) != want {
				t.Errorf("ic_launcher.xml:\n%s", o.Data)
			}
		}
	}
}

// A layer drawn inline is wrapped as it is; the project's comments are left out.
func TestBadgedXMLInline(t *testing.T) {
	src := `<?xml version="1.0" encoding="utf-8"?>
<!-- The mark over a gradient. -->
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@drawable/bg" />
    <foreground>
        <inset android:drawable="@drawable/mark" android:inset="16dp" />
    </foreground>
</adaptive-icon>`
	got, mono := badgedXML(src)
	if mono || strings.Contains(got, "The mark") || !strings.Contains(got, `    <foreground>
        <layer-list>
            <item>
                <inset android:drawable="@drawable/mark" android:inset="16dp" />
            </item>
            <item android:drawable="@drawable/tie_badge" />
        </layer-list>
    </foreground>`) {
		t.Errorf("got:\n%s", got)
	}
}

// With foreground.png, tie writes the adaptive icon; on minSdk 21 it also writes the legacy PNGs,
// and refuses a WebP beside them.
func TestAndroidAdaptiveFromSource(t *testing.T) {
	p := newProject(t)
	cfg := p.config(androidConfig)
	p.png("icons/notes.png", solid(1024, red))
	p.png("icons/notes/foreground.png", solid(432, red))
	p.png("icons/notes/background.png", solid(432, red))
	p.file("app/build.gradle.kts", "android { defaultConfig { minSdk = 21 } }\n")
	p.file("app/src/main/AndroidManifest.xml", `<manifest><application android:icon="@mipmap/ic_launcher" /></manifest>`)
	p.file("app/src/main/res/mipmap-xxxhdpi/ic_launcher.webp", "x")
	outs, problems := Plan(cfg)
	if outs != nil || !strings.Contains(problemList(problems), "app/src/main/res/mipmap-xxxhdpi/ic_launcher.webp: is the same resource as tie's ic_launcher.png") {
		t.Fatalf("no clash:\n%s", problemList(problems))
	}
	srcs, _ := Read(cfg)
	outs, _ = Generate(cfg, srcs)
	if got := Replaced(cfg, outs); strings.Join(got, ",") != "app/src/main/res/mipmap-xxxhdpi/ic_launcher.webp" {
		t.Errorf("replaced: %v", got)
	}
	got := strings.Join(paths(outs), "\n")
	for _, want := range []string{
		"app/src/main/res/mipmap-anydpi-v26/ic_launcher.xml",
		"app/src/main/res/mipmap-mdpi/ic_launcher_foreground.png",
		"app/src/main/res/mipmap-xxxhdpi/ic_launcher_background.png",
		"app/src/main/res/mipmap-hdpi/ic_launcher.png",
		"app/src/debug/res/mipmap-hdpi/ic_launcher.png",
		"app/src/debug/res/mipmap-anydpi-v26/ic_launcher.xml",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in:\n%s", want, got)
		}
	}
	for _, o := range outs {
		if o.Path == "app/src/main/res/mipmap-xxhdpi/ic_launcher_foreground.png" {
			if c, _, err := image.DecodeConfig(bytes.NewReader(o.Data)); err != nil || c.Width != 324 {
				t.Errorf("xxhdpi foreground is %v, %v", c.Width, err)
			}
		}
	}
}

// iOS: the plain set, and one per badge in use, each with the variants the source has.
func TestIOS(t *testing.T) {
	p := newProject(t)
	cfg := p.config(`{"version": 1,
	  "apps": {"notes": {"ios": {"id": "n", "path": "Notes", "assets": "Notes/Assets.xcassets",
	    "configurations": {"Debug": {"badge": "debug"}, "Release": {}}}}},
	  "icons": {"source": "icons", "badges": {"debug": {"label": "debug", "color": "#B42318"}, "beta": {"label": "beta", "color": "#FEC84D"}}}}`)
	p.png("icons/notes.png", solid(1024, color.RGBA{0x2e, 0x5b, 0xba, 0xff}))
	p.png("icons/notes/dark.png", solid(1024, color.RGBA{0x10, 0x18, 0x28, 0xff}))
	outs, problems := Plan(cfg)
	if outs == nil {
		t.Fatal(problemList(problems))
	}
	want := []string{
		"Notes/Assets.xcassets/AppIcon-Debug.appiconset/Contents.json",
		"Notes/Assets.xcassets/AppIcon-Debug.appiconset/icon-1024-dark.png",
		"Notes/Assets.xcassets/AppIcon-Debug.appiconset/icon-1024.png",
		"Notes/Assets.xcassets/AppIcon.appiconset/Contents.json",
		"Notes/Assets.xcassets/AppIcon.appiconset/icon-1024-dark.png",
		"Notes/Assets.xcassets/AppIcon.appiconset/icon-1024.png",
	}
	if got := paths(outs); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s", strings.Join(got, "\n"))
	}
	// Drawing is the same every run.
	again, _ := Plan(cfg)
	for i := range outs {
		if !bytes.Equal(outs[i].Data, again[i].Data) {
			t.Errorf("%s differs between runs", outs[i].Path)
		}
	}
	if SetName("beta-2") != "AppIcon-Beta-2" {
		t.Error(SetName("beta-2"))
	}
}
