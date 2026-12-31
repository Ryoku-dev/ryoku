#!/usr/bin/env bash
# #1369: Internet Angel's quick settings flashed and vanished under another bar.
# The item opens a window of its own; the sidebar's focus grab listed only the
# sidebar's two surfaces, so it cleared and closed the sidebar, taking the panel.
#
#   bash tests/sidebar-own-window.sh
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
shell="$root/ryoku/shell/quickshell/shell"
sidebar="$shell/modules/sidebar/Sidebar.qml"
fail() { echo "sidebar own window: $*" >&2; exit 1; }

grep -Fq 'ownWindow: focusGrab.available && ItemWindow.drawsItself(storeItem)' "$sidebar" \
  || fail "the sidebar does not ask whether the item draws itself"
grep -Fq 'active: root.grabs && panel.backingWindowVisible' "$sidebar" \
  || fail "the focus grab is taken whatever the item draws"
[[ $(grep -c 'mask: root.ownWindow ? noInput' "$sidebar") == 2 ]] \
  || fail "the sidebar's surfaces can still take the item window's clicks"
grep -Fq 'if (!(controlsLoader.item?.holdsWindow ?? false)) stop()' "$shell/ShellBody.qml" \
  || fail "a closed sidebar unloads under an item window that is still up"

qml=/usr/lib/qt6/bin/qml
[[ -x $qml ]] || qml="$(command -v qml6 || command -v qml)"
out="$(QT_QPA_PLATFORM=offscreen QT_FORCE_STDERR_LOGGING=1 timeout 30 "$qml" "$root/tests/sidebar-own-window.qml" 2>&1)" \
  || { echo "$out"; exit 1; }
grep 'PASS:' <<<"$out" || { echo "$out"; exit 1; }
