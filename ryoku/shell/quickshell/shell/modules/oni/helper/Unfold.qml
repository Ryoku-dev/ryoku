pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Lithic
import "look"

// The anchored unfold: one silhouette from the opener's exact bounds to the
// surface's, its edges bowing in flight and settling into the design's corner
// at both ends (Lithic's morph, docs/lithic/motion.md). The surface's content
// sits at its final place, clipped to the moving face, at full contrast; it
// draws its face through this, so it lends only its content (Bubble.bare).
// Folding back runs the same timeline in reverse. Lives in the host's
// coordinates; at rest it draws a still face and asks for no frames.
Item {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property rect from
    property rect to
    property real fromCut: Look.cutPill
    property real toCut: Look.cutBubble
    property real m: 1                       // eased progress: 0 on the opener, 1 as the surface
    property color fromFill: Look.bubble
    default property alias content: holder.data
    readonly property bool rounded: !Look.lithic
    readonly property bool moving: root.m < 1
    readonly property var face: Spatial.morph(
        { left: root.from.x, top: root.from.y, right: root.from.x + root.from.width, bottom: root.from.y + root.from.height, cut: root.fromCut * root.s },
        { left: root.to.x, top: root.to.y, right: root.to.x + root.to.width, bottom: root.to.y + root.to.height, cut: root.toCut * root.s },
        Math.max(0, root.m), Look.bow * root.s)
    readonly property var box: ({ left: root.face.left, top: root.face.top, right: root.face.right, bottom: root.face.bottom })
    readonly property rect bounds: Qt.rect(root.box.left, root.box.top, root.box.right - root.box.left, root.box.bottom - root.box.top)
    readonly property real corner: root.rounded ? Lithic.cornerRadius(root.face.cut, root.box.right - root.box.left, root.box.bottom - root.box.top, Look.design) : root.face.cut
    readonly property var inner: Spatial.inset(root.box, root.corner, 1, root.rounded)
    // reveal stages for content that asks for them (headline .53, body .63, actions .74)
    function shown(start) { return Spatial.revealed(root.m, start) }

    Repeater {
        model: Look.shadows
        delegate: RectangularShadow {
            required property var modelData
            x: root.box.left
            y: root.box.top
            width: root.box.right - root.box.left
            height: root.box.bottom - root.box.top
            offset.y: modelData.y * root.s * Math.max(0, root.m)
            blur: modelData.blur * root.s
            spread: modelData.spread * root.s
            radius: root.rounded ? root.corner : root.corner * 0.6
            color: Qt.rgba(Lithic.scrim.r, Lithic.scrim.g, Lithic.scrim.b, modelData.a * Math.min(1, Math.max(0, root.m) * 1.5))
        }
    }
    SpatialShape {
        anchors.fill: parent
        fill: Lithic.mix(root.fromFill, Look.bubble, Math.min(1, Math.max(0, root.m)))
        strokeColor: Qt.colorEqual(Look.bubbleStroke, "transparent") ? "transparent" : Lithic.alpha(Look.bubbleStroke, Math.max(0.35, Math.min(1, root.m)))
        path: Spatial.outline(root.box, root.corner, root.face.bow, root.face.soften, root.rounded)
        innerPath: Look.bubbleStrokeWidth > 0 ? Spatial.outline(root.inner.box, root.inner.cuts, root.face.bow, root.face.soften, root.rounded) : ""
    }
    Item {
        x: root.box.left
        y: root.box.top
        width: root.box.right - root.box.left
        height: root.box.bottom - root.box.top
        clip: root.moving
        // Shape items ignore a scissor clip: render the face's content through a layer while it moves
        layer.enabled: root.moving
        Item {
            id: holder
            x: root.to.x - root.box.left
            y: root.to.y - root.box.top
            width: root.to.width
            height: root.to.height
        }
    }
}
