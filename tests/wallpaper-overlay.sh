#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
desktop="$root/ryoku/shell/quickshell/shell/modules/desktop"
grep -Fq 'overlay: Services.Shells.wallpaperOverlay' "$desktop/Desktop.qml" \
  || { echo 'FAIL: Desktop.qml does not mount the wallpaper overlay'; exit 1; }
qml=/usr/lib/qt6/bin/qml
[[ -x $qml ]] || qml="$(command -v qml6 || command -v qml)"
out="$(QT_QPA_PLATFORM=offscreen QT_FORCE_STDERR_LOGGING=1 timeout 30 "$qml" "$root/tests/wallpaper-overlay.qml" -- "file://$desktop/WallpaperOverlay.qml" 2>&1)" \
  || { echo "$out"; exit 1; }
grep 'PASS:' <<<"$out" || { echo "$out"; exit 1; }
