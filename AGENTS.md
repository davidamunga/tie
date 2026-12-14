# AGENTS.md

Guidance for coding agents working on tie. People should read [CONTRIBUTING.md](CONTRIBUTING.md)
first; this file says the same things more strictly, plus what an agent tends to get wrong.

## What tie is

A Go CLI. It keeps what a native iOS app and a native Android app share (versions, strings, icons)
in sources at a repo's root, writes each platform's files from them, and checks in CI that those
files are current. The user edits `tie.json`, `versions.json`, `strings/` and `icons/`; tie writes
everything else and records it in `.tie/manifest.json`.

## Commands

```sh
go build -o bin/tie ./cmd/tie
go vet ./...
go test ./...
go test ./cmd/tie -update          # rewrite golden files after a deliberate output change
scripts/build-fixtures.sh          # build the e2e fixtures with xcodebuild and Gradle (slow)
```

Before you say a change is done: `gofmt -l .` prints nothing, `go vet ./...` and `go test ./...`
pass. If you ran `-update`, read the golden diff (`git diff cmd/tie/testdata`) and say what changed
and why.

## Layout

| Path | What it is |
|---|---|
| `cmd/tie/` | The CLI: `init.go`, `sync.go`, `import.go`, `check.go` (check and doctor), and one file per area (`versions.go` with `tie bump`, `strings.go`, `icons.go`). Each area registers itself in the `generators` slice in `check.go`. |
| `internal/config` | tie.json: reading, validating, writing. Its keys must match `tie.schema.json` (a test checks). |
| `internal/detect` | Finds apps by project files, not folder names. Used by `tie init`. |
| `internal/gen` | Writes or checks a command's outputs against the manifest. Every command goes through `gen.Run`. |
| `internal/manifest` | `.tie/manifest.json`: each generated file, its owner command and hash. |
| `internal/versions`, `internal/l10n`, `internal/icons` | The three generators: read the source, plan outputs, lint the projects. |
| `internal/iosproj`, `internal/pbxproj`, `internal/gradle` | Read iOS and Gradle projects as text. They are not full parsers, on purpose. |
| `internal/doctor` | `tie doctor`'s checks. |
| `testdata/` | Small real projects tests run against: `ios-only`, `android-only`, `both`, and `e2e/`. |
| `cmd/tie/testdata/` | Golden output. Never edit by hand: rewrite with `-update`. |
| `docs/guide/` | The guide, one page per topic. Edit the docs here: GitHub shows these files, and the site renders them. |
| `site/` | The documentation site (VitePress). It renders `docs/`; it holds only the config, the theme and its npm packages. |
| `docs/spikes/` | Experiments that settled a design question, with their results. |

## Rules that keep tie trustworthy

- **Never overwrite a file tie didn't write.** `gen.Run` reports it as `foreign` unless the user
  passes `--force`. Don't add a write path that skips `gen.Run`.
- **Output is deterministic.** Same sources, same bytes: sorted keys, stable order, no timestamps,
  no absolute paths. `tie check` depends on it.
- **Match the platform's own format.** `.xcstrings` and `Contents.json` are written exactly as
  Xcode writes them (key order, `" : "`, final newline), so opening them in Xcode changes nothing.
- **Every problem names the file and the fix.** An error or `check` failure says what is wrong,
  where (path, and line when there is one), and the command or edit that fixes it.
- **Every command has `--json`** with the same information as its text output. Agents use it.
- **Every tie.json block is optional.** A repo with one platform, or with only `versions`, is a
  full use of tie, not a degraded one. Don't assume both platforms exist.
- **Paths in tie.json are relative to tie.json,** and printed paths are relative to the repo root.

## Conventions

- **Dependencies:** the standard library, plus `golang.org/x/image` for icons. Ask before adding
  any other module. Keep `go.mod` at Go 1.24 (`GOTOOLCHAIN=local go mod tidy`); don't let a tool
  raise it.
- **Project files are read as text,** with small scanners (`internal/gradle`, `internal/iosproj`).
  When a scanner can't be sure, say so in a note to the user rather than guess silently.
- **Tests:** a behavior change comes with a test. CLI behavior is tested through `tie(t, dir, args...)`
  on a copy of a fixture (`fixture(t, name)`), never on `testdata/` itself.
- **Fixtures** are real projects that must still build. When you change one, run
  `scripts/build-fixtures.sh` for it if you can, and rewrite the goldens.
- **Changesets:** a change to `cmd/`, `internal/`, `go.mod` or `tie.schema.json` adds a
  `.changeset/*.md` (see CONTRIBUTING.md). CI fails without one.
- **Comments and messages** are plain English in short sentences: say what the code does and why,
  not how it got there. User-facing text uses the platform's own words (build type,
  configuration, asset catalog).

## Don't

- Don't edit golden files or the manifest by hand.
- Don't commit `bin/` or `dist/`.
- Don't run tie, or tests, against a real app repo in place: copy it first. Generators write files.
- Don't commit, push, tag or release unless asked.
