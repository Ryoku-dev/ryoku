pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import "look"

// A menu unfolding from its trigger's edge: the connecting edge stays still,
// the free edge swells away on open (bend +1) and curls back on close (bend
// −1). `edge` names the free edge: bottom (a menu below its trigger), top
// (above it), right or left (a list beside its row). At rest it is the plane
// and asks for no frames.
Item {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property real r: 1                      // reveal 0..1
    property real bend: 1
    property string edge: "bottom"
    property real cut: Look.cutBubble
    default property alias content: holder.data
    readonly property bool vertical: root.edge === "bottom" || root.edge === "top"
    readonly property real crest: LithicTokens.size.dropdownCrest * root.s
    readonly property real length: root.vertical ? root.height : root.width
    readonly property real span: root.vertical ? root.width : root.height
    readonly property real shownLength: Spatial.dropdownShown(root.length, root.r, root.bend, root.crest)
    // the face is narrower than the menu until it lands (spatial.dropdown's side inset)
    readonly property real side: 0.19 * root.span * (1 - root.r) * (1 - root.r)
    readonly property bool moving: root.r < 1
    readonly property real corner: Look.lithic ? root.cut * root.s : Look.corner(root.cut * root.s, root.width, root.height)
    // the shown face in local coordinates
    readonly property rect faceRect: {
        const n = Math.max(1, Math.min(root.shownLength, root.length * Math.max(root.r, 0.001)));
        if (root.edge === "bottom") return Qt.rect(root.side, 0, root.width - 2 * root.side, n);
        if (root.edge === "top") return Qt.rect(root.side, root.height - n, root.width - 2 * root.side, n);
        if (root.edge === "right") return Qt.rect(0, root.side, n, root.height - 2 * root.side);
        return Qt.rect(root.width - n, root.side, n, root.height - 2 * root.side);
    }
    Repeater {
        model: Look.shadows
        delegate: RectangularShadow {
            required property var modelData
            x: root.faceRect.x
            y: root.faceRect.y
            width: root.faceRect.width
            height: root.faceRect.height
            offset.y: modelData.y * root.s * root.r
            blur: modelData.blur * root.s
            spread: modelData.spread * root.s
            radius: Look.lithic ? root.corner * 0.6 : Look.corner(root.cut * root.s, root.faceRect.width, Math.max(1, root.faceRect.height))
            color: Qt.rgba(Lithic.scrim.r, Lithic.scrim.g, Lithic.scrim.b, modelData.a * root.r * root.r)
        }
    }
    // the edge: the face drawn in the stroke's ink, the plane 1 px inside it
    SpatialShape {
        anchors.fill: parent
        visible: Look.bubbleStrokeWidth > 0
        fill: Look.bubbleStroke
        path: Spatial.dropdown(root.width, root.height, root.r, root.bend, root.corner, root.crest, root.edge)
    }
    SpatialShape {
        readonly property real w: Look.bubbleStrokeWidth
        x: w
        y: w
        width: root.width - 2 * w
        height: root.height - 2 * w
        fill: Look.bubble
        path: Spatial.dropdown(width, height, root.r, root.bend, Math.max(0, root.corner - w), root.crest, root.edge)
    }
    Item {
        x: root.faceRect.x
        y: root.faceRect.y
        width: root.faceRect.width
        height: root.faceRect.height
        clip: root.moving
        // Shape items ignore a scissor clip: a layer crops them too, while it moves
        layer.enabled: root.moving
        Item {
            id: holder
            x: -root.faceRect.x
            y: -root.faceRect.y
            width: root.width
            height: root.height
        }
    }
}
