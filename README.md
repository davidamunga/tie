# tie

tie keeps what a native iOS app and a native Android app must agree on (strings, versions,
icons) in one place at the repo root, and writes each platform's files from it. It works with a
repo that has one platform or both, and with any iOS project generator: XcodeGen, Tuist or a plain
`.xcodeproj`.

tie is the companion to [saw](https://github.com/davidamunga/saw): tie manages the repo, saw
watches the running app.

## Status

`tie init`, `tie doctor`, `tie check`, `tie versions` and `tie strings` work today. Next:
`tie icons`, which writes every icon size and debug/beta badged icons.

## Install

```sh
brew install davidamunga/tap/tie
```

or `go install github.com/davidamunga/tie/cmd/tie@latest`.

## Use

At the repo root:

```sh
tie init      # find the apps, write tie.json and versions.json from their current versions
tie versions  # write each app's Version.xcconfig and version.properties
tie doctor    # what stops this repo from using tie, and how to fix it
tie check     # in CI: fail when a generated file is out of date
```

`tie init` finds apps by their project files, not folder names: an `.xcodeproj`, XcodeGen's
`project.yml` or Tuist's `Project.swift`, and Gradle modules that apply the Android application
plugin. It reads each app's id and its build configurations, with their id suffixes. When it finds
more than one project for a platform, it asks you to pick one with `--ios <path>` or
`--android <path>`.

### Versions

Each app has one version per platform, in `versions.json`:

```json
{
  "client": { "ios": "1.4.0", "android": "1.4.0" }
}
```

or, in a repo that uses [Changesets](https://github.com/changesets/changesets), in
`versions/<app>-<platform>/package.json` (`"versions": { "source": "changesets" }` in tie.json;
`tie init` picks it when those files exist).

```sh
tie versions                          # write the files from versions.json
tie versions bump client minor        # 1.4.0 → 1.5.0, then write the files
tie versions set client 2.0.0 --platform ios
tie versions setup                    # the one-time steps that make the builds use tie's files
```

tie writes `Version.xcconfig` (`MARKETING_VERSION`, `CURRENT_PROJECT_VERSION`) beside each iOS
app and `version.properties` (`versionName`, `versionCode`) in each Android app module. The build
number is `major*1000000 + minor*1000 + patch`, so it always goes up with the version. CI can give
its own when it builds, without changing a file:

```sh
xcodebuild archive ... CURRENT_PROJECT_VERSION=$BUILD_NUMBER
./gradlew bundleRelease -Ptie.versionCode=$BUILD_NUMBER
```

A version set anywhere else silently wins over tie's: a target's build settings in the
`.xcodeproj`, `project.yml` (and its target templates) or `Project.swift`, a literal in
`Info.plist`, an `.xcconfig` the target includes, `versionCode`/`versionName` in `build.gradle`,
or a convention plugin in `build-logic`. `tie check` fails on each one, with the line and the fix.
App extensions are checked with their app, since their version must match it.

### Strings

One set of strings for both platforms, in [i18next](https://www.i18next.com) v4 JSON (the
format web apps use), a folder per locale and a file per area:

```
strings/
  en-US/calls.json        {"calls": {"title": "Calls", "room": {"joined": "{{name}} joined"}}}
  pl/calls.json           only the keys it translates; the rest fall back to en-US
  comments/calls.json     {"calls.title": "The tab's title"}: for translators
  keys/android.json       {"calls.title": "calls_tab_title"}: a name other than calls_title
  keys/ios.json           {"calls.title": "Calls"}: an iOS key other than calls.title
```

```json
"strings": {
  "source": "strings",
  "base": "en-US",
  "ios": { "out": "ios/Shared/Resources" },
  "android": { "out": "android/ui/src/main/res" }
}
```

`tie strings` writes:

- iOS: `Tie.xcstrings`, a String Catalog with every locale, plural and comment. Xcode saves it
  exactly as tie writes it, so opening it changes nothing. Code reads it with
  `tableName: "Tie"` (`"table"` and `"format": "strings"` change the name and the format).
  `ios.infoPlist.NSCameraUsageDescription` and its like go to each app's `InfoPlist.xcstrings`.
- Android: `values*/tie_strings.xml` (`values-pt-rBR`, `values-b+zh+Hans`), beside any
  hand-written `strings.xml`, and `xml/tie_locales_config.xml` for the per-app language
  setting. `calls.room.joined` is `R.string.calls_room_joined`.

`{{name}}` is `%1$@` on iOS and `%1$s` on Android; `{{count}}` is a number, and picks a
plural's form (`files_one`, `files_few`, `files_other`). Keys under `ios.` go only to iOS,
`android.` only to Android. A source error (a placeholder a translation drops, a plural with
no `_other`, two keys with the same Android name) stops `tie strings` and fails `tie check`,
naming the file and the key.

#### Moving existing strings to tie

```sh
tie strings import --area settings
```

reads the app's `strings.xml` and `Localizable.xcstrings` (or `--android`/`--ios` files) into
`strings/`, keeping each string's name, so `R.string.save_note` and `Text("Save")` still
work. With both platforms, it first writes `strings/import-report.json`, which pairs the
strings both apps have (by their text). Check it, then run the same command with `--accept`.
Imported strings leave the hand-written Android files. iOS code must add
`tableName: "Tie"`; import lists those strings. String arrays, styled (HTML) and
untranslatable strings, and iOS strings with a number placeholder, stay where they are.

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
