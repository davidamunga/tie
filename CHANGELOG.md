# Changelog

All notable changes to this project will be documented in this file.

## 0.3.0 (2026-12-14)
### Minor Changes
- In a terminal, tie colours the marks in its output: ✓ green, ✗ red, ! yellow, and the → fix
  lines cyan. Output to a file or a pipe, `--json`, and `NO_COLOR=1` stay plain.
- `tie init` takes `--ios` and `--android` more than once, to use several projects for a platform.
  With a tie.json, `tie init --ios <path>` or `--android <path>` adds that project's apps. When a
  platform has no app, `tie init` names the projects it skipped in `build/` and `vendor/` folders,
  or more than 5 folders down, with the command that uses them.

## 0.2.0 (2026-12-10)
### Minor Changes
- New commands, fewer of them. `tie sync` writes every area (versions, strings, icons) in one run, or the areas you name, and replaces `tie versions`, `tie strings` and `tie icons`. `tie bump minor` (or `major`, `patch`, or a version like `2.4.0`) replaces `tie versions bump` and `tie versions set`. `tie import versions|strings|icons` replaces the three `import` commands. `tie doctor` now also shows the lines a build needs to use tie's versions, in place of `tie versions setup`. `tie init` run again adds the other platform's apps, in place of `tie init --add`, and points to `tie import` when the projects have their own strings or icons. `tie --version` replaces `tie version`, and `tie <command> --help` describes one command. The old commands stop with a message that names their replacement. The "don't edit" header of generated strings and version files now names the new commands, so run `tie sync` once after you upgrade; until then, `tie check` reports those files as stale.
- Every command takes `--verbose`, or reads `TIE_DEBUG=1`, and then prints on stderr, in the same line format as saw, why it did what it did: which `tie.json` it used, which projects `tie init` found or skipped, where it read each current version and id or why it couldn't, and for each file whether it exists, is in the manifest, matches the sources or was edited by hand. With `--json`, these lines are JSON with saw's field names (`message`, and a lowercase `level`), so one `jq` filter reads the logs of both tools. Normal output on stdout does not change.

### Patch Changes
- `tie init` prints the `tie.json` it wrote relative to the repo root ("Wrote tie.json"), like every other path tie prints, instead of its absolute path.
- Fix: on Windows, `tie import icons` (`tie icons import` before 0.2.0) failed with "The system cannot find the path specified" when `icons/` didn't exist yet. It now creates the folder.

## 0.1.0

The first release: versions, strings and icons for iOS and Android apps, from one source at the repo root.

- `tie init` finds the iOS and Android apps in a repo by their project files (an `.xcodeproj`, XcodeGen's `project.yml`, Tuist's `Project.swift`, Gradle modules that apply the Android application plugin) and writes `tie.json`, for one platform or both. `tie init --add ios|android` adds the other platform later. `tie doctor` checks `tie.json` and the paths in it, and `tie check` is ready for CI. Every command takes `--json`.

- `tie versions`: one version per app and platform, from `versions.json` or Changesets' `versions/<app>-<platform>/package.json`, written to `Version.xcconfig` and `version.properties`. The build number is `major*1000000 + minor*1000 + patch`; CI can override it with `CURRENT_PROJECT_VERSION=` or `-Ptie.versionCode=`. `bump`, `set`, `import` and `setup` subcommands. `tie init` imports the current versions, and `tie check` and `tie doctor` find versions set elsewhere that override tie's: target build settings (`.xcodeproj`, XcodeGen with target templates, Tuist), `Info.plist` literals, included `.xcconfig` files, Gradle literals and convention plugins. App extensions are checked with their app.

- `tie strings`: one set of strings for both platforms, in i18next v4 JSON (`strings/<locale>/<area>.json`), written to a String Catalog (`Tie.xcstrings`, byte for byte as Xcode saves it; or `.strings` and `.stringsdict`) and to `values*/tie_strings.xml` beside hand-written strings, with plurals, translator comments, `InfoPlist.xcstrings` for `ios.infoPlist.*` keys and `tie_locales_config.xml`. Placeholders are numbered per platform; `keys/android.json` and `keys/ios.json` name a key differently. `tie strings import` moves existing `strings.xml`, `.xcstrings` and `.strings` into the source, keeping each string's name; with both platforms it proposes which strings are the same (`import-report.json`) and merges them with `--accept`. `tie check` fails on source errors and on a base locale that isn't the iOS project's development region; `tie doctor` also warns about locales missing from the Xcode project, a table it doesn't reference and a missing `android:localeConfig`.

- `tie icons`: every app icon from one square PNG per app (`icons/<app>.png`): iOS's single-size `AppIcon.appiconset`, with dark and tinted icons from `icons/<app>/dark.png` and `tinted.png`; Android's launcher icons below API 26, its adaptive icon from `foreground.png`, `background.png` and `monochrome.png`, and a 512×512 Play Store icon. Badges (`icons.badges`, picked per Xcode configuration and Gradle build type) draw a labelled band on the icon: an `AppIcon-<Badge>.appiconset` per badge on iOS, and on Android the app's own adaptive icon with the badge laid over its foreground and monochrome layers, in `src/<buildType>/res`. `tie icons import` copies each app's current icon into `icons/` and takes over its icon files. `tie check` fails when a configuration doesn't build its icon set; `tie doctor` warns about a missing `android:icon` and a badged build type Gradle doesn't declare. PNGs that differ only by rounding (drawn on another machine) no longer fail `tie check`.

- Adopting tie in existing repos. `tie init` uses the sources a repo already has: strings in `strings/`, `i18n/` or `locales/`, icons in `icons/` and an existing `versions.json`; and it reads build types a convention plugin in `build-logic/` or `buildSrc/` declares. `tie init --add` points the strings block at the new platform's app. A `versions.json` shared by an iOS repo and an Android repo may name a platform this repo doesn't have: tie keeps that version and writes it back unchanged. Removing a block from tie.json no longer leaves its files behind unnoticed: `tie check` lists them and the block's command deletes them. Fixes: XcodeGen `configFiles` written as a one-line mapping (`{Debug: …, Release: …}`, the form tie's own fix suggests) were not read; the error for an `ios.infoPlist` key names the Info.plist key to rename it to; "1 keys fall back" reads "1 key falls back".
