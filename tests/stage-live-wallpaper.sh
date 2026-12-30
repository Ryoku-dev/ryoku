#!/usr/bin/env bash
# #1340: a Wallpaper Engine scene is drawn by its own full-screen surface, which
# cannot follow the Stage Editor's card, so the backdrop paints its still there.
set -euo pipefail

root=${RYOKU_PATH:-$(cd "$(dirname "$0")/.." && pwd)}
modules="$root/ryoku/shell/quickshell/shell/modules"

fail() { printf 'stage live wallpaper: %s\n' "$*" >&2; exit 1; }

grep -Fq 'visible: !view.live || (view.framed && view.url !== "")' "$modules/wallpaper/Backdrop.qml" \
  || fail 'Backdrop.qml hides its still while the editor frames a live wallpaper'
grep -Fq 'framed: root.stageEditing' "$modules/desktop/Desktop.qml" \
  || fail 'Desktop.qml does not tell the backdrop the editor frames it'

# the desktop surface joins the top layer while editing, so the bar goes above it
for scene in "$root"/ryoku/shell/quickshell/shell/subshells/{orpheus,kairos}/qml/Scene.qml; do
  grep -Eq 'StageFrame\.framing\([a-zA-Z]+\.screenName\) \? WlrLayer\.Overlay : WlrLayer\.Top' "$scene" \
    || fail "${scene#"$root"/} leaves its bar under the editor's card"
done
