import QtQuick

// a cut outline lit in the accent around the pointer: brightest under it and gone at `reach`.
// CutRect and Pane draw one with `lit`; it asks for a frame only when the pointer moves
Item {
    id: root

    property vector4d cuts: Qt.vector4d(0, 0, 0, 0)
    property real reach: Lithic.style.size.edgeLight
    // the last place stays while the light goes out
    property point _at
    property real _on: pointer.hovered ? 1 : 0
    ChiselNumberBehavior on _on { duration: Lithic.style.motion.hoverIn }

    HoverHandler {
        id: pointer
        margin: root.reach
        onPointChanged: if (hovered) root._at = point.position
    }

    CutPlane {
        anchors.fill: parent
        visible: root._on > 0
        cuts: root.cuts
        line: LithicTokens.size.edgeLightLine
        ink: Lithic.alpha(Lithic.sel, 0.85)
        light: Qt.vector4d(root._at.x, root._at.y, Math.max(1, root.reach * root._on), 0)
    }
}
