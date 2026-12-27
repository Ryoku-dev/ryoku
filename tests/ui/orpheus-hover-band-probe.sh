#!/usr/bin/env bash
set -euo pipefail

# Loads the real auto-hide hover band offscreen: the HoverHandler block and the
# bandHovered binding are cut out of Scene.qml and run over real kit/Press
# slots, so the test follows the scene instead of a copy of its logic. It
# checks where the band holds (top pixels while hidden, over an island while
# shown, and nowhere else) and that a slot under the band still gets its hover.
# The lost hover of issue 1318 itself shows on a real seat only; offscreen the
# band overlay simply swallows the hover of the items under it, which is the
# same fault, caught here on the old shape of the block.
#
# usage: orpheus-hover-band-probe.sh [scene.qml]   (default: the repo's Scene)

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
scene="${1:-$repo/ryoku/shell/quickshell/shell/subshells/orpheus/qml/Scene.qml}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# shellcheck source=tests/ui/probe-shell-tree.sh
. "$here/probe-shell-tree.sh"
prepare_probe_shell_tree "$repo" "$work"

# cut(block): the balanced block holding an id, from its opening line to its
# closing one. cut(binding): the bandHovered binding, with wrapped lines.
cut_block() {
    awk -v id="$2" '
        { line[NR] = $0 }
        function ob(s) { return gsub(/{/, "{", s) }
        function cb(s) { return gsub(/}/, "}", s) }
        END {
            anchor = 0
            for (i = 1; i <= NR; i++)
                if (line[i] ~ ("id: " id "([^-_a-zA-Z0-9]|$)")) { anchor = i; break }
            if (!anchor) exit 1
            d = 0
            for (i = anchor; i >= 1; i--) {
                d += ob(line[i]) - cb(line[i])
                if (d == 1) { start = i; break }
            }
            if (!start) exit 1
            d = 0
            for (i = start; i <= NR; i++) {
                print line[i]
                d += ob(line[i]) - cb(line[i])
                if (i > start && d == 0) exit 0
            }
            exit 1
        }' "$1"
}
cut_binding() {
    awk '
        { line[NR] = $0 }
        function op(s) { return gsub(/\(/, "(", s) }
        function cp(s) { return gsub(/\)/, ")", s) }
        END {
            for (i = 1; i <= NR; i++) {
                if (line[i] !~ /readonly property bool bandHovered:/) continue
                d = op(line[i]) - cp(line[i])
                print line[i]
                while (d > 0 || line[i + 1] ~ /^[[:space:]]*(&&|\|\|)/) {
                    i++
                    d += op(line[i]) - cp(line[i])
                    print line[i]
                }
                exit 0
            }
            exit 1
        }' "$1"
}

if ! cut_block "$scene" hoverBand >"$work/block" &&
        ! cut_block "$scene" bandHover >"$work/block" ||
        [ ! -s "$work/block" ]; then
    echo "orpheus-hover-band-probe: no band block in $scene" >&2
    exit 1
fi
if ! cut_binding "$scene" >"$work/binding" || [ ! -s "$work/binding" ]; then
    echo "orpheus-hover-band-probe: no bandHovered binding in $scene" >&2
    exit 1
fi

awk -v bind="$work/binding" -v block="$work/block" '
    /@BAND_BOUND@/ { while ((getline l < bind) > 0) print l; close(bind); next }
    /@BAND_BLOCK@/ { while ((getline l < block) > 0) print l; close(block); next }
    { print }' "$here/orpheus-hover-band-probe.qml" >"$work/shell/probe.qml"

plugin="${QML2_IMPORT_PATH:-$HOME/.local/lib/qt6/qml}"
HOME="$work/home" XDG_RUNTIME_DIR="$work/xdg" XDG_CONFIG_HOME="$work/cfg" \
QML_IMPORT_PATH="$work:$plugin" QML2_IMPORT_PATH="$work:$plugin" \
QT_QPA_PLATFORM=offscreen timeout 30 qs -p "$work/shell/probe.qml" \
    >"$work/log" 2>&1 || true

if ! grep -q 'ORPHEUS-HOVER-BAND-PROBE-PASS' "$work/log"; then
    sed -e 's/\x1b\[[0-9;]*m//g' "$work/log" | grep -aE '(ok  |FAIL |ORPHEUS)' | head -40
    sed -e 's/\x1b\[[0-9;]*m//g' "$work/log" | grep -aE 'Error|error' | head -10
    echo "orpheus-hover-band-probe: FAILED" >&2
    exit 1
fi
echo "orpheus-hover-band-probe: the hover band holds where it should and never over a slot"
