---
tie: minor
---

Every command takes `--verbose`, or reads `TIE_DEBUG=1`, and then prints on stderr, in the same line format as saw, why it did what it did: which `tie.json` it used, which projects `tie init` found or skipped, where it read each current version and id or why it couldn't, and for each file whether it exists, is in the manifest, matches the sources or was edited by hand. With `--json`, these lines are JSON with saw's field names (`message`, and a lowercase `level`), so one `jq` filter reads the logs of both tools. Normal output on stdout does not change.
