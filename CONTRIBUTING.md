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

## Documentation

The guide is in `docs/guide/`, one page per topic, and `docs/index.md` is the home page of the
site. The site in `site/` renders these files, so edit them in `docs/`, not in `site/`. To see
the site on your computer (needs Node):

```sh
cd site
npm ci
npm run dev
```

The `site` workflow builds the site for each pull request that changes `docs/` or `site/`, and
fails on a dead link between the pages. A merge to `main` deploys it to
<https://davidamunga.github.io/tie/>. A change to the docs only needs no changeset.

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

`tie sync` writes Android plurals.
```

Use `patch` for fixes, `minor` for new features, and `major` for changes that break existing
commands, flags, output or tie.json. Write it for people using tie: what they can now do, or what
works differently. Until tie 0.1 (versions, strings and icons), each milestone is a `patch`.

A change to tie.json's keys changes `tie.schema.json` too; a test checks they match.

## Releasing

Releases run on GitHub, and only when you start one. You don't need to run anything locally.

1. Merge pull requests with changesets into main as usual. Nothing is released yet: the
   changesets wait on main, so one release can include many pull requests.
2. When you want to release, open Actions → **prepare release** → **Run workflow**, on main. It
   runs `changeset version --project tie` on the `release/next` branch, which bumps
   `version.txt`, adds every changeset to `CHANGELOG.md` and removes them. Then it opens a pull
   request called "Release vX.Y.Z", with that version's changelog as its description.
3. Check the pull request, and merge it. The `release` workflow tags the merge with the new
   version and releases it.

If you merge more pull requests before you merge the release pull request, run **prepare
release** again: it replaces the release pull request's contents with main's current changesets.
Do not edit the release pull request by hand.

The release pull request is opened with the workflow's own token, so the `ci` workflow does not
run on it. The release build runs `go test ./...` before it publishes anything. The workflow needs
the repository setting "Allow GitHub Actions to create and approve pull requests" (Settings →
Actions → General → Workflow permissions).

To release without the pull request, for example to release again after a failed run, run the
`release` workflow from the Actions tab (it releases `version.txt` if that version has no tag), or
push the tag yourself:

```sh
git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z
```

The release workflow checks that the tag matches `version.txt`, builds every platform with GoReleaser,
publishes a GitHub release with that version's `CHANGELOG.md` section as its notes and
`tie.schema.json` attached, and updates the Homebrew tap. It needs a `HOMEBREW_TAP_TOKEN` repo
secret that can push to `davidamunga/homebrew-tap`. It also attaches `.deb`, `.rpm` and `.apk` packages and
attests every file's build provenance. The `release-config` CI job builds a snapshot release on
every pull request, so a broken `.goreleaser.yaml` shows up before the tag.
