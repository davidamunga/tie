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

Not run yet.
