# tie

tie keeps what a native iOS app and a native Android app must agree on (strings, versions,
icons) in one place at the repo root, and writes each platform's files from it. It works with a
repo that has one platform or both, and with any iOS project generator: XcodeGen, Tuist or a plain
`.xcodeproj`.

tie is the companion to [saw](https://github.com/davidamunga/saw): tie manages the repo, saw
watches the running app.

## Status

This is the first release: `tie init`, `tie doctor` and `tie check`. Each next release adds one
command:

| Command | Writes |
|---|---|
| `tie versions` | `Version.xcconfig` and `version.properties` from one `versions.json` |
| `tie strings` | `.xcstrings` and `strings.xml` from i18next JSON |
| `tie icons` | every icon size, and debug/beta badged icons |

## Install

```sh
brew install davidamunga/tap/tie
```

or `go install github.com/davidamunga/tie/cmd/tie@latest`.

## Use

At the repo root:

```sh
tie init      # find the apps and write tie.json
tie doctor    # what stops this repo from using tie, and how to fix it
tie check     # in CI: fail when a generated file is out of date
```

`tie init` finds apps by their project files, not folder names: an `.xcodeproj`, XcodeGen's
`project.yml` or Tuist's `Project.swift`, and Gradle modules that apply the Android application
plugin. It reads each app's id and its build configurations, with their id suffixes. When it finds
more than one project for a platform, it asks you to pick one with `--ios <path>` or
`--android <path>`.

### One platform now, the other later

A repo with only an iOS app or only an Android app is fully supported. When you add the other
platform:

```sh
tie init --add android
```

### tie.json

```json
{
  "$schema": "https://github.com/davidamunga/tie/releases/latest/download/tie.schema.json",
  "version": 1,
  "apps": {
    "client": {
      "ios": {
        "id": "com.example.client",
        "path": "ios/Client",
        "assets": "ios/Client/Resources/Assets.xcassets",
        "configurations": { "Debug": { "idSuffix": ".debug" }, "Release": {} }
      },
      "android": {
        "id": "com.example.client",
        "path": "android/app",
        "buildTypes": { "debug": { "idSuffix": ".debug" }, "release": {} }
      }
    }
  }
}
```

Every path is relative to `tie.json`. A misspelled key is an error. The `$schema` line gives
editors completion and checking.

### Generated files

tie writes files, you commit them, and `tie check` fails in CI when one is out of date or was
edited by hand, naming each file and the command that fixes it. `.tie/manifest.json` (commit it
too) records what tie wrote. tie never replaces a file it didn't write, unless you pass `--force`.

Every command takes `--json` for scripts and coding agents, and `--config <path>`.

## License

MIT
