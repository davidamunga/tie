# The README's demo: the real tie on a copy of the Notes fixture.
# Render it from the repo root with VHS (brew install vhs), on macOS:
#   vhs docs/demo/demo.tape
# Re-render it when tie's output changes.

Output docs/assets/demo.gif

Set Shell "bash"
Set FontFamily "JetBrains Mono"
Set FontSize 18
Set LineHeight 1.35
Set Width 1280
Set Height 720
Set Padding 28
Set WindowBar Colorful
Set WindowBarSize 36
Set BorderRadius 12
Set Margin 24
Set MarginFill "#F5F3EE"
Set TypingSpeed 35ms
Set CursorBlink false
# tie's colours: ink, paper, iOS blue and Android green.
Set Theme { "name": "tie", "black": "#15171C", "red": "#FF6B6B", "green": "#3DDC84", "yellow": "#FEC84D", "blue": "#4C9DFF", "magenta": "#C792EA", "cyan": "#5FD7FF", "white": "#F5F3EE", "brightBlack": "#6B6F76", "brightRed": "#FF8A8A", "brightGreen": "#6BE6A4", "brightYellow": "#FFD97A", "brightBlue": "#7AB6FF", "brightMagenta": "#D8B4FE", "brightCyan": "#8BE4FF", "brightWhite": "#FFFFFF", "background": "#15171C", "foreground": "#F5F3EE", "selection": "#2A2D35", "cursor": "#3DDC84" }

Hide
Type "source docs/demo/setup.sh" Enter
Sleep 6s
Show

# 1. Find the apps.
Type "# Two native apps: an Xcode project and a Gradle project" Enter
Sleep 400ms
Type "tie init" Sleep 300ms Enter
Sleep 3.5s
Ctrl+L

# 2. Write each platform's files.
Type "tie sync" Sleep 300ms Enter
Sleep 2.5s
Ctrl+L

# 3. A string changes: check names both files, sync writes them.
Type "# Change a string in strings/..." Enter
Sleep 300ms
Type `sed -i '' 's/"Save"/"Save note"/' strings/en-US/app.json` Sleep 300ms Enter
Sleep 300ms
Type "tie check" Sleep 300ms Enter
Sleep 2.5s
Type "tie sync strings" Sleep 300ms Enter
Sleep 2.5s
Ctrl+L

# 4. Release both apps together, or fix one alone.
Type "# Release both apps together..." Enter
Sleep 300ms
Type "tie bump minor" Sleep 300ms Enter
Sleep 1.8s
Type "# ...or ship a fix for one of them" Enter
Sleep 300ms
Type "tie bump patch --platform android" Sleep 300ms Enter
Sleep 1.8s
Type "tie check" Sleep 300ms Enter
Sleep 2s
Ctrl+L

# 5. A hand edit to a generated file fails the check, with the fix.
Type "# Someone edits a generated file by hand..." Enter
Sleep 300ms
Type "sed -i '' 's/2.4.0/2.5.0/' ios/Notes/Version.xcconfig" Sleep 300ms Enter
Sleep 300ms
Type "tie check" Sleep 300ms Enter
Sleep 3s
Type "tie sync versions" Sleep 300ms Enter
Sleep 1.5s
Type "tie check" Sleep 300ms Enter
Sleep 3s
