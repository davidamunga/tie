---
tie: patch
---

Adopting tie in existing repos. `tie init` uses the sources a repo already has: strings in `strings/`, `i18n/` or `locales/`, icons in `icons/` and an existing `versions.json`; and it reads build types a convention plugin in `build-logic/` or `buildSrc/` declares. `tie init --add` points the strings block at the new platform's app. A `versions.json` shared by an iOS repo and an Android repo may name a platform this repo doesn't have: tie keeps that version and writes it back unchanged. Removing a block from tie.json no longer leaves its files behind unnoticed: `tie check` lists them and the block's command deletes them. Fixes: XcodeGen `configFiles` written as a one-line mapping (`{Debug: …, Release: …}`, the form tie's own fix suggests) were not read; the error for an `ios.infoPlist` key names the Info.plist key to rename it to; "1 keys fall back" reads "1 key falls back".
