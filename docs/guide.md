# tie guide

This guide gives all the sources, commands and settings of tie. For a short introduction and the
installation procedure, refer to the [README](../README.md).

- [Concepts](#concepts)
- [How tie finds the apps](#how-tie-finds-the-apps)
- [Versions](#versions)
- [Strings](#strings)
- [Icons](#icons)
- [Adopt tie in a current project](#adopt-tie-in-a-current-project)
- [Add a second platform](#add-a-second-platform)
- [iOS and Android in different repositories](#ios-and-android-in-different-repositories)
- [tie.json reference](#tiejson-reference)
- [Generated files and tie check](#generated-files-and-tie-check)

## Concepts

tie uses these terms:

| Term | Meaning |
|---|---|
| Source | A file that you edit: `tie.json`, `versions.json`, the files in `strings/` and the files in `icons/`. |
| Generated file | A file that tie writes from the sources. Do not edit a generated file. |
| Manifest | `.tie/manifest.json`. It records each generated file, the command that wrote it, and its hash. |
| App | One product, with an iOS app, an Android app, or the two. `tie.json` gives each app a name, for example `notes`. |
| Foreign file | A file at an output path that tie did not write. tie does not replace a foreign file unless you use `--force`. |

All paths in `tie.json` are relative to the folder of `tie.json`. tie shows all paths relative to
the root of the repository.

## How tie finds the apps

`tie init` finds the apps from their project files. It does not use the names of the folders.

| Platform | Project files that tie reads |
|---|---|
| iOS | An `.xcodeproj` file, an XcodeGen `project.yml` file, or a Tuist `Project.swift` file. |
| Android | Gradle modules that apply the Android application plugin. |

For each app, `tie init` reads these values:

- The bundle ID or the application ID.
- The iOS build configurations and the Android build types, with their ID suffixes.
- The build types from a convention plugin in `build-logic/` or `buildSrc/`.

tie searches up to 5 folders below the root. It does not search these folders:

- Dependencies and caches: `node_modules`, `Pods`, `Carthage`, `DerivedData`, `Tuist` and
  hidden folders.
- Build output and vendored code: `build`, `Build` and `vendor`.

If a platform has no app, `tie init` looks in `build`, `Build`, `vendor` and the folders below
the depth limit. It names each project that it finds there, with the command that uses it.

To select the projects yourself, use `--ios <path>` and `--android <path>`. A path is a folder
or a project file. Give the flag one time for each project:

```sh
tie init --ios apps/client --ios apps/admin --android droid
```

If tie finds more than one project for a platform, it stops. Use the flags to select the
projects.

To add a project later, run `tie init` with `--ios <path>` or `--android <path>` again. tie adds
the apps of that project to `tie.json`. It does not change the apps that `tie.json` has.

If the repository already has sources, `tie init` uses them. tie looks for these sources:

- `versions.json`, or the `versions/` folder of Changesets.
- i18next strings in `strings/`, `i18n/` or `locales/`.
- Icons in `icons/`.

To see the result without a change to the files, use `tie init --dry-run`.

## Versions

### The version source

`versions.json` contains one version for each platform of each app:

```json
{
  "notes": { "ios": "2.4.0", "android": "2.4.0" }
}
```

If your repository uses [Changesets](https://github.com/changesets/changesets), tie can read the
versions from `versions/<app>-<platform>/package.json`. To use this source, set
`"versions": { "source": "changesets" }` in `tie.json`. `tie init` sets this value if these files
exist.

### Commands

```sh
tie sync versions                  # Write the version files from versions.json.
tie bump minor notes               # Change 2.4.0 to 2.5.0, then write the files.
tie bump 3.0.0 notes --platform ios # Set the iOS version only.
tie import versions                # Read the current versions from the projects.
tie doctor                         # Show the project changes that are necessary.
```

If the repository has only one app, you can omit the app name.

### The generated files

| Platform | File | Values |
|---|---|---|
| iOS | `Version.xcconfig`, in the folder of each app | `MARKETING_VERSION`, `CURRENT_PROJECT_VERSION` |
| Android | `version.properties`, in each app module | `versionName`, `versionCode` |

tie calculates the build number from the version with this formula:

```
major × 1000000 + minor × 1000 + patch
```

For example, version 2.4.0 has the build number 2004000. A new version always has a larger build
number.

### Connect the builds to the version files

Xcode and Gradle do not read the version files until you connect them. If you do not connect
them, the build uses a different version, and no tool tells you. `tie doctor` shows the lines
for each app, with the paths of your repository. This section shows the same lines.

On iOS, make `Version.xcconfig` the base configuration file of the app target, for each build
configuration:

| Project | Change |
|---|---|
| `.xcodeproj` | Add `Version.xcconfig` to the project, with no target. Then select the project (not the target), and open the **Info** tab. Under **Configurations**, expand each configuration, and set **Based on Configuration File** of the app target to `Version.xcconfig`. The menu shows only the files that are in the project. |
| XcodeGen | In `project.yml`, add `configFiles: {Debug: Notes/Version.xcconfig, Release: Notes/Version.xcconfig}` to the target. |
| Tuist | In `Project.swift`, add `settings: .settings(configurations: [.debug(name: "Debug", xcconfig: "Notes/Version.xcconfig"), .release(name: "Release", xcconfig: "Notes/Version.xcconfig")])` to the target. |
| A target that has an `.xcconfig` file | Add `#include "Version.xcconfig"` to that file, with the path from that file. |

The `Info.plist` of the app must use `$(MARKETING_VERSION)` and `$(CURRENT_PROJECT_VERSION)`. A
new Xcode project does this. `tie check` shows a literal version in `Info.plist`.

On Android, read `version.properties` in the `build.gradle.kts` file of the app module:

```kotlin
// tie: the version comes from version.properties, which tie sync writes.
val tieVersion = file("version.properties").readLines()
    .filter { "=" in it && !it.startsWith("#") }
    .associate { it.substringBefore("=").trim() to it.substringAfter("=").trim() }

android {
    defaultConfig {
        versionName = tieVersion.getValue("versionName")
        versionCode = (findProperty("tie.versionCode") as String?)?.toInt()
            ?: tieVersion.getValue("versionCode").toInt()
    }
}
```

For a `build.gradle` file in Groovy, use these lines:

```groovy
// tie: the version comes from version.properties, which tie sync writes.
def tieVersion = new Properties()
file('version.properties').withInputStream { tieVersion.load(it) }

android {
    defaultConfig {
        versionName tieVersion.getProperty('versionName')
        versionCode((findProperty('tie.versionCode') ?: tieVersion.getProperty('versionCode')).toInteger())
    }
}
```

### Release one app alone

The iOS app and the Android app can have different versions. For example, to release a fix for
Android only:

```sh
tie bump patch notes --platform android   # iOS stays at 2.4.0. Android changes to 2.4.1.
```

`tie check` continues to pass, because each version file agrees with `versions.json`. The next
`tie bump minor` or `tie bump major` without `--platform` gives the two apps the same version
again. For example, iOS 2.4.0 and Android 2.4.1 both change to 2.5.0.

### Build numbers from CI

CI can set a different build number when it builds the app. This does not change a file. Thus,
`tie check` continues to pass:

```sh
xcodebuild archive ... CURRENT_PROJECT_VERSION=$BUILD_NUMBER
./gradlew bundleRelease -Ptie.versionCode=$BUILD_NUMBER
```

### Other version settings

A version that a project sets in a different location overrides the version from tie. Xcode and
Gradle do not tell you about it. `tie check` finds a version in these locations:

- The build settings of a target in the `.xcodeproj` file.
- `project.yml`, and its target templates.
- `Project.swift`.
- A literal value in `Info.plist`.
- An `.xcconfig` file that the target includes.
- `versionCode` or `versionName` in `build.gradle` or `build.gradle.kts`.
- A convention plugin in `build-logic/`.

For each location, `tie check` shows the file, the line and the fix.

tie also examines app extensions with their app, because the version of an extension must agree
with the version of its app.

## Strings

### The string source

tie reads strings in [i18next](https://www.i18next.com) v4 JSON format. Web apps also use this
format. The `strings/` folder has one folder for each locale, and one file for each area of the app:

```
strings/
  en-US/calls.json        {"calls": {"title": "Calls", "room": {"joined": "{{name}} joined"}}}
  pl/calls.json           Polish. Each key that is missing uses the en-US text.
  comments/calls.json     {"calls.title": "The title of the tab"}: comments for translators.
  keys/android.json       {"calls.title": "calls_tab_title"}: a different Android resource name.
  keys/ios.json           {"calls.title": "Calls"}: a different iOS key.
```

The base locale (`en-US` in this example) must contain all the keys. Each other locale contains
only the keys that it translates.

Add a `strings` block to `tie.json`:

```json
"strings": {
  "source": "strings",
  "base": "en-US",
  "ios": { "out": "ios/Shared/Resources" },
  "android": { "out": "android/ui/src/main/res" }
}
```

### The generated files for iOS

`tie sync` writes `Tie.xcstrings`, a String Catalog with all the locales, plurals and comments.

- tie writes the file in the format that Xcode uses. When you open the file in Xcode, Xcode does
  not change it.
- Your code must read the strings from the `Tie` table, for example
  `String(localized: "calls.title", table: "Tie")`.
- To change the name of the table, set `strings.ios.table`.
- To write `.strings` and `.stringsdict` files, set `strings.ios.format` to `"strings"`.

Keys that start with `ios.infoPlist.` go into the `InfoPlist.xcstrings` file of each app. Use
these keys for `Info.plist` text, for example `ios.infoPlist.NSCameraUsageDescription`.

### The generated files for Android

`tie sync` writes these strings files:

- `values*/tie_strings.xml`, for example `values-pt-rBR/tie_strings.xml` and
  `values-b+zh+Hans/tie_strings.xml`. tie does not change your `strings.xml` files.
- `xml/tie_locales_config.xml`, for the per-app language setting of Android 13 and later.

tie changes each dot in a key to an underscore. The key `calls.room.joined` becomes
`R.string.calls_room_joined`. To use a different name, add the key to `keys/android.json`.

### Placeholders and plurals

Write the variables of a string as i18next placeholders:

```json
{
  "app": {
    "greeting": "Hello, {{name}}!",
    "invite": "{{name}} invited you to {{list}}",
    "notes_one": "{{count}} note",
    "notes_other": "{{count}} notes"
  }
}
```

`tie sync` changes each placeholder to the format of each platform:

| i18next | iOS | Android |
|---|---|---|
| `Hello, {{name}}!` | `Hello, %1$@!` | `Hello, %1$s!` |
| `{{name}} invited you to {{list}}` | `%1$@ invited you to %2$@` | `%1$s invited you to %2$s` |
| `{{count}} notes` | A plural, `%1$lld notes` | `<plurals>`, `%1$d notes` |

These rules apply to placeholders:

- `{{count}}` is a number. It also selects the plural form. Use the i18next plural suffixes, for
  example `notes_one`, `notes_few` and `notes_other`. Each plural must have an `_other` form.
- All other placeholders are text. To show a price or a date, format the value in the app, and
  then give the text.
- tie gives each placeholder the number of its first position in the base text. Give the values
  in that order. In the `invite` example, give the name first and the list second.
- A translation can put the placeholders in a different order. The numbers do not change, so the
  values go into the correct positions. For example, `{{list}} : {{name}} vous a invité` becomes
  `%2$s : %1$s vous a invité`.

#### Use the strings on iOS

The key stays the same, and the table is `Tie`:

```swift
let greeting = String.localizedStringWithFormat(String(localized: "app.greeting", table: "Tie"), name)
let invite = String.localizedStringWithFormat(String(localized: "app.invite", table: "Tie"), name, listName)
let notes = String.localizedStringWithFormat(String(localized: "app.notes", table: "Tie"), count)

Text(invite) // SwiftUI
```

Use `String.localizedStringWithFormat`, not `String(format:)`. `String(format:)` uses the plural
rules of English. In languages with more plural forms, it then shows the wrong form. For example,
in Polish it shows `5 notatki` in place of `5 notatek`.

Do not use string interpolation in the key, for example `Text("app.invite \(name)")`. Swift then
looks for the key `app.invite %@`, and that key does not exist.

#### Use the strings on Android

The resource name has underscores in place of dots:

```kotlin
getString(R.string.app_invite, name, listName)
resources.getQuantityString(R.plurals.app_notes, count, count)

// Jetpack Compose
stringResource(R.string.app_invite, name, listName)
pluralStringResource(R.plurals.app_notes, count, count)
```

For a plural, give `count` two times: the first selects the plural form, and the second goes into
`{{count}}`.

### Special characters

Write the text as it shows in the app. tie escapes the characters for each platform:

| You write | Android | iOS |
|---|---|---|
| `Don't` | `Don\'t` | `Don't` |
| `"this"` | `\"this\"` | `"this"` |
| `&` and `<b>` | `&amp;` and `&lt;b&gt;` | `&` and `<b>` |
| `100%` in a string with a placeholder | `100%%` | `100%%` |

Do not escape the characters in `strings/`. If you do, the app shows the escape characters.

### Missing translations

If a locale does not translate a key, the app shows the text of the base locale. `tie sync` shows
the keys that use the base text:

```
! strings/fr: 1 key falls back to en-US (app.title)
```

This is a warning, not an error. `tie check` continues to pass.

### Comments for translators

Put a comment for each key in `comments/<area>.json`. tie writes the comment into the `comment`
field of the key in `Tie.xcstrings`, and into an XML comment above the string in
`tie_strings.xml`. Translators and translation tools see the comment on the two platforms.

### i18next features that tie does not support

These features stop `tie sync` with an error that names the file and the key:

- Nesting, for example `$t(app.save)`. Write the full text in each key.
- Format hints, for example `{{name, uppercase}}` or `{{price, currency}}`. Format the value in
  the app, and then give the text.

### Add a language

1. Make a folder for the locale in `strings/`, for example `strings/de/`, with the keys that you
   translate. The other keys use the text of the base locale.
2. Run `tie sync strings`. tie adds the language to `Tie.xcstrings`, writes
   `values-de/tie_strings.xml`, and adds the locale to `tie_locales_config.xml`.
3. Run `tie doctor`. It shows the project changes that remain:
   - On Android, `<application>` in `AndroidManifest.xml` must have
     `android:localeConfig="@xml/tie_locales_config"`. Then the per-app language setting of
     Android 13 and later shows the language. You do this one time.
   - On iOS, the app contains the language after the next build, and you do not have to change
     the project. But the Xcode editor shows the language only if the project has it. To add it,
     select the project, open the **Info** tab, and add the language under **Localizations**. An
     XcodeGen project adds the language when you generate it again.

### Platform-only keys

- Keys that start with `ios.` go to iOS only.
- Keys that start with `android.` go to Android only.

### Errors in the source

These errors stop `tie sync` and make `tie check` fail:

- A translation does not contain a placeholder of the base text.
- A plural does not have an `_other` form.
- Two keys have the same Android resource name.

The error shows the file and the key.

### Move current strings to tie

To move the current strings of an app into `strings/`, use this procedure:

1. Run the import command. The `--area` option sets the name of the file in each locale folder:

   ```sh
   tie import strings --area settings
   ```

   tie reads the `strings.xml` files and `Localizable.xcstrings`. To read different files, use
   `--android <strings.xml>` or `--ios <file>`.

2. If the repository has the two platforms, tie writes `strings/import-report.json`. This report
   shows the pairs of strings that have the same text on the two platforms. Examine the report.

3. Run the command again with `--accept`:

   ```sh
   tie import strings --area settings --accept
   ```

Each string keeps its name. Thus, `R.string.save_note` and `Text("Save")` continue to operate.

After the import, these changes occur:

- tie removes the imported strings from your Android `strings.xml` files.
- On iOS, your code must read the imported strings from the `Tie` table. The output of the import
  shows these strings.

The import does not move these strings:

- Android string arrays.
- Android strings with HTML styles.
- Android strings with `translatable="false"`.
- iOS strings with a number placeholder.

## Icons

### The icon source

Supply one square PNG file for each app. The file must be 1024 × 1024 pixels. For an app with only
Android, 512 × 512 pixels is sufficient.

```
icons/
  notes.png               The icon of the app.
  notes/dark.png          Optional: the dark icon for iOS.
  notes/tinted.png        Optional: the tinted icon for iOS.
  notes/foreground.png    Optional: the foreground layer of the Android adaptive icon.
  notes/background.png    Optional: the background layer of the Android adaptive icon.
  notes/monochrome.png    Optional: the monochrome layer, for Android themed icons.
```

The Android layers must be 432 × 432 pixels (108 dp at xxxhdpi).

### Badges

A badge is a colored band with a label at the bottom of the icon. Badges show the build type of an
app on a device. Define the badges in `tie.json`:

```json
"icons": {
  "source": "icons",
  "badges": {
    "debug":    { "label": "debug", "color": "#B42318" },
    "internal": { "label": "beta",  "color": "#FEC84D" }
  }
}
```

Then, give each build a badge:

- iOS: `"configurations": { "Debug": { "badge": "debug" } }`
- Android: `"buildTypes": { "debug": { "badge": "debug" } }`

tie puts the band in the area that all launcher masks show. The text is white or black. tie selects
the color that gives a contrast ratio of 4.5:1 or more on the color of the band.

### The generated files for iOS

`tie sync` writes these icon files in the asset catalog of the app (`apps.<app>.ios.assets`):

- `AppIcon.appiconset`.
- One icon set for each badge, for example `AppIcon-Debug` and `AppIcon-Internal`.

Each build configuration must select its icon set with the `ASSETCATALOG_COMPILER_APPICON_NAME`
build setting. If a configuration does not select the correct icon set, `tie check` fails and shows
the fix.

### The generated files for Android

`tie sync` writes these icon files:

- A badged icon in `src/<buildType>/res` for each build type with a badge.
- `play-store-icon.png` (512 × 512 pixels) for the Play Console.

tie writes the adaptive icon as follows:

- If the app has its own adaptive icon, tie keeps it. Usually, this icon is a vector drawable. tie
  puts the badge on the foreground layer and on the monochrome layer. Thus, a themed icon also
  shows the badge.
- If `foreground.png` exists, tie writes the adaptive icon from the layers.

tie writes the 48 dp PNG mipmaps only if `minSdk` is less than 26. Devices with API level 26 or
more use the adaptive icon.

### Move a current icon to tie

`tie import icons` copies the current icon of each app into `icons/`:

- From iOS, tie copies the 1024 × 1024 icon.
- From Android, tie copies the Play Store icon. If there is no Play Store icon, tie copies the
  largest launcher icon.

tie then removes the icon files that its own files replace. For example, an `ic_launcher.webp` file
and an `ic_launcher.png` file in the same folder cause a build error.

## Adopt tie in a current project

Do each step in a different pull request. After each step, `tie check` passes.

1. Run `tie init`. tie writes `tie.json` and `versions.json` with the current values of the
   projects. Then `tie check` shows each location that sets a version, for example a
   `MARKETING_VERSION` build setting or a `versionCode` in Gradle.

2. Run `tie doctor`. Do the changes that it shows in each project. Then run
   `tie sync versions`.

3. Run `tie import strings`. tie moves your strings into `strings/`. tie writes them to its own
   files (`Tie.xcstrings` and `values/tie_strings.xml`). The resource names do not change, thus
   you can build the code without changes.

4. Run `tie import icons`, then add `icons.badges` to `tie.json`. If the project adds its own
   badges with a script or an adaptive icon layer, remove them. If you do not remove them, debug
   builds show two badges.

5. Add `tie check` to CI.

`tie doctor` shows the items that remain at each step, with the fix for each item. For a coding
agent, use `tie doctor --json`.

Each block of `tie.json` is optional. You can stop after each step. For example, a repository with
its own strings procedure can use tie for versions and icons only.

To stop the use of a block, remove it from `tie.json`. Then `tie check` shows the files that tie
wrote for that block. Run `tie sync` to delete these files.

## Add a second platform

tie fully supports a repository with only an iOS app or only an Android app. To add the other
platform later, do these steps:

1. Run `tie init` again. It finds the apps of the new platform and adds them to `tie.json`:

   ```sh
   tie init
   ```

2. Add the version of the new platform to `versions.json`.

3. Run `tie sync`.

The new platform gets all the strings and icons that the repository already has.

## iOS and Android in different repositories

Put the strings, the icons and `versions.json` in a repository that the two app repositories use.
For example, add this repository as a git submodule at `shared/`.

Each app repository has its own `tie.json` for one platform. Its sources point into `shared/`:

```json
{
  "version": 1,
  "apps": { "notes": { "ios": { "id": "com.example.notes", "path": "Notes" } } },
  "strings": { "source": "shared/strings", "base": "en-US", "ios": { "out": "Notes/Resources" } },
  "icons": { "source": "shared/icons" },
  "versions": { "source": "shared/versions.json" }
}
```

`versions.json` contains the versions of the two platforms. Each repository changes only the
version of its own platform.

## Add the generated files to the Xcode project

Xcode builds only the files that are in the project. tie writes these files on iOS:

- `Version.xcconfig`, in the folder of each app.
- `Tie.xcstrings`, or `.strings` and `.stringsdict` files, in `strings.ios.out`.
- `InfoPlist.xcstrings`, in the folder of each app, if you have `ios.infoPlist.` keys.
- The app icon set in the asset catalog. The asset catalog is already in the project, so you do
  not add the icon set.

How you add the files depends on the project:

| Project | Step |
|---|---|
| Xcode 16 or later, with folders | The folder adds its new files to the target. No step is necessary. |
| XcodeGen or Tuist | The `sources` or `resources` paths of the target add the files, if the paths include the folder. Generate the project again. |
| `.xcodeproj` with groups | Add each file to the project one time. Select **File → Add Files to "<project>"…**, select `Tie.xcstrings`, and select the app target. Add `Version.xcconfig` with no target (see [Connect the builds to the version files](#connect-the-builds-to-the-version-files)). |

`tie check` cannot find a file that is not in the project. Do this step one time when you start
to use tie, and one time when tie writes a file in a new folder.

## tie.json reference

This example shows a full `tie.json` file:

```json
{
  "$schema": "https://github.com/davidamunga/tie/releases/latest/download/tie.schema.json",
  "version": 1,
  "apps": {
    "notes": {
      "ios": {
        "id": "com.example.notes",
        "path": "ios/Notes",
        "assets": "ios/Notes/Assets.xcassets",
        "configurations": {
          "Debug": { "idSuffix": ".debug", "badge": "debug" },
          "Release": {}
        }
      },
      "android": {
        "id": "com.example.notes",
        "path": "android/app",
        "buildTypes": {
          "debug": { "idSuffix": ".debug", "badge": "debug" },
          "release": {}
        }
      }
    }
  },
  "versions": { "source": "versions.json" },
  "strings": {
    "source": "strings",
    "base": "en-US",
    "ios": { "out": "ios/Notes/Resources" },
    "android": { "out": "android/app/src/main/res" }
  },
  "icons": {
    "source": "icons",
    "badges": { "debug": { "label": "debug", "color": "#B42318" } }
  }
}
```

### Top-level keys

| Key | Value |
|---|---|
| `$schema` | Optional. The URL of `tie.schema.json`. Your editor uses it for completion and checks. |
| `version` | The format version of `tie.json`. The value is `1`. |
| `apps` | The apps, by name. |
| `versions` | Optional. The version source. |
| `strings` | Optional. The string source and the output folders. |
| `icons` | Optional. The icon source and the badges. |

### `apps.<name>.ios`

| Key | Value |
|---|---|
| `id` | The bundle ID, without the suffix of a build configuration. |
| `path` | The folder of the app. tie writes `Version.xcconfig` in this folder. |
| `assets` | The `Assets.xcassets` folder of the app. tie writes the icons in this folder. |
| `configurations.<name>.idSuffix` | The suffix that the configuration adds to the bundle ID, for example `.debug`. |
| `configurations.<name>.badge` | The name of a badge in `icons.badges`. |

### `apps.<name>.android`

| Key | Value |
|---|---|
| `id` | The application ID, without the suffix of a build type. |
| `path` | The folder of the app module, with its `build.gradle.kts` file. |
| `buildTypes.<name>.idSuffix` | The suffix that the build type adds to the application ID, for example `.debug`. |
| `buildTypes.<name>.badge` | The name of a badge in `icons.badges`. |

### `versions`

| Key | Value |
|---|---|
| `source` | The path of `versions.json`, or `"changesets"` to read `versions/<app>-<platform>/package.json`. |

### `strings`

| Key | Value |
|---|---|
| `source` | The folder of i18next v4 files, in the format `<locale>/<area>.json`. |
| `base` | The locale that contains all the keys, for example `en-US`. Each other locale uses its text for missing keys. |
| `ios.out` | The folder for the iOS strings files. |
| `ios.format` | `"xcstrings"` (the default) or `"strings"`. |
| `ios.table` | The name of the strings table. The default is `Tie`. |
| `android.out` | The `res` folder for the Android strings files. |
| `android.file` | The name of the file in each `values` folder. The default is `tie_strings.xml`. |

### `icons`

| Key | Value |
|---|---|
| `source` | The folder with `<app>.png` and the optional `<app>/` layers. |
| `badges.<name>.label` | The text on the badge. |
| `badges.<name>.color` | The color of the band, as a hex value, for example `#B42318`. |

If `tie.json` contains a key that is not in this reference, tie stops with an error.

## Generated files and tie check

Commit the generated files and `.tie/manifest.json` to the repository.

`tie check` compares each generated file with its source and with the manifest. It fails if one of
these conditions occurs:

- A generated file is missing.
- A generated file does not agree with its source.
- A person edited a generated file manually.
- A project setting overrides a value from tie.

For each problem, `tie check` shows the file and the command that corrects it.

tie does not replace a foreign file. To replace a foreign file, use `--force` with the command,
for example `tie sync strings --force`.

`tie check` gives each file one of these states:

| State | Meaning | Fix |
|---|---|---|
| `unchanged` | The file agrees with its source. | None. |
| `missing` | The file does not exist. | `tie sync` |
| `stale` | The source changed after tie wrote the file. | `tie sync` |
| `edited` | A person changed the file after tie wrote it. | Change the source, then `tie sync`. |
| `foreign` | The file exists, but tie did not write it. | `tie sync --force`, or remove the file. |
| `extra` | tie wrote the file, but does not write it now. | `tie sync` deletes it. |
| `overridden` | A project setting replaces a value from tie. | The edit that `tie check` shows. |

### Exit codes

| Code | Meaning |
|---|---|
| 0 | No problems. |
| 1 | `tie check` or `tie doctor` found problems, or the command stopped with an error. |
| 2 | The command or an option is not correct. |

Use the exit code in CI. A failed `tie check` stops the job.

### Output

In a terminal, tie shows `✓` in green, `✗` in red, `!` in yellow, and each fix (`→`) in cyan. tie
does not use colors when the output goes to a file or a pipe, with `--json`, or when the
`NO_COLOR` environment variable is set.

With `--json`, `tie check` gives each file with its state, and the fix for each problem:

```json
{
  "ok": false,
  "files": [
    { "path": "android/app/version.properties", "status": "unchanged", "owner": "versions" },
    {
      "path": "ios/Notes/Version.xcconfig",
      "status": "edited",
      "owner": "versions",
      "detail": "changed by hand since tie wrote it; edit the sources instead",
      "fix": "run tie sync versions"
    }
  ]
}
```

### Options

All commands accept these options:

- `--json` gives the output as JSON, for scripts and coding agents.
- `--config <path>` sets the `tie.json` file to use. The default is the nearest `tie.json`.
- `--verbose` writes the reason for each decision to stderr. For example, it shows the `tie.json`
  that tie uses, the projects that `tie init` finds, and the state of each file. The output on
  stdout does not change. `TIE_DEBUG=1` has the same effect.
