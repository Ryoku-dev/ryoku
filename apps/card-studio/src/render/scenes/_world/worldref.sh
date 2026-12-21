#!/usr/bin/env bash
# worldref.sh '<state json>' out.png: the Hub's own World.qml alone at one SceneState, saved at its
# explicit 1260 x 1760 from a private headless weston. weston and qml get only PATH and LANG of this
# environment, temp HOME and XDG roots and a private XDG_RUNTIME_DIR, so neither reaches the owner's
# session bus, display or settings (README.md). The picture is a QML reference: keep it outside the
# repo and the notes. SCENES names another scenes folder (a private copy with a part switched off,
# say); the default is this tree's Hub. Without a picture saved it exits non-zero.
[ -n "$1" ] && [ -n "$2" ] || { echo "usage: worldref.sh '<state json>' out.png" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
scenes=$(realpath -m "${SCENES:-$here/../../../../../../ryoku/hub/quickshell/components/about/scenes}")
[ -f "$scenes/World.qml" ] || { echo "worldref.sh: no World.qml in $scenes" >&2; exit 2; }
out=$(realpath -m "$2")
rm -f "$out"
d=$(mktemp -d "${TMPDIR:-/var/tmp}/worldref.XXXXXX")
trap 'kill $weston 2>/dev/null; wait $weston 2>/dev/null; rm -rf "$d"' EXIT
mkdir -p "$d/run" "$d/home" "$d/cache" "$d/config" "$d/data" "$d/state" && chmod 700 "$d/run"
box=(env -i PATH="$PATH" LANG="${LANG:-C.UTF-8}" HOME="$d/home" XDG_CACHE_HOME="$d/cache" XDG_CONFIG_HOME="$d/config"
    XDG_DATA_HOME="$d/data" XDG_STATE_HOME="$d/state" XDG_RUNTIME_DIR="$d/run")
cat > "$d/ref.qml" <<'QML'
import QtQuick
import QtQuick3D

Window {
    id: win
    readonly property var args: Qt.application.arguments.slice(Qt.application.arguments.indexOf("--") + 1)
    readonly property var s: JSON.parse(args[0])
    readonly property var presets: ["pond", "city", "garden", "aurora", "cosmos", "mesh", "cloud"]
    property bool drawn: false
    width: 1260; height: 1760; visible: true; color: "black"
    Item {
        id: frame
        anchors.fill: parent
        // SceneView's state as World reads it (host), from the JSON
        QtObject {
            id: host
            readonly property var worlds: ["pond", "city", "garden", "aurora", "cosmos", "mesh", "cloud", "dragon", "tidepool"]
            property string preset: win.s.preset
            property bool night: !!win.s.night
            property string cloud: win.s.cloud || ""
            property real seconds: win.s.seconds || 0
            property real phase: seconds * Math.PI / 3
            property real yaw: win.s.yaw || 0
            property real pitch: win.s.pitch || 0
            property real zoom: win.s.zoom || 1
            property real opening: win.s.opening || 0
            property real ripple: win.s.ripple || 0
            property real wind: win.s.wind || 0
            property real amount: win.s.amount ?? .8
            property point touch: Qt.point(win.s.touch ? win.s.touch[0] : .5, win.s.touch ? win.s.touch[1] : .5)
            property vector2d ground: Qt.vector2d(win.s.ground ? win.s.ground[0] : 0, win.s.ground ? win.s.ground[1] : 0)
            property int grabbed: win.s.grabbed ?? -1
            property real bend: win.s.bend || 0
            property real releaseBend: win.s.releaseBend || 0
            property bool reducedMotion: false
            readonly property var defaultMesh: [
                { color: "#231057", x: .15, y: .14, toX: .39, toY: .29 },
                { color: "#ff6178", x: .8, y: .26, toX: .6, toY: .1 },
                { color: "#16ded2", x: .22, y: .71, toX: .44, toY: .91 },
                { color: "#7345ff", x: .79, y: .83, toX: .65, toY: .63 }
            ]
            property var mesh: {
                const points = win.s.mesh || defaultMesh;
                const mixAt = (1 - Math.cos(phase)) * .5;
                const z = zoom / (1 + opening * .43);
                return { points, projected: points.map(p => Qt.vector2d(
                    .5 + yaw / 180 + (p.x + (p.toX - p.x) * mixAt - .5) * z,
                    .5 + pitch / 130 + (p.y + (p.toY - p.y) * mixAt - .5) * z)) };
            }
        }
        Loader {
            id: world
            anchors.fill: parent
            source: win.args[2] + "/World.qml"
            readonly property var stateData: host
            // grid: the _world debug scene's bars, and its square on the tapped ground
            onLoaded: {
                if (!win.s.grid)
                    return;
                const y = host.preset === "aurora" ? -36 : 1;
                const bars = [];
                for (let i = -10; i <= 10; i++) {
                    bars.push([i * 50, y + .8, 0, 1.2, 1.6, 1000, i ? "#8d86c9" : "#4f8cff", 0, 0, 0]);
                    bars.push([0, y + .6, i * 50, 1000, 1.2, 1.2, i ? "#8d86c9" : "#ff5a4f", 0, 0, 0]);
                }
                Qt.createComponent(win.args[2] + "/Batch.qml").createObject(item.scene, { elements: bars, lit: false });
                const square = Qt.createQmlObject('import QtQuick3D; Model { source: "#Cube"; scale: Qt.vector3d(.12,.02,.12);'
                    + ' materials: DefaultMaterial { lighting: DefaultMaterial.NoLighting; diffuseColor: "#ffd34f" } }', item.scene);
                square.position = Qt.binding(() => Qt.vector3d(host.ground.x, y + 2, host.ground.y));
            }
        }
    }
    function quit(code, why) {
        console.error("worldref: " + why);
        Qt.exit(code);
    }
    // mapTo3DScene answers (0, 0, 0) until Qt has drawn the camera once, so a tap waits for the
    // first frame: [x, y] of the view through World's own hitGround, the ripple at full, the ground
    // logged. The picture comes once the tapped world has settled.
    onFrameSwapped: {
        if (drawn)
            return;
        drawn = true;
        if (!s || presets.indexOf(s.preset) < 0)
            return quit(2, "the preset is one of " + presets.join(", "));
        if (world.status !== Loader.Ready)
            return quit(1, "World.qml did not load");
        if (s.tap) {
            host.touch = Qt.point(s.tap[0], s.tap[1]);
            host.ground = world.item.hitGround(s.tap[0] * 1260, s.tap[1] * 1760);
            host.ripple = 1;
            console.log("worldref ground", host.ground.x, host.ground.y);
        }
        settle.start();
    }
    Timer {
        id: settle
        interval: 1200
        onTriggered: frame.grabToImage(r => r.saveToFile(win.args[1]) ? Qt.exit(0) : win.quit(1, "no picture at " + win.args[1]),
            Qt.size(1260, 1760))
    }
}
QML
"${box[@]}" weston --backend=headless --renderer=gl --width=1300 --height=1800 \
    --socket=wl-ref --idle-time=0 >"$d/weston.log" 2>&1 &
weston=$!
i=0
while [ ! -S "$d/run/wl-ref" ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
"${box[@]}" WAYLAND_DISPLAY=wl-ref QT_QPA_PLATFORM=wayland QT_SCALE_FACTOR=1 QT_FORCE_STDERR_LOGGING=1 \
    timeout 60 /usr/lib/qt6/bin/qml "$d/ref.qml" -- "$1" "$out" "file://$scenes"
