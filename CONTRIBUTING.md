# Contributing

```sh
go test ./...
go build -o bin/tie ./cmd/tie
```

tie uses Go's standard library only (`golang.org/x/image` joins it for icons). Please keep it
that way: one binary, nothing else to install.

Coding agents: [AGENTS.md](AGENTS.md) has the rules tie's code keeps. Everyone: please follow the
[code of conduct](CODE_OF_CONDUCT.md), and report security problems privately, as
[SECURITY.md](SECURITY.md) says.

## Tests and fixtures

`testdata/` holds small real projects: `ios-only` (a plain `.xcodeproj`, made with XcodeGen and
committed without its `project.yml`), `android-only`, and `both` (XcodeGen and Gradle). Tests run
tie against copies of them. Output tie writes is compared with golden files in
`cmd/tie/testdata/`; after a deliberate change, rewrite them and review the diff:

```sh
go test ./cmd/tie -update
git diff cmd/tie/testdata
```

`testdata/e2e/` holds the end-to-end fixtures: one Notes app whose iOS project is defined three
ways (`xcodegen`, `tuist`, `xcodeproj`), each with the same Android app, and `split`, an iOS repo
and an Android repo sharing `shared/`. `TestEndToEnd` runs `tie init`, `versions`, `strings`,
`icons` and `check` on each and compares the result with `cmd/tie/testdata/e2e/*.golden`. CI's
`fixtures` job also builds them with xcodebuild and Gradle; to do that locally (Xcode, Gradle and
the Android SDK; xcodegen and tuist for theirs, or that fixture's iOS build is skipped):

```sh
scripts/build-fixtures.sh            # or name fixtures: scripts/build-fixtures.sh xcodeproj
```

## Changesets

Every pull request that changes tie's behavior adds a changeset: a short note in `.changeset/` that
says what changed and how much, for the changelog. CI checks for one when a PR touches `cmd/`,
`internal/`, `go.mod` or `tie.schema.json`.

Add one with [go-changesets](https://github.com/jakoblorz/go-changesets):

```sh
go install github.com/jakoblorz/go-changesets/cmd/changeset@latest
changeset add
```

or by hand, as `.changeset/<any-name>.md`:

```markdown
---
tie: minor
---

`tie strings` writes Android plurals.
```

Use `patch` for fixes, `minor` for new features, and `major` for changes that break existing
commands, flags, output or tie.json. Write it for people using tie: what they can now do, or what
works differently. Until tie 0.1 (versions, strings and icons), each milestone is a `patch`.

A change to tie.json's keys changes `tie.schema.json` too; a test checks they match.

## Releasing

1. Version: this bumps `version.txt`, adds the changesets to `CHANGELOG.md` and removes them.
   ```sh
   git checkout -b release/vX.Y.Z
   changeset version --project tie
   ```
2. Open a pull request with that and merge it.
3. Tag the merge on main with the new version:
   ```sh
   git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z
   ```

The release workflow checks the tag matches `version.txt`, builds every platform with GoReleaser,
publishes a GitHub release with that version's `CHANGELOG.md` section as its notes and
`tie.schema.json` attached, and updates the Homebrew tap. It needs a `HOMEBREW_TAP_TOKEN` repo
secret that can push to `davidamunga/homebrew-tap`. It also attaches `.deb`, `.rpm` and `.apk` packages and
attests every file's build provenance. The `release-config` CI job builds a snapshot release on
every pull request, so a broken `.goreleaser.yaml` shows up before the tag.
