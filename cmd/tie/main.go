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
  tie init    --add ios|android [--ios <path> | --android <path>]
  tie versions [--force]
  tie versions bump [<app>] major|minor|patch [--platform ios|android]
  tie versions set  [<app>] <version> [--platform ios|android]
  tie versions import
  tie versions setup
  tie strings [--force]
  tie strings import [--ios <file>] [--android <strings.xml>] [--area <name>] [--accept]
  tie icons [--force]
  tie icons import
  tie doctor
  tie check
  tie version

  init     find the apps by their project files and write tie.json (and versions.json)
  versions write each app's version files from versions.json; bump or set a version;
           import starts from the projects' current versions; setup says how to use them
  strings  write each platform's strings from the i18next files in strings/; import reads
           existing strings files, keeping their names, and with both platforms proposes
           which strings are the same
  icons    write every icon size, and badged icons for debug and beta builds, from icons/;
           import copies each app's current icon there and takes over its icon files
  doctor   list what stops this repo from using tie, with the fix for each
  check    fail when a generated file is out of date or was edited by hand (for CI)
  version  tie's own version

Every command takes --json (for scripts and agents), --config <path> (default: the nearest
tie.json) and --verbose, which prints on stderr why tie did what it did. TIE_DEBUG=1 does the
same as --verbose.
`

// usageError exits with code 2 instead of 1.
type usageError struct{ error }

// silentError exits with code 1 without printing anything more: the command already reported.
var errSilent = errors.New("")

func main() {
	err := run(os.Args[1:])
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

func run(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	switch args[0] {
	case "init":
		return initCmd(args[1:])
	case "doctor":
		return doctorCmd(args[1:])
	case "check":
		return checkCmd(args[1:])
	case "version", "--version":
		return versionCmd(args[1:])
	case "versions":
		return versionsCmd(args[1:])
	case "strings":
		return stringsCmd(args[1:])
	case "icons":
		return iconsCmd(args[1:])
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
			fmt.Fprint(stdout, usage)
			return errSilent
		}
		return usageError{fmt.Errorf("%s: %w", fs.Name(), err)}
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Errorf("%s: unexpected argument %q", fs.Name(), fs.Arg(0))}
	}
	setupLog(flagOn(fs, "verbose"), flagOn(fs, "json"))
	return nil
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
	fs := newFlags("version", &c)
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
