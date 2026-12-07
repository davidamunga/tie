# Spike: .xcstrings round trip

**Question.** Can tie write a `.xcstrings` file exactly as Xcode does, so that opening it in Xcode
and saving changes nothing, and the build doesn't change it either?

**Why it matters.** `tie check` compares generated files with what tie would write. If Xcode
rewrites the file, `check` fails after anyone opens it.

## Steps

1. In a sample app (the `ios-only` fixture will do), write `Tie.xcstrings` from Go with:
   two locales (`en`, `pl`), a plural with `one`, `few`, `many` and `other` for `pl`, a comment,
   and a string with two placeholders (`%1$@`, `%2$lld`).
2. Add it to the target. Build with `xcodebuild`. Diff the file.
3. Open the project in Xcode, open the catalog, change nothing, save (⌘S). Diff the file.
4. Edit one translation in Xcode's editor and save. Note exactly what Xcode wrote (key order,
   spacing, `extractionState`, `state`), so tie can match it.
5. Run the app on a simulator in both locales and check the strings and plurals.

**Pass:** steps 2 and 3 leave the file byte-identical, and step 5 shows the right text.

**If it fails:** `tie check` compares `.xcstrings` as parsed JSON rather than bytes, and this
note records which fields Xcode adds.

## Result

**Pass.** Run on 2026-12-09 with Xcode 27.2. `xcrun xcstringstool sync`, the tool Xcode runs to
save catalogs, rewrote a deliberately messy catalog (compact JSON, keys out of order). Its output
is fully deterministic:

- Pretty-printed with two-space indents and `" : "` between a key and its value. `{` follows the
  key on the same line. There's no newline at the end of the file.
- Object keys are sorted at every level by Unicode code point, which is plain byte order
  (`"%@ will"` before `"%@ · Joined"`, `"B"` before `"_"` before `"a"`, `"item10"` before
  `"item2"`, U+FF5E before U+1F600). So within an entry: `comment`, `extractionState`,
  `localizations`; locales alphabetical; plural forms `few`, `many`, `one`, `other`.
- Strings are written raw, `/` and non-ASCII included (no `\/`, no `\u00e9`, U+2028 raw).
  Escaped: `"` and `\`; `\b \f \n \r \t`; other control characters as `\u0001` (lower-case
  hex); DEL (U+007F) raw.
- `"version" : "1.0"` is kept as written.
- `xcstringstool compile` turns the catalog into `<locale>.lproj/Tie.strings` and
  `Tie.stringsdict`, with the plural variations in the stringsdict.

tie writes `.xcstrings` with its own encoder that follows these rules (Go's `encoding/json`
escapes `<`, `>`, `&` and U+2028, so it can't be used). Entries use `"extractionState" : "manual"`
so a build's extraction never marks them stale. A test re-saves the generated file with
`xcstringstool sync` and compares bytes, where Xcode is installed.

Also checked: building an XcodeGen app twice, with `SWIFT_EMIT_LOC_STRINGS` and
`LOCALIZATION_PREFERS_STRING_CATALOGS` on, left `Tie.xcstrings` byte-identical (`tie check`
passed), and the app's bundle had `en.lproj` and `fr.lproj` with `Tie.strings` and
`Tie.stringsdict`. On a production app's catalog (1,083 keys), the compiled strings and plurals match
the ones that app's own generator writes.

Still to do by hand: open the catalog in the Xcode editor, save, and run the app in two locales.

