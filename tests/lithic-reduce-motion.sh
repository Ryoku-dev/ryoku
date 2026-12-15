#!/usr/bin/env bash
# The QML library follows the desktop's reduced motion (shell.json theme.motion.reduce), as the
# Go library does. An app that does not bind Lithic.reduceMotion itself, such as Ryofiles or
# Ryomanager, kept every move while the reader had asked for none.
#
#   bash tests/lithic-reduce-motion.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/ryoku"
runner="$(qmake6 -query QT_HOST_BINS)/qmltestrunner"
for reduce in true false; do
    printf '{"theme":{"motion":{"reduce":%s,"scale":1}}}\n' "$reduce" > "$tmp/ryoku/shell.json"
    want=0
    [ "$reduce" = true ] && want=1
    env XDG_CONFIG_HOME="$tmp" XDG_CACHE_HOME="$tmp/cache" REDUCE_WANT="$want" \
        QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
        "$runner" -import "$root/docs/lithic/library/qml" -input "$root/tests/lithic-reduce-motion.qml"
done
echo "lithic-reduce-motion: passed"
