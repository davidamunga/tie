---
tie: patch
---

First release: `tie init` finds the iOS and Android apps in a repo by their project files (an `.xcodeproj`, XcodeGen's `project.yml`, Tuist's `Project.swift`, Gradle modules that apply the Android application plugin) and writes `tie.json`, for one platform or both. `tie init --add ios|android` adds the other platform later. `tie doctor` checks `tie.json` and the paths in it, and `tie check` is ready for CI. Every command takes `--json`.
