# Security

## Supported versions

Fixes go into the latest release only. Upgrade with `brew upgrade tie` or
`go install github.com/davidamunga/tie/cmd/tie@latest`.

## Reporting a vulnerability

Please don't open a public issue. Report it privately through GitHub:
[Report a vulnerability](https://github.com/davidamunga/tie/security/advisories/new). Say what
you found, how to reproduce it, and what it lets an attacker do.

You'll get a reply within a week. Once a fix is released, the advisory is published with credit to
you, unless you'd rather not be named.

## What counts

tie reads project files and writes files inside the repo it runs in. Reports that matter most:

- tie writing, or deleting, a file outside the repo (a path in tie.json or a project file that
  escapes the root)
- a crafted project file, strings file or image that makes tie run code, hang or use unbounded
  memory
- a release binary or Homebrew formula that doesn't match its source
