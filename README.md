# tie

tie keeps what a native iOS app and a native Android app must agree on (strings, versions,
icons) in one place at the repo root, and writes each platform's files from it. It works with a
repo that has one platform or both, and with any iOS project generator: XcodeGen, Tuist or a plain
`.xcodeproj`.

tie is the companion to [saw](https://github.com/davidamunga/saw): tie manages the repo, saw
watches the running app.

## Status

`tie init`, `tie doctor`, `tie check`, `tie versions`, `tie strings` and `tie icons` work
today.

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
plugin. It reads each app's id and its build configurations, with their id suffixes, and build
types a convention plugin in `build-logic/` or `buildSrc/` declares. When it finds more than one
project for a platform, it asks you to pick one with `--ios <path>` or `--android <path>`. Sources
already in the repo are used as they are: `versions.json` or Changesets' `versions/`, i18next
strings in `strings/`, `i18n/` or `locales/`, and icons in `icons/`.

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

### Icons

One square PNG per app, 1024×1024 (512 is enough for an Android-only app), and the badges that
tell builds apart on a device:

```
icons/
  client.png              the icon
  client/dark.png         optional: iOS's dark and tinted icons
  client/tinted.png
  client/foreground.png   optional: Android's adaptive icon layers, 432×432 (108dp at xxxhdpi),
  client/background.png   with monochrome.png for themed icons
```

```json
"icons": {
  "source": "icons",
  "badges": {
    "debug":    { "label": "debug", "color": "#B42318" },
    "internal": { "label": "beta",  "color": "#FEC84D" }
  }
}
```

and in each app, `"configurations": {"Debug": {"badge": "debug"}}` on iOS and
`"buildTypes": {"debug": {"badge": "debug"}}` on Android. `tie icons` writes:

- iOS: `AppIcon.appiconset` in the app's asset catalog (`apps.<app>.ios.assets`), and one set
  per badge, `AppIcon-Debug`, `AppIcon-Internal`. Each configuration picks its set with
  `ASSETCATALOG_COMPILER_APPICON_NAME`; `tie check` fails, with the fix, until it does.
- Android: a badged icon in `src/<buildType>/res`. When the app has its own adaptive icon
  (usually a vector drawable), tie keeps it and lays the badge over its foreground and
  monochrome layers, so a themed icon shows the badge too. With `foreground.png`, tie writes the
  adaptive icon. The 48dp PNG mipmaps are written only when `minSdk` is under 26, as devices on
  26 and up use the adaptive icon. And `play-store-icon.png` (512×512) for the Play Console.

The badge is a band across the icon's foot, inside the area every launcher mask shows, with
white or black text, whichever reads at 4.5:1 or better on the band's colour.

`tie icons import` copies each app's current icon into `icons/` (iOS's 1024 icon, or Android's
Play Store icon or largest launcher icon) and takes over the icon files, removing the ones tie's
replace (a `ic_launcher.webp` beside tie's `ic_launcher.png` would fail the build).

### Adopting tie in an existing project

Each step is a pull request of its own, and `tie check` passes after each one.

1. `tie init`: tie.json and versions.json from the projects' current values. `tie check` then
   names each place that still sets a version (a `MARKETING_VERSION` build setting, a
   `versionCode` in Gradle).
2. `tie versions setup` lists what to change in each project; do it, then `tie versions`.
3. `tie strings import`: your strings move to `strings/`, and tie writes them to its own files
   (`Tie.xcstrings`, `values/tie_strings.xml`) beside yours. Resource names don't change, so the
   code builds as it is.
4. `tie icons import`, then add `icons.badges`. If the project draws its own badges (a script, or
   a badge layer in the adaptive icon), remove them, or debug builds show two.
5. `tie check` in CI.

`tie doctor` reports what's left at any step, with the fix; `tie doctor --json` is the same list
for a coding agent. Every block of tie.json is optional, so a repo can stop after any step: one
that has its own strings pipeline can still take tie's versions and icons. Remove a block and
`tie check` lists the files tie wrote for it; its command deletes them.

### One platform now, the other later

A repo with only an iOS app or only an Android app is fully supported. When you add the other
platform:

```sh
tie init --add android
```

Then add its version to versions.json and run tie's commands: the strings you already have appear
on the new platform at once.

### iOS and Android in separate repos

Put strings, icons and versions.json in a repo both apps check out (a git submodule at `shared/`,
say), and give each repo a one-platform tie.json whose sources point into it:

```json
{
  "version": 1,
  "apps": { "notes": { "ios": { "id": "com.example.notes", "path": "Notes" } } },
  "strings": { "source": "shared/strings", "base": "en-US", "ios": { "out": "Notes/Resources" } },
  "icons": { "source": "shared/icons" },
  "versions": { "source": "shared/versions.json" }
}
```

versions.json keeps both platforms' versions; a repo bumps its own and leaves the other's as it is.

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

## Contributing

Issues and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md), and
[AGENTS.md](AGENTS.md) if a coding agent does the work. Report security problems privately, as
[SECURITY.md](SECURITY.md) says.

## License

MIT. Release archives include `THIRD_PARTY_NOTICES` for the Go modules tie is built with.
