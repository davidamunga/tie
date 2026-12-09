<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/tie-logo-dark.svg">
    <img src="docs/assets/tie-logo.svg" alt="tie" width="240">
  </picture>
</p>

<p align="center">
  <strong>One source for what your iOS app and Android app share.</strong><br>
  Versions, strings and icons, kept at the repo root and written into each platform's own files.
</p>

<p align="center">
  <a href="https://github.com/davidamunga/tie/actions/workflows/ci.yml"><img src="https://github.com/davidamunga/tie/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/davidamunga/tie" alt="Go version"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

---

A native iOS app and a native Android app for the same product must agree on many things: the
version number, every string in every language, the app icon. Usually each platform keeps its own
copy, and the two copies drift apart.

tie keeps one copy at the root of the repo. You edit that copy; tie writes `Version.xcconfig`,
`Tie.xcstrings`, `tie_strings.xml`, the asset catalog and the launcher icons from it, in the exact
format Xcode and Gradle use. In CI, `tie check` fails when a generated file is out of date or was
edited by hand.

| You edit | tie writes for iOS | tie writes for Android |
|---|---|---|
| `versions.json` | `Version.xcconfig` | `version.properties` |
| `strings/<locale>/*.json` ([i18next](https://www.i18next.com)) | `Tie.xcstrings` (a String Catalog) | `values*/tie_strings.xml`, `tie_locales_config.xml` |
| `icons/<app>.png` | `AppIcon.appiconset`, and badged sets for debug and beta builds | launcher icons, badged per build type, and the Play Store icon |

It works with one platform or both, with XcodeGen, Tuist or a plain `.xcodeproj`, and with a
project you already have.

## Quick start

Install tie:

```sh
brew install davidamunga/tap/tie
```

Or with [mise](https://mise.jdx.dev): `mise use -g github:davidamunga/tie`. With Go 1.24 or later:
`go install github.com/davidamunga/tie/cmd/tie@latest`. Each
[release](https://github.com/davidamunga/tie/releases) also has archives for macOS, Linux and
Windows, and `.deb`, `.rpm` and `.apk` packages, all with
[build provenance](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations):
`gh attestation verify <file> --repo davidamunga/tie`.

At the root of your repo, let tie find your apps:

```console
$ tie init
Wrote tie.json

  notes
    ios      com.example.notes            ios/Notes  (Debug, Release)
    android  com.example.notes            android/app  (debug .debug, release)

Versions come from versions.json:
  notes: iOS 2.3.0, Android 2.3.0

Next: tie versions, then tie doctor
```

Write each platform's files, then change a version in one place:

```console
$ tie versions bump notes minor
notes: iOS 2.4.0 (build 2004000), Android 2.4.0 (build 2004000)
  ✓ android/app/version.properties  updated
  ✓ ios/Notes/Version.xcconfig  updated
```

`tie strings` and `tie icons` do the same for strings and icons. `tie doctor` lists anything in
your projects that still stops tie's files from taking effect, such as a version set in a target's
build settings, with the fix for each.

Commit the generated files, and add `tie check` to CI:

```console
$ tie check
✗ ios/Notes/Version.xcconfig  edited: changed by hand since tie wrote it; edit the sources instead
  → run tie versions

1 problem to fix.
```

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
            "github:davidamunga/tie" = "0.1"
      - run: tie check
```

## Commands

| Command | What it does |
|---|---|
| `tie init` | Finds the apps by their project files and writes `tie.json` (and `versions.json`). `--add ios\|android` adds a platform later. |
| `tie versions` | Writes each app's version files. `bump`, `set`, `import` and `setup` change or adopt versions. |
| `tie strings` | Writes each platform's strings. `import` moves existing strings into `strings/`, keeping their names. |
| `tie icons` | Writes every icon size and the badged icons. `import` copies each app's current icon into `icons/`. |
| `tie doctor` | Lists what stops the repo from using tie, with the fix for each. |
| `tie check` | Fails when a generated file is missing, out of date or edited by hand. For CI. |

Every command takes `--json` (for scripts and coding agents) and `--config <path>`.

## What tie promises

- **It never overwrites a file it didn't write.** It reports such a file, and replaces it only
  with `--force`. `.tie/manifest.json` records every file tie wrote.
- **Same sources, same bytes.** Output is sorted and has no timestamps or absolute paths, so
  `tie check` is reliable.
- **Native formats, exactly.** Opening `Tie.xcstrings` or `Contents.json` in Xcode changes
  nothing. Android strings go to their own file beside your hand-written `strings.xml`.
- **Every problem names the file and the fix.**
- **Every part is optional.** A repo with one platform, or one that uses only tie's versions, is
  a full use of tie.

## Learn more

The [guide](docs/guide.md) covers everything in detail:

- [Versions](docs/guide.md#versions): build numbers, Changesets, build numbers from CI.
- [Strings](docs/guide.md#strings): placeholders, plurals, platform-only keys, and
  [moving existing strings to tie](docs/guide.md#moving-existing-strings-to-tie).
- [Icons](docs/guide.md#icons): badges, adaptive and themed icons, dark and tinted iOS icons.
- [Adopting tie in an existing project](docs/guide.md#adopting-tie-in-an-existing-project), one
  pull request at a time.
- [One platform now, the other later](docs/guide.md#one-platform-now-the-other-later) and
  [iOS and Android in separate repos](docs/guide.md#ios-and-android-in-separate-repos).
- [tie.json](docs/guide.md#tiejson): every setting. `tie.schema.json` gives your editor
  completion.

## Status

tie is new and not yet at 1.0: `tie.json` may still change between minor versions, and
[CHANGELOG.md](CHANGELOG.md) says how. Every command above works today, and is tested against
real XcodeGen, Tuist, `.xcodeproj` and Gradle projects.

tie is the companion to [saw](https://github.com/davidamunga/saw): tie manages the repo, saw
watches the running app.

## Contributing

Issues and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md), and
[AGENTS.md](AGENTS.md) if a coding agent does the work. Report security problems privately, as
[SECURITY.md](SECURITY.md) says.

## License

MIT. Release archives include `THIRD_PARTY_NOTICES` for the Go modules tie is built with.
