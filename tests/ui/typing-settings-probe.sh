#!/usr/bin/env bash
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/../.."
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

mkdir -p "$work/Ryoku"
ln -s "$repo/ryoku/ui" "$work/Ryoku/Ui"
cp -a "$repo/ryoku/shell/quickshell/keys/typing" "$work/typing"
cp "$here/typing-settings-probe.qml" "$work/probe.qml"

QT_QPA_PLATFORM=offscreen QML2_IMPORT_PATH="$work:${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}" \
  timeout 30 qs -p "$work/probe.qml" >"$work/log" 2>&1 || true
grep -q TYPING-SETTINGS-PROBE-PASS "$work/log" || { sed -n '1,120p' "$work/log"; exit 1; }
grep -Eq ' ERROR|TypeError|ReferenceError' "$work/log" && { sed -n '1,120p' "$work/log"; exit 1; }
echo "typing-settings-probe: every settings row spans its card, and the finger guide editor keeps the rail working"
