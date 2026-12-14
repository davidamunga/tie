// tie keeps what a native iOS app and a native Android app must agree on (strings, versions,
// icons) in one place at the repo root, and writes each platform's files from it.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
)

var version = "dev" // set at release time

// Where commands read and write; tests swap them.
var (
	stdout io.Writer = os.Stdout
	stderr io.Writer = os.Stderr
	getwd            = os.Getwd
)

const usage = `tie: one source at the repo root for what an iOS app and an Android app share.

Usage:
  tie init    [--ios <path>] [--android <path>] [--dry-run]
  tie sync    [versions|strings|icons]... [--force]
  tie bump    major|minor|patch|<version> [<app>] [--platform ios|android]
  tie import  versions|strings|icons
  tie check
  tie doctor

  init    find the apps by their project files, write tie.json and start the versions from
          the projects'. Run it again after you add an app for the other platform.
  sync    write each platform's files from the sources: versions.json, strings/ and icons/
  bump    raise a version, or set it, and write the version files
  import  take over what a project already has: its versions, strings or icons
  check   fail when a generated file is out of date or was edited by hand (for CI)
  doctor  list what stops this repo from using tie, with the fix for each

Every command takes --json (for scripts and agents), --config <path> (default: the nearest
tie.json) and --verbose, which prints on stderr why tie did what it did. TIE_DEBUG=1 does the
same as --verbose. tie <command> --help describes one command. tie --version prints tie's version.
`

// help describes each command, for tie <command> --help.
var help = map[string]string{
	"init": `Usage: tie init [--ios <path>] [--android <path>] [--dry-run]

Finds the apps by their project files (Xcode, XcodeGen, Tuist, Gradle) and writes tie.json. It
starts versions.json from the versions the projects have today. When the repo already has
strings/ or icons/, tie.json uses them; when the projects have their own strings or icons, init
says which tie import command takes them over.

Folder names don't matter. tie doesn't search build/, vendor/, dependency and hidden folders,
or folders more than 5 levels down: when a platform has no app, init names the projects it
skipped there, with the command that uses them.

With a tie.json that has apps for one platform only, init finds the other platform's apps and
adds them. With a tie.json and --ios or --android, init adds the apps of those projects.

  --ios <path>       an iOS project to use: a folder, .xcodeproj, project.yml or Project.swift.
                     Pass it once for each project.
  --android <path>   an Android project to use: a folder or settings.gradle(.kts). Pass it
                     once for each project.
  --dry-run          print tie.json instead of writing it
`,
	"sync": `Usage: tie sync [versions|strings|icons]... [--force]

Writes each platform's files from the sources: the version files from versions.json, the
strings files from strings/ and every icon size from icons/. With no area, it writes every area
that tie.json has a block for. When a block leaves tie.json, sync removes the files it wrote.

  --force   replace files that tie didn't write
`,
	"bump": `Usage: tie bump major|minor|patch|<version> [<app>] [--platform ios|android]

Raises the version (bump minor: 2.3.1 to 2.4.0) or sets it (bump 2.4.0) in versions.json, then
writes the version files. With one app, <app> can be left out. Without --platform, both
platforms change.

  --platform ios|android   change one platform's version only
  --force                  replace version files that tie didn't write
`,
	"import": `Usage: tie import versions|strings|icons

Takes over what a project already has, and adds the block to tie.json:

  versions   writes versions.json from the projects' current versions
  strings    reads the projects' strings files into strings/, keeping their names. With both
             platforms, it proposes which strings are the same.
  icons      copies each app's current icon into icons/, then writes every size from it in
             place of the project's icon files

For strings:
  --ios <file>         the .xcstrings or .strings file to read (default: found in the project)
  --android <file>     the strings.xml to read (default: found in the project)
  --area <name>        the area the strings go under: strings/<locale>/<area>.json (default app)
  --accept             merge the strings the report proposes as the same
`,
	"check": `Usage: tie check

Fails when a generated file is out of date, was edited by hand, or a project setting overrides
it. Run it in CI. Each problem names the file and the fix.
`,
	"doctor": `Usage: tie doctor

Lists what stops this repo from using tie, with the fix for each, and the lines a build needs
to use tie's versions.
`,
}

// replaced says what took the place of a command that tie no longer has.
var replaced = map[string]string{
	"versions": "tie sync versions writes the version files, tie bump changes a version, tie import versions starts them, and tie doctor shows the setup",
	"strings":  "tie sync strings writes the strings, and tie import strings takes over a project's strings",
	"icons":    "tie sync icons writes the icons, and tie import icons takes over a project's icons",
	"version":  "tie --version",
}

// usageError exits with code 2 instead of 1.
type usageError struct{ error }

// silentError exits with code 1 without printing anything more: the command already reported.
var errSilent = errors.New("")

func main() {
	var marks *markWriter
	if wantColor(os.Stdout) {
		marks = &markWriter{w: os.Stdout}
		stdout = marks
	}
	err := run(os.Args[1:])
	if marks != nil {
		marks.Flush()
	}
	var ue usageError
	switch {
	case err == nil:
	case errors.Is(err, errSilent):
		os.Exit(1)
	case errors.As(err, &ue):
		fmt.Fprintln(stderr, "tie:", err)
		fmt.Fprintln(stderr, "Run tie help for usage.")
		os.Exit(2)
	default:
		fmt.Fprintln(stderr, "tie:", err)
		os.Exit(1)
	}
}

// run runs one command. A command's --help is not an error.
func run(args []string) error {
	if err := dispatch(args); !errors.Is(err, errHelp) {
		return err
	}
	return nil
}

func dispatch(args []string) error {
	if len(args) == 2 && args[0] == "help" {
		if h, ok := help[args[1]]; ok {
			fmt.Fprint(stdout, h)
			return nil
		}
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	switch args[0] {
	case "init":
		return initCmd(args[1:])
	case "sync":
		return syncCmd(args[1:])
	case "bump":
		return bumpCmd(args[1:])
	case "import":
		return importCmd(args[1:])
	case "doctor":
		return doctorCmd(args[1:])
	case "check":
		return checkCmd(args[1:])
	case "--version", "-v":
		return versionCmd(args[1:])
	}
	if r, ok := replaced[args[0]]; ok {
		return usageError{fmt.Errorf("tie %s was replaced: %s", args[0], r)}
	}
	return usageError{fmt.Errorf("unknown command %q", args[0])}
}

// common are the flags every command takes.
type common struct {
	json    bool
	config  string
	verbose bool
}

func newFlags(name string, c *common) *flag.FlagSet {
	fs := flag.NewFlagSet("tie "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard) // errors are returned and printed once, by main
	fs.BoolVar(&c.json, "json", false, "print JSON")
	fs.StringVar(&c.config, "config", "", "path to tie.json")
	fs.BoolVar(&c.verbose, "verbose", false, "print on stderr why tie did what it did")
	return fs
}

func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(fs)
			return errHelp
		}
		return usageError{fmt.Errorf("%s: %w", fs.Name(), err)}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("%s: unexpected argument %q", fs.Name(), fs.Arg(0))}
	}
	setupLog(flagOn(fs, "verbose"), flagOn(fs, "json"))
	return nil
}

// errHelp ends a command after --help printed its description, with no error.
var errHelp = errors.New("help")

// printHelp prints the command's own description, or the overview for one without.
func printHelp(fs *flag.FlagSet) {
	if h, ok := help[strings.TrimPrefix(fs.Name(), "tie ")]; ok {
		fmt.Fprint(stdout, h)
		return
	}
	fmt.Fprint(stdout, usage)
}

func flagOn(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	return f != nil && f.Value.String() == "true"
}

func printJSON(v any) error {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func versionCmd(args []string) error {
	var c common
	fs := newFlags("--version", &c)
	if err := parse(fs, args); err != nil {
		return err
	}
	if c.json {
		return printJSON(map[string]string{"version": versionString()})
	}
	fmt.Fprintln(stdout, "tie", versionString())
	return nil
}

// versionString is the release version, or for `go install` builds the module version Go
// recorded, or for local builds "dev" and the commit.
func versionString() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return strings.TrimPrefix(v, "v")
	}
	rev, dirty := "", ""
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision" && len(s.Value) >= 7:
			rev = s.Value[:7]
		case s.Key == "vcs.modified" && s.Value == "true":
			dirty = ", modified"
		}
	}
	if rev == "" {
		return version
	}
	return fmt.Sprintf("%s (%s%s)", version, rev, dirty)
}
