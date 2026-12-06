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

Not run yet.
