# xcodeproj

An end-to-end fixture: an iOS app in a plain .xcodeproj, with Xcode 16's synchronized folders, and the same Android app. The sources (strings/, icons/,
versions.json) are in place and both projects already read tie's files, so `tie init && tie sync
&& tie check` runs with no manual step, and the result
builds. The golden output is ../xcodeproj.golden.
