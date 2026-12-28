#!/usr/bin/env bash
# visualizer-seat-probe: the hand-over of a look between the desktop and its own
# subsurface, with the real seat, view, window, cover and stage layer on a
# headless weston. Frames really swap, so it checks that the look never belongs
# to neither surface, that a hidden view holds still, which looks never leave,
# and that the composited picture is the same pixels either way. Only the data
# singletons (config, audio, palette, performance, stage) are stand-ins.
# Needs weston and python-pillow. VIZ_RUNS picks the runs: an output scale, or
# "slow" for a desktop that draws once a second.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
# shellcheck source=tests/ui/seat-probe.sh
. "$here/seat-probe.sh"
seat_tree visualizer-seat-probe
seat_layer_z deskStub
mkdir -p "$t/modules/visualizer/Singletons"

viz="$src/shell/modules/visualizer"
cp "$viz"/{InlineVisualizer,VisualizerSeat,VisualizerView,Motion,AuraMotion}.qml \
    "$t/modules/visualizer/"
cp "$viz/Singletons/VizItem.qml" "$t/modules/visualizer/Singletons/"
d="$t/modules/visualizer/Singletons"
stub "$d/Config.qml" '    property bool enabled: false
    property bool adaptive: false
    property int fps: 30
    property var list: []
    readonly property int count: root.list.length
    property int active: 0
    readonly property string activeId: root.list.length ? root.list[0].id : ""
    property int activeGovTier: 0
    function idAt(i) { return root.list[i] ? root.list[i].id : ""; }
    function dataById(id) { return root.list.find(row => row.id === id) || ({}); }
    function previewAt(id) { return null; }'
stub "$d/Spectrum.qml" '    property bool silent: true
    property var levels: []
    property real energy: 0'
stub "$d/Waveform.qml" '    property bool silent: true
    property var samples: []'
stub "$d/Scheme.qml" '    function lstarAt(x, y, w, h) { return 40; }
    function side(l) { return 1; }
    function colorAt(t, l, s) { return Qt.rgba(1, t, 0.2, 1); }'
stub "$d/Performance.qml" '    property bool visualizerHardFrozen: false
    property bool visualizerFrozen: false
    property bool visualizerResident: true'
{
    for n in Config Spectrum Waveform Scheme Performance; do echo "singleton $n $n.qml"; done
    echo 'VizItem VizItem.qml'
} >"$d/qmldir"

seat_stage '' ''
printf 'module shell.services\nNothing 1.0 Nothing.qml\n' >"$t/services/qmldir"
printf 'import QtQml\nQtObject {}\n' >"$t/services/Nothing.qml"

# one cut-out over the look: an opaque block and a translucent disc
python3 -I - "$work/cut.png" "$work/cut2.png" <<'PY'
import sys
from PIL import Image, ImageDraw
for path, tone in zip(sys.argv[1:], ((20, 200, 90), (30, 120, 220))):
    im = Image.new("RGBA", (800, 600), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    d.rectangle((120, 330, 260, 560), fill=tone + (255,))
    d.ellipse((270, 320, 400, 470), fill=(200, 60, 220, 128))
    im.save(path)
PY

failed=0
for pick in ${VIZ_RUNS:-1 2 slow}; do
    scale=$pick slow='' refresh=60000
    [[ $pick != slow ]] || { scale=1 slow=1 refresh=1000; }
    shots="$work/shots/$pick"
    seat_run "$pick" "$scale" "$refresh" PROBE_CUT="file://$work/cut.png" \
        PROBE_CUT2="file://$work/cut2.png" PROBE_SLOW="$slow"
    seat_verdict visualizer-seat-probe "$pick" || continue
    [[ -z $slow ]] || continue

    # the same picture whichever surface draws the look, and not a blank one
    read -r drawn _ < <(seat_diff "$shots/home.png" "$shots/bare.png" 24)
    read -r moved worst < <(seat_diff "$shots/home.png" "$shots/away.png" 4)
    echo "scale $scale: look covers $drawn px, $moved px differ between surfaces (worst $worst)"
    if ((drawn < 3000)); then
        echo "visualizer-seat-probe: scale $scale: the look is not in the picture" >&2
        failed=1
    fi
    if ((moved != 0)); then
        echo "visualizer-seat-probe: scale $scale: its own window paints a different picture" >&2
        failed=1
    fi
done

((failed == 0)) || exit 1
echo "visualizer-seat-probe: PASS"
