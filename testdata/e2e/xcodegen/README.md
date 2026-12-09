# xcodegen

An end-to-end fixture: an iOS app defined by XcodeGen's project.yml, and the same Android app. The sources (strings/, icons/,
versions.json) are in place and both projects already read tie's files, so `tie init && tie
versions && tie strings && tie icons && tie check` runs with no manual step, and the result
builds. The golden output is ../xcodegen.golden.
