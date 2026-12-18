#!/usr/bin/env bash
# The Formats list on the installer's keyboard page opens on one mouse click (#1160).
#
#   bash tests/shinkigen-formats-picker.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
runner="$(qmake6 -query QT_HOST_BINS)/qmltestrunner"
env XDG_CONFIG_HOME="$tmp" XDG_CACHE_HOME="$tmp/cache" \
    QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    "$runner" -import "$root/docs/lithic/library/qml" -input "$root/tests/shinkigen-formats-picker.qml"
echo "shinkigen-formats-picker: passed"
