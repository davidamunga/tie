# Versions

## The version source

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

## Commands

```sh
tie sync versions                  # Write the version files from versions.json.
tie bump minor notes               # Change 2.4.0 to 2.5.0, then write the files.
tie bump 3.0.0 notes --platform ios # Set the iOS version only.
tie import versions                # Read the current versions from the projects.
tie doctor                         # Show the project changes that are necessary.
```

If the repository has only one app, you can omit the app name.

## The generated files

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

## Connect the builds to the version files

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

## Release one app alone

The iOS app and the Android app can have different versions. For example, to release a fix for
Android only:

```sh
tie bump patch notes --platform android   # iOS stays at 2.4.0. Android changes to 2.4.1.
```

`tie check` continues to pass, because each version file agrees with `versions.json`. The next
`tie bump minor` or `tie bump major` without `--platform` gives the two apps the same version
again. For example, iOS 2.4.0 and Android 2.4.1 both change to 2.5.0.

## Build numbers from CI

CI can set a different build number when it builds the app. This does not change a file. Thus,
`tie check` continues to pass:

```sh
xcodebuild archive ... CURRENT_PROJECT_VERSION=$BUILD_NUMBER
./gradlew bundleRelease -Ptie.versionCode=$BUILD_NUMBER
```

## Other version settings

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
