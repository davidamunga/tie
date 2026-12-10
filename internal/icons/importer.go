package icons

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"

	"github.com/davidamunga/tie/internal/config"
	"github.com/davidamunga/tie/internal/gen"
)

// Existing is an icon image already in a project.
type Existing struct {
	Path string // relative to tie.json
	Size int    // its width in pixels
}

// Found is what import found for one app: its best icon, and iOS's dark and tinted ones.
type Found struct {
	App          string
	Icon         *Existing
	Dark, Tinted *Existing
}

type contents struct {
	Images []struct {
		Filename    string `json:"filename"`
		Size        string `json:"size"`
		Scale       string `json:"scale"`
		Appearances []struct {
			Appearance string `json:"appearance"`
			Value      string `json:"value"`
		} `json:"appearances"`
	} `json:"images"`
}

// readSet lists an icon set's images by appearance ("" for light), largest first.
func readSet(cfg *config.Config, dir string) map[string][]Existing {
	data, err := os.ReadFile(cfg.Abs(path.Join(dir, "Contents.json")))
	if err != nil {
		return nil
	}
	var c contents
	if json.Unmarshal(data, &c) != nil {
		return nil
	}
	out := map[string][]Existing{}
	for _, im := range c.Images {
		if im.Filename == "" {
			continue
		}
		w, _ := strconv.ParseFloat(strings.SplitN(im.Size, "x", 2)[0], 64)
		scale := 1.0
		if s, err := strconv.ParseFloat(strings.TrimSuffix(im.Scale, "x"), 64); err == nil {
			scale = s
		}
		look := ""
		for _, a := range im.Appearances {
			if a.Appearance == "luminosity" {
				look = a.Value
			}
		}
		out[look] = append(out[look], Existing{Path: path.Join(dir, im.Filename), Size: int(w * scale)})
	}
	for k := range out {
		sort.SliceStable(out[k], func(i, j int) bool { return out[k][i].Size > out[k][j].Size })
	}
	return out
}

// iosSet is the icon set an iOS app's Release build uses.
func iosSet(cfg *config.Config, a *config.IOSApp) string {
	name := ""
	if _, t, ok := Target(cfg, a); ok {
		for _, c := range t.Configs {
			if v := c.Settings[appIconSetting]; v != "" && (name == "" || c.Name == "Release") {
				name = v
			}
		}
	}
	if name == "" {
		name = SetName("")
	}
	return path.Join(a.Assets, name+".appiconset")
}

// FindExisting finds the largest icon each app has now: in iOS's icon set, Android's Play Store
// icon or its largest launcher icon.
func FindExisting(cfg *config.Config, app string) Found {
	f := Found{App: app}
	consider := func(e Existing) {
		if f.Icon == nil || e.Size > f.Icon.Size {
			f.Icon = &e
		}
	}
	if a := cfg.Apps[app].IOS; a != nil && a.Assets != "" {
		set := readSet(cfg, iosSet(cfg, a))
		if l := set[""]; len(l) > 0 {
			consider(l[0])
		}
		if l := set["dark"]; len(l) > 0 {
			f.Dark = &l[0]
		}
		if l := set["tinted"]; len(l) > 0 {
			f.Tinted = &l[0]
		}
	}
	if a := cfg.Apps[app].Android; a != nil {
		info, _ := readAndroid(cfg, app, a)
		main := path.Join(a.Path, "src/main")
		var cands []string
		cands = append(cands, path.Join(main, info.Icon+"-playstore.png"))
		for i := len(densities) - 1; i >= 0; i-- {
			for _, ext := range []string{".png", ".webp"} {
				cands = append(cands, path.Join(main, "res", "mipmap-"+densities[i].name, info.Icon+ext))
			}
		}
		for _, c := range cands {
			if size := imageSize(cfg.Abs(c)); size > 0 {
				consider(Existing{Path: c, Size: size})
			}
		}
	}
	return f
}

func imageSize(p string) int {
	f, err := os.Open(p)
	if err != nil {
		return 0
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil || c.Width != c.Height {
		return 0
	}
	return c.Width
}

// LoadAny reads a PNG, WebP or JPEG.
func LoadAny(p string) (image.Image, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", p, err)
	}
	return img, nil
}

// WriteSource copies what import found into icons/: <app>.png, and <app>/dark.png and tinted.png.
// It returns the files it wrote, relative to tie.json.
func WriteSource(cfg *config.Config, f Found) ([]string, error) {
	var wrote []string
	put := func(e *Existing, rel string) error {
		if e == nil {
			return nil
		}
		img, err := LoadAny(cfg.Abs(e.Path))
		if err != nil {
			return err
		}
		abs := cfg.Abs(rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(abs, Encode(img), 0o644); err != nil {
			return err
		}
		wrote = append(wrote, rel)
		return nil
	}
	if err := put(f.Icon, SourcePath(cfg, f.App)); err != nil {
		return wrote, err
	}
	if err := put(f.Dark, path.Join(LayerDir(cfg, f.App), "dark.png")); err != nil {
		return wrote, err
	}
	return wrote, put(f.Tinted, path.Join(LayerDir(cfg, f.App), "tinted.png"))
}

// Replaced lists the project's files that tie's outputs take over and that must go: images an
// icon set lists that tie's set doesn't have, and launcher icons in another format beside tie's.
func Replaced(cfg *config.Config, outs []gen.Output) []string {
	keep := map[string]bool{}
	sets := map[string]bool{}
	for _, o := range outs {
		keep[o.Path] = true
		if dir := path.Dir(o.Path); strings.HasSuffix(dir, ".appiconset") {
			sets[dir] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if !keep[p] && !seen[p] {
			if _, err := os.Stat(cfg.Abs(p)); err == nil {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	for _, dir := range config.SortedKeys(sets) {
		for _, l := range readSet(cfg, dir) {
			for _, e := range l {
				add(e.Path)
			}
		}
	}
	for _, p := range clashes(cfg, "", outs) {
		add(p.File)
	}
	sort.Strings(out)
	return out
}
