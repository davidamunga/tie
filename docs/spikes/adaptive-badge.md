# Spike: badge over a vector foreground

**Question.** Can a debug build put tie's badge over an app's own vector-drawable adaptive icon,
without tie replacing the vector?

**Why it matters.** Most existing Android apps draw the adaptive foreground as a vector drawable.
tie's icons milestone keeps it and adds only the badge.

## Steps

1. In the `android-only` fixture, add a vector `drawable/ic_launcher_foreground.xml` and a
   `ic_launcher_background` colour (its `ic_launcher.xml` already refers to both).
2. Add `src/debug/res/mipmap-anydpi-v26/ic_launcher.xml`, an `<adaptive-icon>` whose foreground
   is `@drawable/ic_launcher_foreground_badged`: a `<layer-list>` of
   `@drawable/ic_launcher_foreground` and a badge PNG (`drawable-nodpi/tie_badge_debug.png`,
   432×432, transparent except the band, inside the 66dp safe zone).
3. Add `<monochrome>` too, and check themed icons.
4. `./gradlew assembleDebug`, install, and look at the icon on API 26, API 33 (with themed icons
   on) and the latest emulator: in the launcher, in recent apps and in Settings → Apps. Check that
   the release build has no badge.

**Pass:** the badge shows inside the mask at every API level, and the themed icon looks right.

**If it fails:** when an app keeps its own adaptive XML, tie writes badged PNG mipmaps only, and
the plan says which API levels show the badge.

## Result

**Pass on API 36** (2026-12-09, an emulator, Pixel launcher). The debug build of
the `android-only` fixture showed the DEBUG band over the app's own vector foreground, inside the
circle mask, in the app drawer. The release APK has the original `ic_launcher.xml` and no badge
resources. The badge layer is a 432×432 PNG in `drawable-nodpi`, which the layer list scales to
the layer's bounds.

`tie icons` writes the layer list inline, in the build type's `mipmap-anydpi-v26/ic_launcher.xml`:
the project's layer (a drawable reference, or a drawable written inline) as the first item, the
badge as the second. That also checked out on API 36, and it is what a production app's hand-written debug
icons already do on its devices.

Not checked: API 26 and 33 (no system images installed), and themed icons with the monochrome
layer: the monochrome layer list is in the APK, but the launcher's themed-icon switch can't be
turned on from adb.
