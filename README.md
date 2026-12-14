<p align="center">
  <img src="docs/assets/tie-logo-card.svg" alt="tie" width="260">
</p>

<p align="center">
  <strong>One source for the versions, strings and icons that an iOS app and an Android app share.</strong>
</p>

<p align="center">
  <a href="https://github.com/davidamunga/tie/actions/workflows/ci.yml"><img src="https://github.com/davidamunga/tie/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/davidamunga/tie" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

<p align="center">
  <img src="docs/assets/demo.gif" alt="tie init finds an iOS app and an Android app, and tie sync writes their files. After a change to a string, tie check names the two stale files and tie sync strings updates them. tie bump minor moves both apps to 2.4.0, then tie bump patch --platform android moves only Android to 2.4.1. A hand edit to Version.xcconfig fails tie check with the fix, and tie sync versions makes the check pass." width="800">
</p>

## What tie does

An iOS app and an Android app for the same product use the same version number, the same text
and the same icon. Usually, each platform keeps its own copy of this data. After some time, the
two copies are different.

tie keeps one copy of this data at the root of the repository. You edit this copy. Then tie
writes the files that Xcode and Gradle use, in the format that each tool uses.

| You edit | tie writes for iOS | tie writes for Android |
|---|---|---|
| `versions.json` | `Version.xcconfig` | `version.properties` |
| `strings/<locale>/<area>.json` ([i18next](https://www.i18next.com) format) | `Tie.xcstrings` (a String Catalog) | `values*/tie_strings.xml` and `xml/tie_locales_config.xml` |
| `icons/<app>.png` | `AppIcon.appiconset`, and one icon set for each badge | Launcher icons, badged icons for each build type, and the Play Store icon |

You commit the generated files. In CI, `tie check` stops with an error if a generated file does
not agree with its source, or if a person edited it manually.

tie works with:

- An iOS app, an Android app, or the two together.
- XcodeGen, Tuist, or an `.xcodeproj` file.
- A new project, or a project that you already have.

## Install

Install tie with Homebrew on macOS or Linux:

```sh
brew install davidamunga/tap/tie
```

Other methods:

- **mise:** `mise use -g github:davidamunga/tie`
- **Go 1.24 or later:** `go install github.com/davidamunga/tie/cmd/tie@latest`
- **Release files:** each [release](https://github.com/davidamunga/tie/releases) has archives for
  macOS, Linux and Windows, and `.deb`, `.rpm` and `.apk` packages.

Each release file has [build provenance](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations).
To make sure that a file is from this repository, use this command:

```sh
gh attestation verify <file> --repo davidamunga/tie
```

## Quick start

Do these steps at the root of your repository.

1. Find the apps and write `tie.json`:

   ```console
   $ tie init
   Wrote tie.json

     notes
       ios      com.example.notes            ios/Notes  (Debug, Release)
       android  com.example.notes            android/app  (debug .debug, release)

   Versions come from versions.json:
     notes: iOS 2.3.0, Android 2.3.0

   Next: tie sync, then tie doctor
   ```

2. Write the version files, the strings and the icons:

   ```sh
   tie sync
   ```

3. Find the project settings that stop the use of the files from tie:

   ```sh
   tie doctor
   ```

   Each item in the output gives the fix.

4. Commit the generated files and `.tie/manifest.json`.

5. Add `tie check` to CI. This example is for GitHub Actions:

   ```yaml
   # .github/workflows/tie.yml
   on: [push, pull_request]
   jobs:
     tie:
       runs-on: ubuntu-latest
       steps:
         - uses: actions/checkout@v7
         - uses: jdx/mise-action@v4
           with:
             mise_toml: |
               [tools]
               "github:davidamunga/tie" = "0"
         - run: tie check
   ```

To change the version of the two apps, use one command:

```console
$ tie bump minor
notes: iOS 2.4.0 (build 2004000), Android 2.4.0 (build 2004000)
  ✓ android/app/version.properties  updated
  ✓ ios/Notes/Version.xcconfig  updated
```

If a person edits a generated file, `tie check` shows the file and the command that corrects it:

```console
$ tie check
✗ ios/Notes/Version.xcconfig  edited: changed by hand since tie wrote it; edit the sources instead
  → run tie sync versions

1 problem to fix.
```

## Commands

| Command | Function |
|---|---|
| `tie init` | Finds the apps from their project files. Writes `tie.json`, and `versions.json` if it does not exist. If `tie.json` has apps for one platform only, it adds the apps of the other platform. With `--ios <path>` or `--android <path>`, it uses those projects (give the flag once for each project), or adds their apps to an existing `tie.json`. |
| `tie sync [versions\|strings\|icons]` | Writes the files of each platform from the sources: the version files, the strings and all the icon sizes. With no area, it writes all the areas in `tie.json`. |
| `tie bump major\|minor\|patch\|<version> [<app>]` | Changes a version in `versions.json`, then writes the version files. |
| `tie import versions\|strings\|icons` | Moves the current versions, strings or icons of the apps into the sources of tie. The strings keep their names. |
| `tie check` | Stops with an error if a generated file is missing, does not agree with its source, or has manual edits. |
| `tie doctor` | Shows the items that stop the use of tie in the repository, with the fix for each item. Also shows the lines that a build must have to use the versions from tie. |

`tie <command> --help` describes one command. `tie --version` shows the version of tie.

All commands accept these options:

- `--json` gives the output as JSON, for scripts and coding agents.
- `--config <path>` sets the `tie.json` file to use. The default is the nearest `tie.json`.
- `--verbose` writes the reason for each decision to stderr. For example, it shows the `tie.json`
  that tie uses, the projects that `tie init` finds, and the state of each file. The output on
  stdout does not change. `TIE_DEBUG=1` has the same effect.

## Rules that tie obeys

- **tie does not replace a file that it did not write.** It shows the file as foreign. To replace
  the file, use `--force`.
- **The same sources always give the same output.** The output has a sorted order. It has no
  timestamps and no absolute paths.
- **The output uses the format of each platform.** When you open `Tie.xcstrings` or
  `Contents.json` in Xcode, Xcode does not change the file.
- **Each problem shows the file and the fix.** If the problem is on one line, tie also shows the
  line.
- **Each part of `tie.json` is optional.** You can use tie for one platform, or for versions only.

## Documentation

The documentation is on the web at <https://davidamunga.github.io/tie/>, and in
[docs/guide/](docs/guide/README.md):

- [Set up tie](docs/guide/setup.md): how `tie init` finds the apps, and how to
  [adopt tie in a current project](docs/guide/setup.md#adopt-tie-in-a-current-project), one pull
  request at a time.
- [Versions](docs/guide/versions.md), [Strings](docs/guide/strings.md) and
  [Icons](docs/guide/icons.md): the sources, the generated files and how the apps use them.
- [Generated files and tie check](docs/guide/check.md): states, exit codes and output.
- [tie.json reference](docs/guide/reference.md): all the settings.
  `tie.schema.json` gives completion and checks in your editor.
- [CHANGELOG.md](CHANGELOG.md): the changes in each release.

## Use tie with saw

[saw](https://github.com/davidamunga/saw) shows the logs, the network requests and the crashes of
the app on a device. tie manages the repository. saw examines the app while it operates.

saw reads the app names and ids from `tie.json`. Thus, you do not need a `saw.json` file:

```sh
saw stream --app notes        # the logs of the app "notes" on the connected device or simulator
```

On Android, saw uses the id of the debug build, for example `com.example.notes.debug`. A
`saw.json` file that lists apps has priority over `tie.json`.

## Project status

The version of tie is less than 1.0. The format of `tie.json` can change between minor versions.
[CHANGELOG.md](CHANGELOG.md) tells you about each change.

The tests use real XcodeGen, Tuist, `.xcodeproj` and Gradle projects. CI builds these projects
with `xcodebuild` and Gradle.

## Contributions

Read [CONTRIBUTING.md](CONTRIBUTING.md) before you open an issue or a pull request. If a coding
agent does the work, the agent must also read [AGENTS.md](AGENTS.md).

To report a security problem, obey the procedure in [SECURITY.md](SECURITY.md).

## License

tie has the MIT license. Refer to [LICENSE](LICENSE). Each release archive includes
`THIRD_PARTY_NOTICES`, with the licenses of the Go modules in tie.
