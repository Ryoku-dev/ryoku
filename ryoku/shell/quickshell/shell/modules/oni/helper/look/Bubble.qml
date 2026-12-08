pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic

// Every floating helper plane: the design's own lift (shadow layers), then the
// plane with its edge. Content goes in `content`; nothing here is a colour value.
// Inside an Unfold the moving face is drawn there, and the bubble lends only
// its content (bare).
Item {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property real cutSize: Look.cutBubble
    property color fill: Look.bubble
    property color stroke: Look.bubbleStroke
    property bool lifted: true
    property bool bare: false
    default property alias content: body.data
    readonly property real radius: Look.corner(root.cutSize * root.s, root.width, root.height)

    Repeater {
        model: root.lifted && !root.bare ? Look.shadows : []
        delegate: RectangularShadow {
            required property var modelData
            anchors.fill: parent
            offset.y: modelData.y * root.s
            blur: modelData.blur * root.s
            spread: modelData.spread * root.s
            radius: Look.lithic ? root.cutSize * root.s * 0.6 : root.radius
            color: Qt.rgba(Lithic.scrim.r, Lithic.scrim.g, Lithic.scrim.b, modelData.a)
        }
    }
    Shape {
        visible: !root.bare
        anchors.fill: parent
        cutSize: root.cutSize
        fill: root.fill
        strokeColor: root.stroke
        strokeWidth: Look.bubbleStrokeWidth
    }
    Item { id: body; anchors.fill: parent }
}
