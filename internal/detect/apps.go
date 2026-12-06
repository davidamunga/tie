package detect

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/davidamunga/tie/internal/config"
)

// Apps pairs the iOS and Android apps found into tie.json apps: by equal id, or, when there is
// exactly one app on each platform, with each other. Each is named after its id.
func (r *Result) Apps() map[string]config.App {
	apps := map[string]config.App{}
	add := func(id string, a config.App) {
		name := AppName(id)
		base := name
		for i := 2; ; i++ {
			if _, taken := apps[name]; !taken {
				break
			}
			name = base + "-" + strconv.Itoa(i)
		}
		apps[name] = a
	}

	if len(r.IOS) == 1 && len(r.Android) == 1 {
		ios, android := r.IOS[0].App, r.Android[0].App
		add(ios.ID, config.App{IOS: &ios, Android: &android})
		return apps
	}
	used := make([]bool, len(r.Android))
	for _, i := range r.IOS {
		ios := i.App
		app := config.App{IOS: &ios}
		for j, a := range r.Android {
			if !used[j] && a.App.ID == ios.ID {
				android := a.App
				app.Android = &android
				used[j] = true
				break
			}
		}
		add(ios.ID, app)
	}
	for j, a := range r.Android {
		if !used[j] {
			android := a.App
			add(android.ID, config.App{Android: &android})
		}
	}
	return apps
}

var nonName = regexp.MustCompile(`[^a-z0-9]+`)

// AppName makes a tie.json app name from an id: com.example.client → client.
func AppName(id string) string {
	last := id
	if i := strings.LastIndex(id, "."); i >= 0 {
		last = id[i+1:]
	}
	name := strings.Trim(nonName.ReplaceAllString(strings.ToLower(last), "-"), "-")
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		name = "app-" + name
	}
	return strings.TrimSuffix(name, "-")
}
