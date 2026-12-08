import QtQuick
import Lithic
import "../core"

// the ground: a matrix of faint ink dots over the opaque ground colour, drawn by field.frag.
// Dots under the pointer (read from Pointer, exactly where it is) swell and brighten;
// `reveal` (0..1) opens the field from the centre for the intro; a faint shimmer lives only
// while `ambient`. Without a shader backend it is the same matrix painted once, flat
Item {
    id: root

    // the pointer in this item; a point far outside (x below -1000) means none
    readonly property point pointer: {
        void Pointer.x;
        void Pointer.y;
        return Pointer.inside ? root.mapFromItem(null, Pointer.x, Pointer.y) : Qt.point(-1e4, -1e4);
    }
    property real unit: 1
    property bool ambient: false
    property real reveal: 1
    property color ink: Lithic.fg
    property color ground: Lithic.ground
    property real pitch: 14 * root.unit
    property real radius: 150 * root.unit

    readonly property bool _soft: GraphicsInfo.api === GraphicsInfo.Software
    // the lite film (Look.lite) keeps the field still: no swell, no shimmer
    readonly property bool _hasPointer: !Look.lite && root.pointer.x > -1000 && root.pointer.y > -1000
    property real _time: 0

    // the swell grows in when the pointer arrives and settles away when it leaves; it keeps
    // its last place while it settles
    property point _at: Qt.point(-1e4, -1e4)
    onPointerChanged: {
        if (root._hasPointer)
            root._at = root.pointer;
    }
    property real _radius: root._hasPointer ? root.radius : 0
    Behavior on _radius {
        NumberAnimation {
            duration: Lithic.duration(420)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: [0.16, 1, 0.3, 1, 1, 1]
        }
    }

    FrameAnimation {
        running: root.ambient && root.visible && !root._soft && !Lithic.reduceMotion && !Look.lite
        onTriggered: root._time += Math.min(0.1, frameTime)
    }

    ShaderEffect {
        id: field
        anchors.fill: parent
        visible: !root._soft

        property size size: Qt.size(field.width, field.height)
        property real pitch: Math.max(4, root.pitch)
        property point pointer: root._radius > 0.5 ? root._at : Qt.point(-1e4, -1e4)
        property real radius: root._radius
        property real time: root.ambient && !Look.lite ? root._time : 0
        property color ink: root.ink
        property color ground: root.ground
        property real reveal: root.reveal

        fragmentShader: Qt.resolvedUrl("../shaders/field.frag.qsb")
    }

    Loader {
        anchors.fill: parent
        active: root._soft
        sourceComponent: Canvas {
            id: flat
            readonly property color ink: root.ink
            readonly property color ground: root.ground
            readonly property real pitch: Math.max(4, root.pitch)
            opacity: root.reveal
            onInkChanged: flat.requestPaint()
            onGroundChanged: flat.requestPaint()
            onPitchChanged: flat.requestPaint()
            onWidthChanged: flat.requestPaint()
            onHeightChanged: flat.requestPaint()
            onPaint: {
                const ctx = flat.getContext("2d");
                ctx.fillStyle = flat.ground;
                ctx.fillRect(0, 0, flat.width, flat.height);
                ctx.fillStyle = Lithic.alpha(flat.ink, 0.05);
                const p = flat.pitch;
                const r = Math.max(0.6, p * 0.09);
                const ox = (flat.width % p) / 2 + p / 2;
                const oy = (flat.height % p) / 2 + p / 2;
                ctx.beginPath();
                for (let y = oy; y < flat.height; y += p)
                    for (let x = ox; x < flat.width; x += p) {
                        ctx.moveTo(x + r, y);
                        ctx.arc(x, y, r, 0, Math.PI * 2);
                    }
                ctx.fill();
            }
        }
    }
}
