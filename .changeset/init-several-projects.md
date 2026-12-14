---
tie: minor
---

`tie init` takes `--ios` and `--android` more than once, to use several projects for a platform.
With a tie.json, `tie init --ios <path>` or `--android <path>` adds that project's apps. When a
platform has no app, `tie init` names the projects it skipped in `build/` and `vendor/` folders,
or more than 5 folders down, with the command that uses them.
