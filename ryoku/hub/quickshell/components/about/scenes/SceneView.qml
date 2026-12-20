pragma ComponentBehavior: Bound
import QtQuick

// Only app-owned worlds are loaded. Card settings supply numbers, never source paths.
Item {
    id: root

    property var settings: ({})
    property bool playing: false
    property bool interactive: false
    property real time: -1
    property bool reducedMotion: false
    readonly property bool ready: (stage.status === Loader.Ready && (!illustration || !!stage.item?.drawn)) || (fallback
        && (preset === "cloud" ? !!poster.image?.complete : still.status === Image.Ready))
    readonly property var scene: stage.item
    readonly property bool illustration: preset === "dragon" || preset === "tidepool"
    readonly property bool fallback: (!illustration && GraphicsInfo.api === GraphicsInfo.Software) || stage.status === Loader.Error
    readonly property var worlds: ["pond", "city", "garden", "aurora", "cosmos", "mesh", "cloud", "dragon", "tidepool"]
    readonly property string preset: worlds.includes(settings?.preset) ? settings.preset : "pond"
    readonly property string cloud: preset === "cloud" ? settings?.cloud || "" : ""
    readonly property bool night: !!settings?.night
    readonly property real wind: settings?.wind || 0
    readonly property real amount: settings?.amount ?? 0.8
    readonly property bool orbitOnly: preset === "dragon"
    readonly property real zoom: orbitOnly ? 1 : (settings?.zoom || 1) * pinch
    readonly property real yaw: (settings?.yaw || 0) + pan + (orbitOnly ? 0 : opening * 32)
    readonly property real pitch: (settings?.pitch || 0) + lift + (orbitOnly ? 0 : opening * 10)
    readonly property real seconds: reducedMotion ? 0 : time >= 0 ? time : elapsed
    readonly property real phase: seconds * Math.PI / 3
    readonly property var defaultMesh: [
        { color:"#231057", x:.15, y:.14, toX:.39, toY:.29 },
        { color:"#ff6178", x:.8, y:.26, toX:.6, toY:.1 },
        { color:"#16ded2", x:.22, y:.71, toX:.44, toY:.91 },
        { color:"#7345ff", x:.79, y:.83, toX:.65, toY:.63 }
    ]
    readonly property alias mesh: handles
    signal meshEdited(var points)
    property real elapsed: 0
    property real pan: 0
    property real lift: 0
    property real pinch: 1
    property real opening: 0
    property real ripple: 0
    property vector2d ground: Qt.vector2d(0,0)
    property int grabbed: -1
    property real bend: 0
    property real releaseBend: 0
    property point touch: Qt.point(0.5, 0.5)
    clip: true

    function stopEffects() {
        reveal.stop();
        wave.stop();
        opening = ripple = bend = releaseBend = 0;
        grabbed = -1;
    }
    onReducedMotionChanged: if (reducedMotion) stopEffects()
    onPresetChanged: {
        pan = lift = 0;
        pinch = 1;
        stopEffects();
    }

    function replay() {
        if (orbitOnly) {
            elapsed = 0;
            return;
        }
        if (!reducedMotion)
            reveal.restart();
    }
    function turn(dx, dy) {
        if (orbitOnly) {
            pan = (pan + dx) % 360;
            const base = settings?.pitch || 0;
            lift = Math.min(45 - base, Math.max(-14 - base, lift + dy));
            return;
        }
        const reach = preset === "cloud" ? 180 : 66;
        pan = Math.min(reach, Math.max(-reach, pan + dx));
        lift = Math.min(25, Math.max(-25, lift + dy));
    }
    function tap(x, y) {
        if (orbitOnly)
            return;
        touch = Qt.point(x, y);
        if (scene && (preset === "pond" || preset === "city" || preset === "aurora"))
            ground = scene.hitGround(x * width, y * height);
        if (!reducedMotion)
            wave.restart();
    }

    NumberAnimation {
        id: reveal
        target: root
        paused: running && !root.playing
        property: "opening"
        from: 1
        to: 0
        duration: 1800
        easing.type: Easing.OutCubic
    }
    NumberAnimation {
        id: wave
        target: root
        paused: running && !root.playing
        property: "ripple"
        from: 1
        to: 0
        duration: 1700
    }
    FrameAnimation {
        running: root.visible && !root.fallback && root.playing && !root.reducedMotion && root.time < 0
        onTriggered: root.elapsed = (root.elapsed + Math.min(frameTime, 0.1)) % 6
    }
    Loader {
        id: stage
        anchors.fill: parent
        active: root.illustration || root.GraphicsInfo.api !== GraphicsInfo.Software
        source: root.preset === "dragon" ? Qt.resolvedUrl("Dragon.qml")
            : root.preset === "tidepool" ? Qt.resolvedUrl("Tidepool.qml") : Qt.resolvedUrl("World.qml")
        readonly property var stateData: root
    }
    Image {
        id: still
        visible: root.fallback && root.preset !== "cloud"
        anchors.fill: parent
        source: root.fallback && root.preset !== "cloud" ? Qt.resolvedUrl(root.preset + (root.night ? "-night" : "") + ".webp") : ""
        fillMode: Image.PreserveAspectCrop
    }
    Loader {
        id: poster
        anchors.fill: parent
        readonly property var image: item
        active: root.fallback && root.preset === "cloud"
        sourceComponent: CloudPoster { host: root }
    }
    MouseArea {
        anchors.fill: parent
        enabled: root.interactive && !root.fallback
        preventStealing: true
        cursorShape: pressed ? Qt.ClosedHandCursor : Qt.OpenHandCursor
        property point origin
        property bool branchDrag: false
        property point previous
        onPressed: mouse => {
            origin = previous = Qt.point(mouse.x, mouse.y);
            root.grabbed = root.preset === "garden" && root.scene ? root.scene.branchAt(mouse.x, mouse.y) : -1;
            branchDrag = root.grabbed >= 0;
        }
        onPositionChanged: mouse => {
            if (branchDrag) {
                root.bend = Math.max(-37,Math.min(37,(origin.x - mouse.x)*152 / width));
                return;
            }
            root.turn((previous.x - mouse.x) * (root.orbitOnly ? 280 : 130) / width, (mouse.y - previous.y) * 88 / height);
            previous = Qt.point(mouse.x, mouse.y);
        }
        onCanceled: root.bend = 0
        onReleased: mouse => {
            root.releaseBend = root.bend;
            root.bend = 0;
            if (branchDrag || Math.hypot(mouse.x - origin.x, mouse.y - origin.y) < 5)
                root.tap(mouse.x / width, mouse.y / height);
        }
        onWheel: wheel => {
            if (root.orbitOnly) {
                wheel.accepted = false;
                return;
            }
            root.pinch = Math.max(0.8, Math.min(1.6, root.pinch + wheel.angleDelta.y / 1200));
        }
        onDoubleClicked: {
            if (root.orbitOnly)
                return;
            root.pan = root.lift = 0;
            root.pinch = 1;
            root.replay();
        }
    }
    MeshHandles {
        id: handles
        anchors.fill: parent
        host: root
        visible: root.preset === "mesh"
        enabled: root.interactive && !root.fallback
    }
}
