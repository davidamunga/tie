# split

iOS and Android in separate repos, notes-ios and notes-android, each with its own one-platform
tie.json whose sources point into shared/: in real life a git submodule both repos check out.
The test copies shared/ into each repo, runs tie, and checks that both apps get the same strings,
icon and version. The golden output is ../split.golden.
