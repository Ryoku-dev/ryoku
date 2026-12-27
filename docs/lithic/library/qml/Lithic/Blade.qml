import QtQuick
import QtQuick.Shapes

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property real fraction: 0
    property real explicitWidth: -1
    property alias progress: root.fraction
    property color fill: Lithic.fg2
    property alias bladeColor: root.fill
    property color track: Lithic.paint("progressRest", _s)
    property alias trackColor: root.track
    readonly property real bladeWidth: Math.max(0, Math.min(width,
        explicitWidth >= 0 ? explicitWidth : fraction * width))
    implicitHeight: root._s.size.bladeTrack
    // read on the item: a transform is not an Item, so it inherits no mirroring of its own
    readonly property bool _mirrored: LayoutMirroring.enabled
    transform: Scale { origin.x: root.width / 2; xScale: root._mirrored ? -1 : 1 }

    readonly property bool _round: root._s.shape === "round"
    readonly property real _between: root._s.look.progress === "gap" && bladeWidth > 0 && track.a > 0 ? Math.min(root._s.size.progressGap, height) : 0
    CutRect {
        visible: root._round && width >= 0.5
        x: root._between > 0 ? root.bladeWidth + root._between : 0
        width: Math.max(0, root.width - x)
        height: root.height
        fill: root.track
        part: "progress"
    }
    CutRect {
        visible: root._round && width >= 0.5
        width: root.bladeWidth
        height: root.height
        fill: root.fill
        part: "progress"
    }

    Shape {
        visible: !root._round
        anchors.fill: parent
        antialiasing: true
        ShapePath {
            fillColor: root.track
            strokeColor: "transparent"
            startX: 0
            startY: 0
            PathLine { x: root.width; y: 0 }
            PathLine { x: root.width; y: root.height }
            PathLine { x: 0; y: root.height }
            PathLine { x: 0; y: 0 }
        }
    }

    Shape {
        width: root.bladeWidth
        height: root.height
        visible: width > 0 && !root._round
        antialiasing: true
        ShapePath {
            fillColor: root.fill
            strokeColor: "transparent"
            startX: 0
            startY: 0
            PathLine { x: Math.max(0, root.bladeWidth - root.height); y: 0 }
            PathLine { x: root.bladeWidth; y: Math.min(root.height, root.bladeWidth) }
            PathLine { x: root.bladeWidth; y: root.height }
            PathLine { x: 0; y: root.height }
            PathLine { x: 0; y: 0 }
        }
    }
}
