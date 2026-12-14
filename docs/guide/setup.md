# Set up tie

How to start using tie in a repository: how `tie init` finds the apps, how to adopt tie step by step, and how to add the generated files to an Xcode project.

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
| `.xcodeproj` with groups | Add each file to the project one time. Select **File → Add Files to "*your project*"…**, select `Tie.xcstrings`, and select the app target. Add `Version.xcconfig` with no target (see [Connect the builds to the version files](versions.md#connect-the-builds-to-the-version-files)). |

`tie check` cannot find a file that is not in the project. Do this step one time when you start
to use tie, and one time when tie writes a file in a new folder.
