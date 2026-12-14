# Generated files and tie check

Commit the generated files and `.tie/manifest.json` to the repository.

`tie check` compares each generated file with its source and with the manifest. It fails if one of
these conditions occurs:

- A generated file is missing.
- A generated file does not agree with its source.
- A person edited a generated file manually.
- A project setting overrides a value from tie.

For each problem, `tie check` shows the file and the command that corrects it.

tie does not replace a foreign file. To replace a foreign file, use `--force` with the command,
for example `tie sync strings --force`.

`tie check` gives each file one of these states:

| State | Meaning | Fix |
|---|---|---|
| `unchanged` | The file agrees with its source. | None. |
| `missing` | The file does not exist. | `tie sync` |
| `stale` | The source changed after tie wrote the file. | `tie sync` |
| `edited` | A person changed the file after tie wrote it. | Change the source, then `tie sync`. |
| `foreign` | The file exists, but tie did not write it. | `tie sync --force`, or remove the file. |
| `extra` | tie wrote the file, but does not write it now. | `tie sync` deletes it. |
| `overridden` | A project setting replaces a value from tie. | The edit that `tie check` shows. |

## Exit codes

| Code | Meaning |
|---|---|
| 0 | No problems. |
| 1 | `tie check` or `tie doctor` found problems, or the command stopped with an error. |
| 2 | The command or an option is not correct. |

Use the exit code in CI. A failed `tie check` stops the job.

## Output

In a terminal, tie shows `✓` in green, `✗` in red, `!` in yellow, and each fix (`→`) in cyan. tie
does not use colors when the output goes to a file or a pipe, with `--json`, or when the
`NO_COLOR` environment variable is set.

With `--json`, `tie check` gives each file with its state, and the fix for each problem:

```json
{
  "ok": false,
  "files": [
    { "path": "android/app/version.properties", "status": "unchanged", "owner": "versions" },
    {
      "path": "ios/Notes/Version.xcconfig",
      "status": "edited",
      "owner": "versions",
      "detail": "changed by hand since tie wrote it; edit the sources instead",
      "fix": "run tie sync versions"
    }
  ]
}
```

## Options

All commands accept these options:

- `--json` gives the output as JSON, for scripts and coding agents.
- `--config <path>` sets the `tie.json` file to use. The default is the nearest `tie.json`.
- `--verbose` writes the reason for each decision to stderr. For example, it shows the `tie.json`
  that tie uses, the projects that `tie init` finds, and the state of each file. The output on
  stdout does not change. `TIE_DEBUG=1` has the same effect.
