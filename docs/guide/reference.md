# tie.json reference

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

## Top-level keys

| Key | Value |
|---|---|
| `$schema` | Optional. The URL of `tie.schema.json`. Your editor uses it for completion and checks. |
| `version` | The format version of `tie.json`. The value is `1`. |
| `apps` | The apps, by name. |
| `versions` | Optional. The version source. |
| `strings` | Optional. The string source and the output folders. |
| `icons` | Optional. The icon source and the badges. |

## `apps.<name>.ios`

| Key | Value |
|---|---|
| `id` | The bundle ID, without the suffix of a build configuration. |
| `path` | The folder of the app. tie writes `Version.xcconfig` in this folder. |
| `assets` | The `Assets.xcassets` folder of the app. tie writes the icons in this folder. |
| `configurations.<name>.idSuffix` | The suffix that the configuration adds to the bundle ID, for example `.debug`. |
| `configurations.<name>.badge` | The name of a badge in `icons.badges`. |

## `apps.<name>.android`

| Key | Value |
|---|---|
| `id` | The application ID, without the suffix of a build type. |
| `path` | The folder of the app module, with its `build.gradle.kts` file. |
| `buildTypes.<name>.idSuffix` | The suffix that the build type adds to the application ID, for example `.debug`. |
| `buildTypes.<name>.badge` | The name of a badge in `icons.badges`. |

## `versions`

| Key | Value |
|---|---|
| `source` | The path of `versions.json`, or `"changesets"` to read `versions/<app>-<platform>/package.json`. |

## `strings`

| Key | Value |
|---|---|
| `source` | The folder of i18next v4 files, in the format `<locale>/<area>.json`. |
| `base` | The locale that contains all the keys, for example `en-US`. Each other locale uses its text for missing keys. |
| `ios.out` | The folder for the iOS strings files. |
| `ios.format` | `"xcstrings"` (the default) or `"strings"`. |
| `ios.table` | The name of the strings table. The default is `Tie`. |
| `android.out` | The `res` folder for the Android strings files. |
| `android.file` | The name of the file in each `values` folder. The default is `tie_strings.xml`. |

## `icons`

| Key | Value |
|---|---|
| `source` | The folder with `<app>.png` and the optional `<app>/` layers. |
| `badges.<name>.label` | The text on the badge. |
| `badges.<name>.color` | The color of the band, as a hex value, for example `#B42318`. |

If `tie.json` contains a key that is not in this reference, tie stops with an error.
