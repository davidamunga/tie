package icons

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
	"github.com/davidamunga/tie/internal/gradle"
)

type Severity int

const (
	Fail Severity = iota
	Warn
)

func (s Severity) MarshalText() ([]byte, error) {
	return []byte(map[Severity]string{Fail: "fail", Warn: "warn"}[s]), nil
}

// Problem is something wrong with the icon sources or with how a project uses tie's icons.
type Problem struct {
	App      string   `json:"app,omitempty"`
	Platform string   `json:"platform,omitempty"`
	Severity Severity `json:"severity"`
	// InCheck problems fail tie check too: a project setting that keeps tie's icons from being used.
	InCheck bool   `json:"inCheck,omitempty"`
	File    string `json:"file,omitempty"` // relative to tie.json
	Detail  string `json:"detail"`
	Fix     string `json:"fix,omitempty"`
	// Clash marks a project file that is the same resource as one of tie's: import removes those.
	Clash bool `json:"-"`
}

func (p Problem) String() string {
	if p.File == "" {
		return p.Detail
	}
	return p.File + ": " + p.Detail
}

// Sizes, in pixels.
const (
	iconSize  = 1024 // iOS's single-size icon, and the size everything is drawn at
	layerSize = 432  // an adaptive icon's 108dp layer at xxxhdpi
	minSize   = 512
	playSize  = 512
)

// densities are Android's launcher-icon buckets: a legacy icon is 48dp, an adaptive layer 108dp.
var densities = []struct {
	name  string
	scale float64
}{{"mdpi", 1}, {"hdpi", 1.5}, {"xhdpi", 2}, {"xxhdpi", 3}, {"xxxhdpi", 4}}

// Layers are the optional images in icons/<app>/, and the smallest size each should be.
var Layers = map[string]int{
	"foreground.png": layerSize, "background.png": layerSize, "monochrome.png": layerSize, // Android's adaptive icon
	"dark.png": iconSize, "tinted.png": iconSize, // iOS 18's appearances
}

// Source is one app's icon images, at the sizes tie draws from.
type Source struct {
	Icon                               *image.RGBA // 1024
	Foreground, Background, Monochrome *image.RGBA // 432, or nil
	Dark, Tinted                       *image.RGBA // 1024, or nil
}

// SourcePath is where an app's icon is, relative to tie.json.
func SourcePath(cfg *config.Config, app string) string {
	return path.Join(cfg.Icons.Source, app+".png")
}

// LayerDir is where an app's optional layers are.
func LayerDir(cfg *config.Config, app string) string { return path.Join(cfg.Icons.Source, app) }

// Read loads every app's icon. A nil map means a source failed.
func Read(cfg *config.Config) (map[string]*Source, []Problem) {
	out := map[string]*Source{}
	var problems []Problem
	failed := false
	add := func(p Problem) {
		if p.Severity == Fail {
			failed = true
		}
		problems = append(problems, p)
	}
	for name := range cfg.Icons.Badges {
		if _, err := ParseColor(cfg.Icons.Badges[name].Color); err != nil {
			add(Problem{Severity: Fail, File: "tie.json", Detail: fmt.Sprintf("icons.badges.%s.color: %v", name, err)})
		}
	}
	for _, app := range cfg.AppNames() {
		rel := SourcePath(cfg, app)
		img, err := Load(cfg.Abs(rel))
		if errors.Is(err, os.ErrNotExist) {
			add(Problem{App: app, Severity: Fail, File: rel, Detail: "missing",
				Fix: "add the app's icon, a square PNG of 1024×1024 or more, or run tie icons import"})
			continue
		}
		if err != nil {
			add(Problem{App: app, Severity: Fail, File: rel, Detail: err.Error()})
			continue
		}
		src := &Source{}
		hasIOS := cfg.Apps[app].IOS != nil
		want := iconSize // iOS's icon
		if !hasIOS {
			want = playSize // Android's largest, the Play Store icon
		}
		if !checkSize(img, rel, app, want, minSize, add) {
			continue
		}
		src.Icon = Resize(img, iconSize)
		if hasIOS && !Opaque(img) {
			add(Problem{App: app, Platform: "ios", Severity: Warn, File: rel,
				Detail: "has transparent pixels; iOS's icon is drawn over white, as the App Store refuses transparency",
				Fix:    "give the icon an opaque background"})
		}

		dir := LayerDir(cfg, app)
		entries, _ := os.ReadDir(cfg.Abs(dir))
		for _, e := range entries {
			if _, known := Layers[e.Name()]; !known && !strings.HasPrefix(e.Name(), ".") {
				add(Problem{App: app, Severity: Warn, File: path.Join(dir, e.Name()),
					Detail: "ignored: tie reads foreground.png, background.png and monochrome.png (Android), and dark.png and tinted.png (iOS)"})
			}
		}
		layer := func(name string) *image.RGBA {
			rel := path.Join(dir, name)
			img, err := Load(cfg.Abs(rel))
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if err != nil {
				add(Problem{App: app, Severity: Fail, File: rel, Detail: err.Error()})
				return nil
			}
			want := Layers[name]
			if !checkSize(img, rel, app, want, want/2, add) {
				return nil
			}
			return Resize(img, want)
		}
		src.Foreground, src.Background, src.Monochrome = layer("foreground.png"), layer("background.png"), layer("monochrome.png")
		src.Dark, src.Tinted = layer("dark.png"), layer("tinted.png")
		if src.Foreground != nil && src.Background == nil {
			add(Problem{App: app, Platform: "android", Severity: Fail, File: path.Join(dir, "background.png"),
				Detail: "missing: an adaptive icon needs a background layer as well as foreground.png",
				Fix:    "add a 432×432 background.png (a plain colour is fine)"})
		}
		if src.Foreground == nil && (src.Background != nil || src.Monochrome != nil) {
			add(Problem{App: app, Platform: "android", Severity: Warn, File: path.Join(dir, "foreground.png"),
				Detail: "missing, so background.png and monochrome.png are ignored: tie writes an adaptive icon only from foreground.png"})
		}
		out[app] = src
	}
	if failed {
		return nil, problems
	}
	return out, problems
}

// checkSize fails an image that isn't square or is smaller than min, and warns below size.
func checkSize(img image.Image, rel, app string, size, min int, add func(Problem)) bool {
	b := img.Bounds()
	if b.Dx() != b.Dy() {
		add(Problem{App: app, Severity: Fail, File: rel, Detail: fmt.Sprintf("is %d×%d; it must be square", b.Dx(), b.Dy())})
		return false
	}
	if b.Dx() < min {
		add(Problem{App: app, Severity: Fail, File: rel, Detail: fmt.Sprintf("is %d×%d; it must be at least %d×%d", b.Dx(), b.Dy(), min, min)})
		return false
	}
	if b.Dx() < size {
		add(Problem{App: app, Severity: Warn, File: rel, Detail: fmt.Sprintf("is %d×%d, so tie scales it up to %d×%d and it may look soft", b.Dx(), b.Dy(), size, size),
			Fix: fmt.Sprintf("export it at %d×%d", size, size)})
	}
	return true
}

// SetName is the asset catalog icon set for a badge ("" is the plain icon): AppIcon, AppIcon-Debug.
func SetName(badge string) string {
	if badge == "" {
		return "AppIcon"
	}
	return "AppIcon-" + strings.ToUpper(badge[:1]) + badge[1:]
}

func badgeOf(cfg *config.Config, name string) Badge {
	b := cfg.Icons.Badges[name]
	c, _ := ParseColor(b.Color)
	return Badge{Label: b.Label, Color: c}
}

// gray is the badge as it should look on iOS's tinted icon, which the system draws in one colour.
func gray(b Badge) Badge {
	v := uint8(luminance(b.Color)*255 + 0.5)
	b.Color = color.RGBA{v, v, v, 0xff}
	return b
}

// Generate writes every app's icons.
func Generate(cfg *config.Config, srcs map[string]*Source) ([]gen.Output, []Problem) {
	var outs []gen.Output
	var problems []Problem
	for _, name := range cfg.AppNames() {
		app, src := cfg.Apps[name], srcs[name]
		if src == nil {
			continue
		}
		if app.IOS != nil {
			o, p := generateIOS(cfg, name, app.IOS, src)
			outs, problems = append(outs, o...), append(problems, p...)
		}
		if app.Android != nil {
			o, p := generateAndroid(cfg, name, app.Android, src)
			outs, problems = append(outs, o...), append(problems, p...)
		}
	}
	return outs, problems
}

func pngOut(p string, img image.Image) gen.Output {
	return gen.Output{Path: p, Data: Encode(img), Kind: gen.PNG}
}

// --- iOS ---------------------------------------------------------------------------------------

func generateIOS(cfg *config.Config, name string, a *config.IOSApp, src *Source) ([]gen.Output, []Problem) {
	if a.Assets == "" {
		return nil, []Problem{{App: name, Platform: "ios", Severity: Warn, File: "tie.json",
			Detail: fmt.Sprintf("apps.%s.ios.assets isn't set, so tie writes no iOS icon", name),
			Fix:    fmt.Sprintf(`set it to the app's asset catalog, e.g. "assets": "%s/Assets.xcassets"`, a.Path)}}
	}
	light := Flatten(src.Icon)
	var outs []gen.Output
	set := func(setName string, light, dark, tinted *image.RGBA) {
		dir := path.Join(a.Assets, setName+".appiconset")
		files := map[string]bool{"dark": dark != nil, "tinted": tinted != nil}
		outs = append(outs, gen.Output{Path: path.Join(dir, "Contents.json"), Data: contentsJSON(files["dark"], files["tinted"])})
		outs = append(outs, pngOut(path.Join(dir, "icon-1024.png"), light))
		if dark != nil {
			outs = append(outs, pngOut(path.Join(dir, "icon-1024-dark.png"), dark))
		}
		if tinted != nil {
			outs = append(outs, pngOut(path.Join(dir, "icon-1024-tinted.png"), tinted))
		}
	}
	set(SetName(""), light, src.Dark, src.Tinted)
	for _, badge := range usedBadges(a.Configurations) {
		b := badgeOf(cfg, badge)
		var dark, tinted *image.RGBA
		if src.Dark != nil {
			dark = b.Badged(src.Dark, Square)
		}
		if src.Tinted != nil {
			tinted = gray(b).Badged(src.Tinted, Square)
		}
		set(SetName(badge), b.Badged(light, Square), dark, tinted)
	}
	return outs, nil
}

func usedBadges(builds map[string]config.Build) []string {
	seen := map[string]bool{}
	var out []string
	for _, b := range builds {
		if b.Badge != "" && !seen[b.Badge] {
			seen[b.Badge] = true
			out = append(out, b.Badge)
		}
	}
	sort.Strings(out)
	return out
}

// contentsJSON is an app icon set's Contents.json, as Xcode writes it.
func contentsJSON(dark, tinted bool) []byte {
	image := func(appearance, file string) obj {
		o := obj{"filename": file, "idiom": "universal", "platform": "ios", "size": "1024x1024"}
		if appearance != "" {
			o["appearances"] = []any{obj{"appearance": "luminosity", "value": appearance}}
		}
		return o
	}
	images := []any{image("", "icon-1024.png")}
	if dark {
		images = append(images, image("dark", "icon-1024-dark.png"))
	}
	if tinted {
		images = append(images, image("tinted", "icon-1024-tinted.png"))
	}
	return append(encodeXcode(obj{"images": images, "info": obj{"author": "xcode", "version": 1}}), '\n')
}

type obj map[string]any

// encodeXcode writes JSON as Xcode does: keys sorted, two-space indents, " : " between key and value.
func encodeXcode(v any) []byte {
	var b strings.Builder
	var write func(v any, indent string)
	write = func(v any, indent string) {
		switch v := v.(type) {
		case string:
			b.WriteString(strconv.Quote(v))
		case int:
			b.WriteString(strconv.Itoa(v))
		case []any:
			b.WriteString("[\n")
			for i, e := range v {
				b.WriteString(indent + "  ")
				write(e, indent+"  ")
				if i < len(v)-1 {
					b.WriteString(",")
				}
				b.WriteString("\n")
			}
			b.WriteString(indent + "]")
		case obj:
			keys := make([]string, 0, len(v))
			for k := range v {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			b.WriteString("{\n")
			for i, k := range keys {
				b.WriteString(indent + "  " + strconv.Quote(k) + " : ")
				write(v[k], indent+"  ")
				if i < len(keys)-1 {
					b.WriteString(",")
				}
				b.WriteString("\n")
			}
			b.WriteString(indent + "}")
		}
	}
	write(v, "")
	return []byte(b.String())
}

// --- Android -----------------------------------------------------------------------------------

// Header marks the XML tie writes, so tie never reads its own files as the project's.
const Header = "<!-- Written by tie icons from the icons folder. Don't edit: change the source and run tie icons. -->"

// androidApp is what tie needs to know about an Android app's icons.
type androidApp struct {
	Icon, Round string            // resource names from the manifest ("" for no round icon)
	Adaptive    map[string]string // the project's own adaptive icon XML, by resource name
	MinSdk      int               // 0 when unknown
}

var (
	manifestIcon = regexp.MustCompile(`android:(icon|roundIcon)\s*=\s*"@(\w+)/([\w.]+)"`)
	minSdkRe     = regexp.MustCompile(`\bminSdk(?:Version)?\b\s*(?:=|\s)\s*"?(\d+)"?`)
)

func readAndroid(cfg *config.Config, name string, a *config.AndroidApp) (*androidApp, []Problem) {
	info := &androidApp{Icon: "ic_launcher", Adaptive: map[string]string{}}
	var problems []Problem
	manifestRel := path.Join(a.Path, "src/main/AndroidManifest.xml")
	data, err := os.ReadFile(cfg.Abs(manifestRel))
	app := ""
	if err == nil {
		s := string(data)
		if i := strings.Index(s, "<application"); i >= 0 {
			if end := strings.Index(s[i:], ">"); end > 0 {
				app = s[i : i+end]
			}
		}
	}
	foundIcon := false
	for _, m := range manifestIcon.FindAllStringSubmatch(app, -1) {
		if m[2] != "mipmap" {
			problems = append(problems, Problem{App: name, Platform: "android", Severity: Warn, File: manifestRel,
				Detail: fmt.Sprintf("android:%s is @%s/%s; tie writes the icon as a mipmap, so the app won't use it", m[1], m[2], m[3]),
				Fix:    fmt.Sprintf(`set android:%s="@mipmap/%s"`, m[1], m[3])})
		}
		if m[1] == "icon" {
			info.Icon, foundIcon = m[3], true
		} else {
			info.Round = m[3]
		}
	}
	if !foundIcon {
		problems = append(problems, Problem{App: name, Platform: "android", Severity: Warn, File: manifestRel,
			Detail: "<application> has no android:icon, so the app shows Android's default icon",
			Fix:    `add android:icon="@mipmap/ic_launcher" to <application>`})
	}
	if info.Round == info.Icon {
		info.Round = ""
	}
	res := path.Join(a.Path, "src/main/res")
	for _, n := range []string{info.Icon, info.Round} {
		if n == "" {
			continue
		}
		for _, dir := range []string{"mipmap-anydpi-v26", "mipmap-anydpi"} {
			rel := path.Join(res, dir, n+".xml")
			data, err := os.ReadFile(cfg.Abs(rel))
			if err != nil || strings.Contains(string(data), Header) {
				continue
			}
			if !layerOpen.MatchString(string(data)) {
				problems = append(problems, Problem{App: name, Platform: "android", Severity: Warn, File: rel,
					Detail: "has no <foreground>, so tie can't add a badge to the adaptive icon"})
			} else {
				info.Adaptive[n] = string(data)
			}
			break
		}
	}
	info.MinSdk = minSdk(cfg, a)
	return info, problems
}

// minSdk reads the app's minSdk from its build file, or, when that doesn't set it, from the
// project's convention plugins (build-logic, buildSrc) and version catalog. 0 means unknown.
func minSdk(cfg *config.Config, a *config.AndroidApp) int {
	if build := buildFile(cfg, a); build != "" {
		src, _ := os.ReadFile(build)
		clean := gradle.StripComments(string(src))
		for _, n := range []string{"minSdk", "minSdkVersion"} {
			for _, as := range gradle.Assignments(clean, n) {
				if v, err := strconv.Atoi(strings.Trim(strings.TrimSpace(as.Expr), `"`)); err == nil {
					return v
				}
			}
		}
	}
	// The lowest minSdk any of them sets, so tie never drops icons an app needs.
	low := 0
	scripts := conventionScripts(cfg, a)
	if len(scripts) > 0 {
		scripts = append(scripts, filepath.Join(filepath.Dir(filepath.Dir(scripts[0])), "gradle", "libs.versions.toml"))
	}
	for _, p := range scripts {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, m := range minSdkRe.FindAllStringSubmatch(gradle.StripComments(string(data)), -1) {
			if v, _ := strconv.Atoi(m[1]); v > 0 && (low == 0 || v < low) {
				low = v
			}
		}
	}
	return low
}

// gradleRoot is the Android project's root: the nearest folder up from the app with a settings file.
func gradleRoot(cfg *config.Config, a *config.AndroidApp) string {
	for dir := cfg.Abs(a.Path); ; dir = filepath.Dir(dir) {
		for _, n := range []string{"settings.gradle.kts", "settings.gradle"} {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				return dir
			}
		}
		if dir == filepath.Dir(dir) || len(dir) <= len(cfg.Root) {
			return ""
		}
	}
}

// conventionScripts are the build scripts in the project's build-logic and buildSrc, where
// convention plugins set what each app's build file doesn't.
func conventionScripts(cfg *config.Config, a *config.AndroidApp) []string {
	root := gradleRoot(cfg, a)
	if root == "" {
		return nil
	}
	var out []string
	for _, dir := range []string{"build-logic", "buildSrc"} {
		filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && (d.Name() == "build" || d.Name() == ".gradle") {
				return filepath.SkipDir
			}
			if strings.HasSuffix(p, ".kts") || strings.HasSuffix(p, ".gradle") || strings.HasSuffix(p, ".kt") {
				out = append(out, p)
			}
			return nil
		})
	}
	return out
}

func buildFile(cfg *config.Config, a *config.AndroidApp) string {
	for _, n := range []string{"build.gradle.kts", "build.gradle"} {
		p := filepath.Join(cfg.Abs(a.Path), n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// adaptiveXML is tie's own adaptive icon, for an app with icons/<app>/foreground.png.
func adaptiveXML(icon string, monochrome bool) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + Header + "\n")
	b.WriteString(`<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">` + "\n")
	fmt.Fprintf(&b, "    <background android:drawable=\"@mipmap/%s_background\" />\n", icon)
	fmt.Fprintf(&b, "    <foreground android:drawable=\"@mipmap/%s_foreground\" />\n", icon)
	if monochrome {
		fmt.Fprintf(&b, "    <monochrome android:drawable=\"@mipmap/%s_monochrome\" />\n", icon)
	}
	b.WriteString("</adaptive-icon>\n")
	return b.String()
}

var (
	layerOpen  = regexp.MustCompile(`<foreground\b`)
	xmlComment = regexp.MustCompile(`(?s)<!--.*?-->\s*`)
	// A layer element: <foreground android:drawable="x" /> or <foreground>…</foreground>.
	layerElem = regexp.MustCompile(`(?s)([ \t]*)<(foreground|monochrome)\b([^>]*?)(?:/>|>(.*?)</(?:foreground|monochrome)>)`)
	drawable  = regexp.MustCompile(`android:drawable\s*=\s*"([^"]+)"`)
)

// badgedXML is an adaptive icon with the badge over its foreground and monochrome layers: each
// layer becomes a layer-list of what it was and the badge, so any layer works, a drawable
// reference or a drawable written inline. It reports whether a monochrome layer was badged.
func badgedXML(src string) (string, bool) {
	mono := false
	body := xmlComment.ReplaceAllString(src, "")
	body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), `<?xml version="1.0" encoding="utf-8"?>`))
	body = layerElem.ReplaceAllStringFunc(body, func(m string) string {
		g := layerElem.FindStringSubmatch(m)
		indent, tag, attrs, inner := g[1], g[2], g[3], g[4]
		badge := "@drawable/tie_badge"
		if tag == "monochrome" {
			badge, mono = "@drawable/tie_badge_monochrome", true
		}
		in := indent + "    "
		var item string
		if d := drawable.FindStringSubmatch(attrs); d != nil {
			item = fmt.Sprintf(`<item android:drawable="%s" />`, d[1])
			attrs = strings.TrimSpace(drawable.ReplaceAllString(attrs, ""))
		} else {
			item = "<item>\n" + reindent(inner, in+"        ") + "\n" + in + "    </item>"
			attrs = strings.TrimSpace(attrs)
		}
		if attrs != "" {
			attrs = " " + attrs
		}
		return fmt.Sprintf("%s<%s%s>\n%s<layer-list>\n%s    %s\n%s    <item android:drawable=\"%s\" />\n%s</layer-list>\n%s</%s>",
			indent, tag, attrs, in, in, item, in, badge, in, indent, tag)
	})
	return `<?xml version="1.0" encoding="utf-8"?>` + "\n" + Header + "\n" + body + "\n", mono
}

// reindent puts a block of XML at indent, keeping its lines' relative indentation.
func reindent(s, indent string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	common := -1
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if n := len(l) - len(strings.TrimLeft(l, " \t")); common < 0 || n < common {
			common = n
		}
	}
	for i, l := range lines {
		if i > 0 && common > 0 && len(l) >= common {
			l = l[common:]
		}
		lines[i] = indent + strings.TrimRight(l, " \t")
	}
	return strings.Join(lines, "\n")
}

// PlayStorePath is where the 512×512 icon for the Play Console goes.
func PlayStorePath(a *config.AndroidApp) string { return path.Join(a.Path, "play-store-icon.png") }

func generateAndroid(cfg *config.Config, name string, a *config.AndroidApp, src *Source) ([]gen.Output, []Problem) {
	info, problems := readAndroid(cfg, name, a)
	var outs []gen.Output
	res := path.Join(a.Path, "src/main/res")
	names := []string{info.Icon}
	if info.Round != "" {
		names = append(names, info.Round)
	}

	// tie's own adaptive icon, when there's a foreground layer; else the project's, if it has one.
	adaptiveFor := func(n string) string { return info.Adaptive[n] }
	if src.Foreground != nil {
		layers := map[string]*image.RGBA{"foreground": src.Foreground, "background": src.Background, "monochrome": src.Monochrome}
		for _, d := range densities {
			px := int(108 * d.scale)
			for _, l := range []string{"background", "foreground", "monochrome"} {
				if img := layers[l]; img != nil {
					outs = append(outs, pngOut(path.Join(res, "mipmap-"+d.name, info.Icon+"_"+l+".png"), Resize(img, px)))
				}
			}
		}
		xml := adaptiveXML(info.Icon, src.Monochrome != nil)
		for _, n := range names {
			outs = append(outs, gen.Output{Path: path.Join(res, "mipmap-anydpi-v26", n+".xml"), Data: []byte(xml)})
		}
		adaptiveFor = func(string) string { return xml }
	}
	// On API 26 and up a launcher uses the adaptive icon, so the PNGs are only for older devices.
	legacy := !(info.MinSdk >= 26 && adaptiveFor(info.Icon) != "")

	writeLegacy := func(res string, square, round *image.RGBA) {
		for _, d := range densities {
			px := int(48 * d.scale)
			outs = append(outs, pngOut(path.Join(res, "mipmap-"+d.name, info.Icon+".png"), Resize(square, px)))
			if info.Round != "" {
				outs = append(outs, pngOut(path.Join(res, "mipmap-"+d.name, info.Round+".png"), Circle(Resize(round, px))))
			}
		}
	}
	if legacy {
		writeLegacy(res, src.Icon, src.Icon)
	}
	outs = append(outs, pngOut(PlayStorePath(a), Resize(src.Icon, playSize)))

	for _, bt := range config.SortedKeys(a.BuildTypes) {
		badgeName := a.BuildTypes[bt].Badge
		if badgeName == "" {
			continue
		}
		b := badgeOf(cfg, badgeName)
		bres := path.Join(a.Path, "src", bt, "res")
		if legacy {
			writeLegacy(bres, b.Badged(src.Icon, Square), b.Badged(src.Icon, Round))
		}
		wroteBadge, wroteMono := false, false
		for _, n := range names {
			xml := adaptiveFor(n)
			if xml == "" {
				continue
			}
			badged, mono := badgedXML(xml)
			if !wroteBadge {
				outs = append(outs, pngOut(path.Join(bres, "drawable-nodpi", "tie_badge.png"), b.Layer(layerSize, false)))
				wroteBadge = true
			}
			if mono && !wroteMono {
				outs = append(outs, pngOut(path.Join(bres, "drawable-nodpi", "tie_badge_monochrome.png"), b.Layer(layerSize, true)))
				wroteMono = true
			}
			outs = append(outs, gen.Output{Path: path.Join(bres, "mipmap-anydpi-v26", n+".xml"), Data: []byte(badged)})
		}
	}
	problems = append(problems, clashes(cfg, name, outs)...)
	return outs, problems
}

// clashes finds files beside tie's that Android would read as the same resource (ic_launcher.webp
// beside tie's ic_launcher.png), which fails the build with "Duplicate resources".
func clashes(cfg *config.Config, app string, outs []gen.Output) []Problem {
	var problems []Problem
	seen := map[string]bool{}
	for _, o := range outs {
		dir, file := path.Split(o.Path)
		if !strings.Contains(dir, "/res/") {
			continue
		}
		base := strings.TrimSuffix(file, path.Ext(file))
		entries, _ := os.ReadDir(cfg.Abs(dir))
		for _, e := range entries {
			n := e.Name()
			if n == file || strings.TrimSuffix(n, path.Ext(n)) != base || strings.HasPrefix(n, ".") {
				continue
			}
			p := path.Join(dir, n)
			if seen[p] {
				continue
			}
			seen[p] = true
			problems = append(problems, Problem{App: app, Platform: "android", Severity: Fail, Clash: true, File: p,
				Detail: fmt.Sprintf("is the same resource as tie's %s, so the build fails with duplicate resources", file),
				Fix:    "delete it (tie writes the icon now), or run tie icons import, which does"})
		}
	}
	return problems
}

// Plan reads the sources and returns the files to write. Failures in problems mean outs is nil.
func Plan(cfg *config.Config) ([]gen.Output, []Problem) {
	srcs, problems := Read(cfg)
	if srcs == nil {
		return nil, problems
	}
	outs, more := Generate(cfg, srcs)
	problems = append(problems, more...)
	for _, p := range problems {
		if p.Severity == Fail {
			return nil, problems
		}
	}
	return outs, problems
}
