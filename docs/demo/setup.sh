# Sourced, hidden, at the start of docs/demo/demo.tape: builds tie and opens a fresh copy of the
# Notes fixture (an iOS app and an Android app, with strings, icons and versions.json) in a
# temporary folder, so the demo runs the real tie on a real project and never touches testdata/.
export BASH_SILENCE_DEPRECATION_WARNING=1
tie_root=$(pwd)
go build -o "$tie_root/bin/tie" ./cmd/tie || return 1
demo_dir=$(mktemp -d)/notes
cp -R "$tie_root/testdata/e2e/xcodegen" "$demo_dir"
rm -f "$demo_dir/README.md"
cd "$demo_dir" || return 1
export PATH="$tie_root/bin:$PATH"
PS1='\[\e[90m\]$\[\e[0m\] '
clear
