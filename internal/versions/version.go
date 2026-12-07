// Package versions keeps each app's version in one source at the repo root and writes it to
// each platform: Version.xcconfig for iOS and version.properties for Android.
package versions

import (
	"fmt"
	"regexp"
	"strconv"
)

// Version is MAJOR.MINOR.PATCH, the form both app stores accept.
type Version struct{ Major, Minor, Patch int }

var semver = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

// The build number packs a version into one integer, so it must fit: Google Play's limit for
// versionCode is 2100000000.
const (
	maxMajor = 2099 // 2099.999.999 is 2099999999
	maxPart  = 999
)

// Parse reads MAJOR.MINOR.PATCH.
func Parse(s string) (Version, error) {
	m := semver.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("%q is not a version: use MAJOR.MINOR.PATCH, like 1.4.0", s)
	}
	var v Version
	v.Major, _ = strconv.Atoi(m[1])
	v.Minor, _ = strconv.Atoi(m[2])
	v.Patch, _ = strconv.Atoi(m[3])
	if err := v.check(); err != nil {
		return Version{}, err
	}
	return v, nil
}

func (v Version) check() error {
	if v.Major > maxMajor || v.Minor > maxPart || v.Patch > maxPart {
		return fmt.Errorf("%s is too large: the major version goes up to %d, minor and patch up to %d, so the build number fits Google Play's limit", v, maxMajor, maxPart)
	}
	return nil
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Build is the build number tie writes: major*1000000 + minor*1000 + patch, so it goes up with
// every release. CI can set its own instead, at build time.
func (v Version) Build() int { return v.Major*1_000_000 + v.Minor*1_000 + v.Patch }

// Bump raises one part and resets the parts below it.
func (v Version) Bump(part string) (Version, error) {
	switch part {
	case "major":
		v = Version{v.Major + 1, 0, 0}
	case "minor":
		v = Version{v.Major, v.Minor + 1, 0}
	case "patch":
		v.Patch++
	default:
		return v, fmt.Errorf("bump major, minor or patch, not %q", part)
	}
	return v, v.check()
}

// Lenient reads a version as a project has it, for import: "1.0" becomes 1.0.0.
func Lenient(s string) (Version, bool) {
	if v, err := Parse(s); err == nil {
		return v, true
	}
	if m := regexp.MustCompile(`^(\d+)(?:\.(\d+))?$`).FindStringSubmatch(s); m != nil {
		major, _ := strconv.Atoi(m[1])
		minor, _ := strconv.Atoi(m[2])
		v := Version{major, minor, 0}
		return v, v.check() == nil
	}
	return Version{}, false
}
