#!/usr/bin/env bash
# Runs tie on each end-to-end fixture (testdata/e2e), as a user would, then builds the result with
# xcodebuild and Gradle: proof that what tie writes is what Xcode and the Android plugin accept.
#
#   scripts/build-fixtures.sh [fixture…]     (default: all of them)
#
# Needs Xcode, Gradle and the Android SDK; xcodegen for xcodegen and split, tuist for tuist. A
# fixture whose generator isn't installed is skipped with a warning, unless CI is set, where it
# fails. The copies are built in a temporary folder; the repo isn't changed.
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fixtures=("$@")
[ ${#fixtures[@]} -gt 0 ] || fixtures=(xcodegen tuist xcodeproj split)

(cd "$repo" && go build -o "$work/tie" ./cmd/tie)
tie=$work/tie

need() {
  if command -v "$1" >/dev/null; then return 0; fi
  if [ -n "${CI:-}" ]; then echo "error: $1 isn't installed" >&2; exit 1; fi
  echo "warning: $1 isn't installed: skipping $2" >&2
  return 1
}

# run_tie dir [init]: what a user runs; check must pass at the end.
run_tie() {
  (
    cd "$1"
    [ "${2:-}" = init ] && "$tie" init >/dev/null
    "$tie" versions >/dev/null
    "$tie" strings >/dev/null
    "$tie" icons >/dev/null
    "$tie" check
  )
}

build_ios() { # dir kind
  (
    cd "$1"
    case $2 in
      xcodegen) xcodegen generate --quiet ;;
      tuist) tuist generate --no-open >/dev/null ;;
    esac
    for config in Debug Release; do
      xcodebuild -project Notes.xcodeproj -scheme Notes -configuration "$config" \
        -sdk iphonesimulator \
        -derivedDataPath "$work/derived-$2" CODE_SIGNING_ALLOWED=NO -quiet build
      app=$(find "$work/derived-$2/Build/Products" -path "*$config-iphonesimulator/Notes.app" -maxdepth 2)
      version=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$app/Info.plist")
      [ "$version" = 2.3.0 ] || { echo "error: $2 $config built version $version, not 2.3.0" >&2; exit 1; }
      [ -f "$app/pl.lproj/Tie.stringsdict" ] || { echo "error: $2 $config has no Polish strings" >&2; exit 1; }
    done
    echo "✓ $2: iOS builds (Debug, Release), version 2.3.0"
  )
}

build_android() { # dir name
  (
    cd "$1"
    gradle --quiet assembleDebug assembleRelease
    echo "✓ $2: Android builds (debug, release)"
  )
}

for f in "${fixtures[@]}"; do
  echo "== $f"
  cp -R "$repo/testdata/e2e/$f" "$work/$f"
  dir=$work/$f
  case $f in
    xcodegen | tuist | xcodeproj)
      run_tie "$dir" init
      gen=$f
      [ "$f" = xcodeproj ] && gen=xcodebuild
      if need "$gen" "$f's iOS build"; then build_ios "$dir/ios" "$f"; fi
      build_android "$dir/android" "$f"
      ;;
    split)
      for r in notes-ios notes-android; do
        cp -R "$dir/shared" "$dir/$r/shared"
        run_tie "$dir/$r"
      done
      if need xcodegen "split's iOS build"; then build_ios "$dir/notes-ios" xcodegen; fi
      build_android "$dir/notes-android" split
      ;;
    *)
      echo "error: no fixture $f (testdata/e2e has xcodegen, tuist, xcodeproj, split)" >&2
      exit 2
      ;;
  esac
done
