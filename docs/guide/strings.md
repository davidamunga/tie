# Strings

## The string source

tie reads strings in [i18next](https://www.i18next.com) v4 JSON format. Web apps also use this
format. The `strings/` folder has one folder for each locale, and one file for each area of the app:

```
strings/
  en-US/calls.json        {"calls": {"title": "Calls", "room": {"joined": "{{name}} joined"}}}
  pl/calls.json           Polish. Each key that is missing uses the en-US text.
  comments/calls.json     {"calls.title": "The title of the tab"}: comments for translators.
  keys/android.json       {"calls.title": "calls_tab_title"}: a different Android resource name.
  keys/ios.json           {"calls.title": "Calls"}: a different iOS key.
```

The base locale (`en-US` in this example) must contain all the keys. Each other locale contains
only the keys that it translates.

Add a `strings` block to `tie.json`:

```json
"strings": {
  "source": "strings",
  "base": "en-US",
  "ios": { "out": "ios/Shared/Resources" },
  "android": { "out": "android/ui/src/main/res" }
}
```

## The generated files for iOS

`tie sync` writes `Tie.xcstrings`, a String Catalog with all the locales, plurals and comments.

- tie writes the file in the format that Xcode uses. When you open the file in Xcode, Xcode does
  not change it.
- Your code must read the strings from the `Tie` table, for example
  `String(localized: "calls.title", table: "Tie")`.
- To change the name of the table, set `strings.ios.table`.
- To write `.strings` and `.stringsdict` files, set `strings.ios.format` to `"strings"`.

Keys that start with `ios.infoPlist.` go into the `InfoPlist.xcstrings` file of each app. Use
these keys for `Info.plist` text, for example `ios.infoPlist.NSCameraUsageDescription`.

## The generated files for Android

`tie sync` writes these strings files:

- `values*/tie_strings.xml`, for example `values-pt-rBR/tie_strings.xml` and
  `values-b+zh+Hans/tie_strings.xml`. tie does not change your `strings.xml` files.
- `xml/tie_locales_config.xml`, for the per-app language setting of Android 13 and later.

tie changes each dot in a key to an underscore. The key `calls.room.joined` becomes
`R.string.calls_room_joined`. To use a different name, add the key to `keys/android.json`.

## Placeholders and plurals

Write the variables of a string as i18next placeholders:

```json
{
  "app": {
    "greeting": "Hello, {{name}}!",
    "invite": "{{name}} invited you to {{list}}",
    "notes_one": "{{count}} note",
    "notes_other": "{{count}} notes"
  }
}
```

`tie sync` changes each placeholder to the format of each platform:

| i18next | iOS | Android |
|---|---|---|
| `Hello, {{name}}!` | `Hello, %1$@!` | `Hello, %1$s!` |
| `{{name}} invited you to {{list}}` | `%1$@ invited you to %2$@` | `%1$s invited you to %2$s` |
| `{{count}} notes` | A plural, `%1$lld notes` | `<plurals>`, `%1$d notes` |

These rules apply to placeholders:

- `{{count}}` is a number. It also selects the plural form. Use the i18next plural suffixes, for
  example `notes_one`, `notes_few` and `notes_other`. Each plural must have an `_other` form.
- All other placeholders are text. To show a price or a date, format the value in the app, and
  then give the text.
- tie gives each placeholder the number of its first position in the base text. Give the values
  in that order. In the `invite` example, give the name first and the list second.
- A translation can put the placeholders in a different order. The numbers do not change, so the
  values go into the correct positions. For example, `{{list}} : {{name}} vous a invité` becomes
  `%2$s : %1$s vous a invité`.

### Use the strings on iOS

The key stays the same, and the table is `Tie`:

```swift
let greeting = String.localizedStringWithFormat(String(localized: "app.greeting", table: "Tie"), name)
let invite = String.localizedStringWithFormat(String(localized: "app.invite", table: "Tie"), name, listName)
let notes = String.localizedStringWithFormat(String(localized: "app.notes", table: "Tie"), count)

Text(invite) // SwiftUI
```

Use `String.localizedStringWithFormat`, not `String(format:)`. `String(format:)` uses the plural
rules of English. In languages with more plural forms, it then shows the wrong form. For example,
in Polish it shows `5 notatki` in place of `5 notatek`.

Do not use string interpolation in the key, for example `Text("app.invite \(name)")`. Swift then
looks for the key `app.invite %@`, and that key does not exist.

### Use the strings on Android

The resource name has underscores in place of dots:

```kotlin
getString(R.string.app_invite, name, listName)
resources.getQuantityString(R.plurals.app_notes, count, count)

// Jetpack Compose
stringResource(R.string.app_invite, name, listName)
pluralStringResource(R.plurals.app_notes, count, count)
```

For a plural, give `count` two times: the first selects the plural form, and the second goes into
`{{count}}`.

## Special characters

Write the text as it shows in the app. tie escapes the characters for each platform:

| You write | Android | iOS |
|---|---|---|
| `Don't` | `Don\'t` | `Don't` |
| `"this"` | `\"this\"` | `"this"` |
| `&` and `<b>` | `&amp;` and `&lt;b&gt;` | `&` and `<b>` |
| `100%` in a string with a placeholder | `100%%` | `100%%` |

Do not escape the characters in `strings/`. If you do, the app shows the escape characters.

## Missing translations

If a locale does not translate a key, the app shows the text of the base locale. `tie sync` shows
the keys that use the base text:

```
! strings/fr: 1 key falls back to en-US (app.title)
```

This is a warning, not an error. `tie check` continues to pass.

## Comments for translators

Put a comment for each key in `comments/<area>.json`. tie writes the comment into the `comment`
field of the key in `Tie.xcstrings`, and into an XML comment above the string in
`tie_strings.xml`. Translators and translation tools see the comment on the two platforms.

## i18next features that tie does not support

These features stop `tie sync` with an error that names the file and the key:

- Nesting, for example `$t(app.save)`. Write the full text in each key.
- Format hints, for example `{{name, uppercase}}` or `{{price, currency}}`. Format the value in
  the app, and then give the text.

## Add a language

1. Make a folder for the locale in `strings/`, for example `strings/de/`, with the keys that you
   translate. The other keys use the text of the base locale.
2. Run `tie sync strings`. tie adds the language to `Tie.xcstrings`, writes
   `values-de/tie_strings.xml`, and adds the locale to `tie_locales_config.xml`.
3. Run `tie doctor`. It shows the project changes that remain:
   - On Android, `<application>` in `AndroidManifest.xml` must have
     `android:localeConfig="@xml/tie_locales_config"`. Then the per-app language setting of
     Android 13 and later shows the language. You do this one time.
   - On iOS, the app contains the language after the next build, and you do not have to change
     the project. But the Xcode editor shows the language only if the project has it. To add it,
     select the project, open the **Info** tab, and add the language under **Localizations**. An
     XcodeGen project adds the language when you generate it again.

## Platform-only keys

- Keys that start with `ios.` go to iOS only.
- Keys that start with `android.` go to Android only.

## Errors in the source

These errors stop `tie sync` and make `tie check` fail:

- A translation does not contain a placeholder of the base text.
- A plural does not have an `_other` form.
- Two keys have the same Android resource name.

The error shows the file and the key.

## Move current strings to tie

To move the current strings of an app into `strings/`, use this procedure:

1. Run the import command. The `--area` option sets the name of the file in each locale folder:

   ```sh
   tie import strings --area settings
   ```

   tie reads the `strings.xml` files and `Localizable.xcstrings`. To read different files, use
   `--android <strings.xml>` or `--ios <file>`.

2. If the repository has the two platforms, tie writes `strings/import-report.json`. This report
   shows the pairs of strings that have the same text on the two platforms. Examine the report.

3. Run the command again with `--accept`:

   ```sh
   tie import strings --area settings --accept
   ```

Each string keeps its name. Thus, `R.string.save_note` and `Text("Save")` continue to operate.

After the import, these changes occur:

- tie removes the imported strings from your Android `strings.xml` files.
- On iOS, your code must read the imported strings from the `Tie` table. The output of the import
  shows these strings.

The import does not move these strings:

- Android string arrays.
- Android strings with HTML styles.
- Android strings with `translatable="false"`.
- iOS strings with a number placeholder.
