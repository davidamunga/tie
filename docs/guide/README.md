# tie guide

This guide gives all the sources, commands and settings of tie. For a short introduction and the
installation procedure, refer to the [README](../../README.md).

| Page | Contents |
|---|---|
| [Set up tie](setup.md) | How `tie init` finds the apps, how to adopt tie in a current project, and how to add the generated files to Xcode. |
| [Versions](versions.md) | `versions.json`, `tie bump`, the version files, and how the builds read them. |
| [Strings](strings.md) | i18next sources, placeholders and plurals, the generated files, and how the apps use them. |
| [Icons](icons.md) | The icon source, badges, and the generated icon files. |
| [Generated files and tie check](check.md) | How `tie check` works, its states, exit codes and output. |
| [tie.json reference](reference.md) | All the settings in `tie.json`. |

## Concepts

tie uses these terms:

| Term | Meaning |
|---|---|
| Source | A file that you edit: `tie.json`, `versions.json`, the files in `strings/` and the files in `icons/`. |
| Generated file | A file that tie writes from the sources. Do not edit a generated file. |
| Manifest | `.tie/manifest.json`. It records each generated file, the command that wrote it, and its hash. |
| App | One product, with an iOS app, an Android app, or the two. `tie.json` gives each app a name, for example `notes`. |
| Foreign file | A file at an output path that tie did not write. tie does not replace a foreign file unless you use `--force`. |

All paths in `tie.json` are relative to the folder of `tie.json`. tie shows all paths relative to
the root of the repository.
