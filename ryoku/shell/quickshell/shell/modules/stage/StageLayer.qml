pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Effects
import Ryoku.Ui.Singletons
import shell.services
import stage.services
import "../wallpaper" as WallpaperMod
import "Singletons"

// One stage layer: an alpha PNG drawn back-to-front inside the desktop surface
// (docs/stage.md). Edge softness, drop shadow and its angle are the global Look
// every layer inherits (Config); the layer's own `depth` (near..far) scales the
// cursor drift by the shared motion Amount, and the idle animation and music
// reaction are global too. Depth is this same renderer with motionEnabled off:
// no drift, no idle, no overscan, so the still cut sits pixel-locked over the
// wallpaper's own subject and there is never a second, ghosted subject.
Item {
    id: root

    property int layerIndex: 1
    property string screenName: ""
    property string wallPath: ""
    property string mode: "off"
    property string url: ""
    property string fit: "Cover"
    property real mouseNX: 0
    property real mouseNY: 0
    property real energy: 0
    property bool spatial: false
    // Another window's copy of a layer takes its motion from the original, so
    // both stay on the same pixel; null for the layer that moves itself.
    property var follows: null
    readonly property alias shiftX: shift.x
    readonly property real shiftY: shift.y + idle.y
    // The cut is fully in: decoded, faded up, and not dimmed by a running job.
    readonly property bool settled: !root.layerShown || img.opacity === 1

    readonly property int i: root.layerIndex - 1
    readonly property bool motionEnabled: root.mode === "parallax"
    readonly property var motion: Config.motionOf("parallax")
    readonly property bool layerShown: root.url !== ""
        && (root.mode === "depth" || root.mode === "parallax")
        && StageBackend.layerEnabled(root.wallPath, root.i)

    anchors.fill: parent
    visible: root.layerShown

    // near (depth 0) drifts most, far (depth 1) least; the whole stack scales by
    // the shared Amount so Subtle/Normal/Strong tune every layer at once.
    readonly property real _depth: StageBackend.layerDepth(root.wallPath, root.i)
    readonly property real _near: 0.35 + (1 - root._depth) * 0.9
    readonly property real _baseMax: root.width * 0.04
    readonly property real _edge: Config.edge(root.mode)
    readonly property var _wallpaperGeometry: WallpaperLayout.geometryFor(root.screenName)
    readonly property real _shStrength: Config.shadow(root.mode)
    readonly property real _shAngle: Config.shadowAngle(root.mode) * Math.PI / 180

    function _fillMode(im) {
        switch (root.fit) {
        case "Contain": return Image.PreserveAspectFit;
        case "Fill": return Image.Stretch;
        case "ScaleDown":
            return (im.sourceSize.width <= root.width && im.sourceSize.height <= root.height) ? Image.Pad : Image.PreserveAspectFit;
        default: return Image.PreserveAspectCrop;
        }
    }

    // Pointer drift: Follow mouse gates it, Sensitivity scales the pointer's
    // pull, Range scales how far a layer may travel (the Parallax tab's knobs).
    readonly property real _pointerGain: (root.motionEnabled
            && Config.followMouse("parallax"))
        ? Config.sensitivity("parallax") * Config.range("parallax")
            * Config.amountFactor("parallax") * root._near : 0
    // Counter-slide parallax cut-outs so their edges move against stationary desktop cards.
    readonly property real _nearGain: root.spatial && root.motionEnabled
            && Config.followMouse("parallax")
        ? Config.sensitivity("parallax") * Config.range("parallax")
            * Config.amountFactor("parallax") : 0
    function _driftX() { return root.spatial
        ? -root.mouseNX * root.width * 0.005 * root._nearGain
        : root.mouseNX * root._baseMax * root._pointerGain; }
    function _driftY() { return root.spatial
        ? -root.mouseNY * root.height * 0.005 * root._nearGain
        : root.mouseNY * root._baseMax * root._pointerGain; }

    // Music lifts near layers more than far ones, so the stack pulses with depth.
    function _musicY() {
        if (!root.motionEnabled || root.motion.music !== true) return 0;
        return -root.energy * 34 * root.motion.musicLevel
            * Config.amountFactor("parallax") * root._near;
    }

    // Idle motion is restricted to Parallax; Depth must remain still.
    readonly property bool _idleOn: root.motionEnabled
        && root.motion.idle !== "none"
    property real animT: 0
    Timer {
        id: animTick
        interval: 50
        repeat: true
        running: root.layerShown && root._idleOn && !root.follows
        onTriggered: root.animT += 50
    }
    readonly property real _phase: (root.follows ? root.follows.animT : root.animT)
        / 1000 * root.motion.speed
    readonly property real _idleY: (root._idleOn && root.motion.idle === "float")
        ? Math.sin(root._phase * 1.1) * 6 * Config.amountFactor("parallax") : 0
    readonly property real _idleScale: (root._idleOn
            && root.motion.idle === "breathe")
        ? 1 + 0.02 * Config.amountFactor("parallax")
            * (0.5 + 0.5 * Math.sin(root._phase * 0.9)) : 1
    readonly property real _idleRot: (root._idleOn && root.motion.idle === "sway")
        ? Math.sin(root._phase * 0.7) * 1.6
            * Config.amountFactor("parallax") * root._near : 0

    readonly property var _wallJob: StageBackend.jobFor(root.wallPath)
    readonly property bool _busyHere: root.layerIndex === 1 && root.url !== ""
        && root._wallJob && root._wallJob.kind === "scene"

    Item {
        id: visual
        anchors.fill: parent
        transform: [
            Translate {
                id: shift
                x: root.follows ? root.follows.shiftX : root._driftX()
                y: root.follows ? root.follows.shiftY : root._driftY() + root._musicY()
                Behavior on x {
                    enabled: !root.follows
                    SmoothedAnimation { velocity: 320; duration: 70 }
                }
                Behavior on y {
                    enabled: !root.follows
                    SmoothedAnimation { velocity: 320; duration: 70 }
                }
            },
            // Never smooth the float: a Behavior restarts Qt's animation driver
            // on each 50 ms step, and each restart redraws every shell window.
            Translate {
                id: idle
                y: root.follows ? 0 : root._idleY
            }
        ]

        WallpaperMod.WallpaperFramedPlane {
            id: framedLayer
            anchors.fill: parent
            screenName: root.screenName
            framingKey: root.wallPath
            imageWidth: root._wallpaperGeometry?.imageWidth ?? img.sourceSize.width
            imageHeight: root._wallpaperGeometry?.imageHeight ?? img.sourceSize.height

            Image {
                id: img
                anchors.fill: parent
                source: root.url
                cache: false
                asynchronous: true
                fillMode: framedLayer.framed ? Image.PreserveAspectCrop : root._fillMode(img)
                sourceSize.width: root.width
                sourceSize.height: root.height
                scale: root._idleScale * (root.spatial ? StageBackend.spatialZoom : 1)
                rotation: root._idleRot
                opacity: (status === Image.Ready ? 1 : 0) * (root._busyHere ? 0.45 : 1)
                Behavior on opacity { NumberAnimation { duration: 320; easing.type: Easing.OutCubic } }

                // Edge feather and the angled cast shadow set the cut-out into
                // the scene; the FBO stays off when both are zero.
                layer.enabled: root._edge > 0.001 || root._shStrength > 0.001
                layer.effect: MultiEffect {
                    blurEnabled: root._edge > 0.001
                    blurMax: 16
                    blur: root._edge
                    shadowEnabled: root._shStrength > 0.001
                    shadowColor: Qt.rgba(0, 0, 0, 0.72 * root._shStrength)
                    shadowBlur: 0.55 + 0.45 * root._shStrength
                    shadowHorizontalOffset: Math.round(Math.cos(root._shAngle) * 20 * root._shStrength)
                    shadowVerticalOffset: Math.round(Math.sin(root._shAngle) * 20 * root._shStrength)
                }
            }
        }
    }

    Item {
        anchors.centerIn: parent
        width: 96
        height: 96
        visible: root._busyHere && !root.follows
        Canvas {
            id: ring
            anchors.fill: parent
            property real phase: 0.12
            onPhaseChanged: ring.requestPaint()
            onVisibleChanged: ring.requestPaint()
            Component.onCompleted: ring.requestPaint()
            NumberAnimation on phase {
                from: 0
                to: 1
                duration: 950
                loops: Animation.Infinite
                running: ring.visible && !Tokens.reduceMotion
            }
            onPaint: {
                const ctx = getContext("2d");
                const w = width, cx = w / 2, cy = height / 2, r = w / 2 - 6;
                ctx.reset();
                ctx.lineWidth = 6;
                ctx.lineCap = "round";
                ctx.strokeStyle = Qt.rgba(1, 1, 1, 0.25);
                ctx.beginPath();
                ctx.arc(cx, cy, r, 0, 2 * Math.PI);
                ctx.stroke();
                ctx.strokeStyle = Theme.primary;
                const start = -Math.PI / 2 + 2 * Math.PI * ring.phase;
                ctx.beginPath();
                ctx.arc(cx, cy, r, start, start + Math.PI * 0.62);
                ctx.stroke();
            }
        }
        MouseArea {
            anchors.fill: parent
            cursorShape: Qt.PointingHandCursor
            onClicked: StageBackend.cancel()
        }
    }
}
