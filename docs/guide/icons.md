# Icons

## The icon source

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

## Badges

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

## The generated files for iOS

`tie sync` writes these icon files in the asset catalog of the app (`apps.<app>.ios.assets`):

- `AppIcon.appiconset`.
- One icon set for each badge, for example `AppIcon-Debug` and `AppIcon-Internal`.

Each build configuration must select its icon set with the `ASSETCATALOG_COMPILER_APPICON_NAME`
build setting. If a configuration does not select the correct icon set, `tie check` fails and shows
the fix.

## The generated files for Android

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

## Move a current icon to tie

`tie import icons` copies the current icon of each app into `icons/`:

- From iOS, tie copies the 1024 × 1024 icon.
- From Android, tie copies the Play Store icon. If there is no Play Store icon, tie copies the
  largest launcher icon.

tie then removes the icon files that its own files replace. For example, an `ic_launcher.webp` file
and an `ic_launcher.png` file in the same folder cause a build error.
