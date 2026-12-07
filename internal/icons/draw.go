// Package icons writes every app icon size from one square source image, and the badged sets
// (DEBUG, BETA) that tell builds apart on a device.
package icons

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Load reads a PNG.
func Load(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: not a PNG: %v", path, err)
	}
	return img, nil
}

// Encode writes an image as a PNG, at the best compression, so the bytes depend only on the pixels
// and Go's encoder.
func Encode(img image.Image) []byte {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	enc.Encode(&b, img)
	return b.Bytes()
}

// Resize scales img to size×size with Catmull-Rom.
func Resize(img image.Image, size int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Over, nil)
	return dst
}

// Opaque reports whether every pixel is opaque.
func Opaque(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}

// Flatten draws img over white, so it has no transparency (the App Store refuses an icon with
// any).
func Flatten(img image.Image) *image.RGBA {
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Over)
	return dst
}

// Circle masks img to the circle that fills it, with an antialiased edge.
func Circle(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	r := float64(b.Dx()) / 2
	dst := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			d := math.Hypot(float64(x-b.Min.X)+0.5-r, float64(y-b.Min.Y)+0.5-r)
			cover := math.Max(0, math.Min(1, r-d+0.5))
			if cover == 0 {
				continue
			}
			c := img.RGBAAt(x, y)
			f := func(v uint8) uint8 { return uint8(math.Round(float64(v) * cover)) }
			dst.SetRGBA(x, y, color.RGBA{f(c.R), f(c.G), f(c.B), f(c.A)})
		}
	}
	return dst
}

// --- badges --------------------------------------------------------------------------------------

// ParseColor reads #RRGGBB.
func ParseColor(s string) (color.RGBA, error) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, fmt.Errorf("%q is not a colour: use #RRGGBB", s)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("%q is not a colour: use #RRGGBB", s)
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}, nil
}

func luminance(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// Contrast is the WCAG contrast ratio of two colours, 1 to 21.
func Contrast(a, b color.RGBA) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TextColor is white or black, whichever reads better on the band: white when it passes WCAG's
// 4.5:1, else black (one of the two always does).
func TextColor(band color.RGBA) color.RGBA {
	white := color.RGBA{0xff, 0xff, 0xff, 0xff}
	if Contrast(white, band) >= 4.5 {
		return white
	}
	return color.RGBA{0, 0, 0, 0xff}
}

// Badge is a label on a coloured band.
type Badge struct {
	Label string
	Color color.RGBA
}

// Geometry places a badge, as fractions of the image: the band's top and bottom, and the box the
// label must fit in.
type Geometry struct {
	BandTop, BandBottom float64
	TextLeft, TextRight float64
}

var (
	// Square is for a full-bleed square icon (iOS, Android's legacy icon, the Play Store icon).
	Square = Geometry{BandTop: 0.70, BandBottom: 0.88, TextLeft: 0.14, TextRight: 0.86}
	// Round is for Android's legacy round icon: the label fits the circle's chord.
	Round = Geometry{BandTop: 0.66, BandBottom: 0.82, TextLeft: 0.20, TextRight: 0.80}
	// Adaptive is for an adaptive icon's 108dp layer: the label stays inside the 66dp safe zone
	// that every launcher mask shows.
	Adaptive = Geometry{BandTop: 0.63, BandBottom: 0.76, TextLeft: 0.35, TextRight: 0.65}
)

var (
	fontOnce sync.Once
	boldFont *opentype.Font
)

func bold() *opentype.Font {
	fontOnce.Do(func() {
		f, err := opentype.Parse(gobold.TTF)
		if err != nil {
			panic(err)
		}
		boldFont = f
	})
	return boldFont
}

// Draw draws the badge onto img. With knockout, the band is opaque and the label transparent:
// for a monochrome layer, which the system tints as one colour.
func (b Badge) Draw(img *image.RGBA, g Geometry, knockout bool) {
	r := img.Bounds()
	w, h := float64(r.Dx()), float64(r.Dy())
	band := image.Rect(r.Min.X, r.Min.Y+int(math.Round(g.BandTop*h)), r.Max.X, r.Min.Y+int(math.Round(g.BandBottom*h)))
	bandColor := b.Color
	if knockout {
		bandColor = color.RGBA{0, 0, 0, 0xff}
	}
	draw.Draw(img, band, image.NewUniform(bandColor), image.Point{}, draw.Src)

	label := strings.ToUpper(b.Label)
	if label == "" {
		return
	}
	// The largest size whose text fits the box: 70% of the band's height, and the box's width.
	boxW := (g.TextRight - g.TextLeft) * w
	maxH := float64(band.Dy()) * 0.70
	size := maxH / 0.72 // Go Bold's cap height is about 0.72 em
	face := func(size float64) font.Face {
		f, _ := opentype.NewFace(bold(), &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
		return f
	}
	f := face(size)
	adv := float64(font.MeasureString(f, label)) / 64
	if adv > boxW {
		size *= boxW / adv
		f = face(size)
		adv = float64(font.MeasureString(f, label)) / 64
	}
	capH := size * 0.72
	x := float64(r.Min.X) + g.TextLeft*w + (boxW-adv)/2
	y := float64(band.Min.Y) + (float64(band.Dy())+capH)/2

	if knockout {
		// Draw the text into a mask, then clear those pixels.
		mask := image.NewAlpha(r)
		d := font.Drawer{Dst: mask, Src: image.Opaque, Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(y * 64)}}
		d.DrawString(label)
		for py := band.Min.Y; py < band.Max.Y; py++ {
			for px := band.Min.X; px < band.Max.X; px++ {
				a := mask.AlphaAt(px, py).A
				if a == 0 {
					continue
				}
				c := img.RGBAAt(px, py)
				keep := 255 - int(a)
				sc := func(v uint8) uint8 { return uint8(int(v) * keep / 255) }
				img.SetRGBA(px, py, color.RGBA{sc(c.R), sc(c.G), sc(c.B), sc(c.A)})
			}
		}
		return
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(TextColor(b.Color)), Face: f, Dot: fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(y * 64)}}
	d.DrawString(label)
}

// Badged returns a copy of img with the badge drawn on it.
func (b Badge) Badged(img *image.RGBA, g Geometry) *image.RGBA {
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	b.Draw(dst, g, false)
	return dst
}

// Layer is a transparent size×size image with only the badge: the extra layer over an adaptive
// icon's own foreground.
func (b Badge) Layer(size int, knockout bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	b.Draw(img, Adaptive, knockout)
	return img
}
