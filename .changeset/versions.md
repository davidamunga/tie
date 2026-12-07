---
tie: patch
---

`tie versions`: one version per app and platform, from `versions.json` or Changesets' `versions/<app>-<platform>/package.json`, written to `Version.xcconfig` and `version.properties`. The build number is `major*1000000 + minor*1000 + patch`; CI can override it with `CURRENT_PROJECT_VERSION=` or `-Ptie.versionCode=`. `bump`, `set`, `import` and `setup` subcommands. `tie init` imports the current versions, and `tie check` and `tie doctor` find versions set elsewhere that override tie's: target build settings (`.xcodeproj`, XcodeGen with target templates, Tuist), `Info.plist` literals, included `.xcconfig` files, Gradle literals and convention plugins. App extensions are checked with their app.
