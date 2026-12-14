---
# The home page of the documentation site (site/ renders docs/). On GitHub, read the README.
layout: home

hero:
  name: tie
  text: Two native apps, in step.
  tagline: Keep what your iOS app and your Android app should agree on (versions, strings and icons) in one place at the repo root. tie writes each platform's own files, and tie check fails CI when they drift.
  actions:
    - theme: brand
      text: Get started
      link: /guide/setup
    - theme: alt
      text: Read the guide
      link: /guide/
    - theme: alt
      text: GitHub
      link: https://github.com/davidamunga/tie

features:
  - title: Versions
    details: One versions.json. tie bump writes Version.xcconfig and version.properties. Release both apps together, or fix one alone with --platform.
    link: /guide/versions
  - title: Strings
    details: i18next JSON at the root. tie writes a String Catalog exactly as Xcode does, and strings.xml with plurals, placeholders and translator comments.
    link: /guide/strings
  - title: Icons
    details: One 1024 px PNG per app. tie writes every iOS and Android size, adaptive layers, and badges for debug and internal builds.
    link: /guide/icons
  - title: tie check in CI
    details: Fails when a generated file is stale, missing or edited by hand, and names the file and the command that fixes it. Every command has --json.
    link: /guide/check
---

## Install

```sh
brew install davidamunga/tap/tie
```

Or `go install github.com/davidamunga/tie/cmd/tie@latest`, or a file from the
[releases](https://github.com/davidamunga/tie/releases). Then, at the root of your repository:

```sh
tie init     # find the apps, write tie.json
tie sync     # write each platform's files
tie doctor   # show what the projects still need
tie check    # add this to CI
```

<img class="demo" src="./assets/demo.gif" alt="tie init finds an iOS app and an Android app, and tie sync writes their files. After a change to a string, tie check names the two stale files and tie sync strings updates them. tie bump minor moves both apps to 2.4.0, then tie bump patch --platform android moves only Android to 2.4.1. A hand edit to Version.xcconfig fails tie check with the fix, and tie sync versions makes the check pass.">

tie is not a cross-platform framework. Your apps stay native, with their own code and their own
projects. tie only keeps the things that should match in step.
