@AGENTS.md

## Claude Code

- Use `go test ./<package> -run <Test>` while you work, and the full `go test ./...` before you
  finish.
- `scripts/build-fixtures.sh` takes minutes and needs Xcode, Gradle and the Android SDK: run it in
  the background, and only for the fixtures your change touches.
- For a user-visible change, run the built `bin/tie` on a copy of a fixture in a temporary folder
  and show its output, not only the test result.
