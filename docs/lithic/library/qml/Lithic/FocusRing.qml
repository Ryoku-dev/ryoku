import QtQuick
import QtQuick.Shapes

Item {
    id: root

    property bool keyboardFocusVisible: false
    property real cut: 0
    // the part it rings; its corner then follows the part's, one step out
    property string part: ""
    readonly property real _scale: Lithic.scaleOf(root)
    readonly property var _style: Lithic.styleOf(root)
    property real gap: root._style.size.focusRingGap * root._scale
    property real ringWidth: root._style.size.focusRingWidth * root._scale
    property color color: Lithic.paint("focus", root._style)
    readonly property real outset: gap + ringWidth
    readonly property real _partCut: root.part !== ""
        ? Lithic.partCorner(root.part, (root.width - outset * 2) / _scale, (root.height - outset * 2) / _scale, root._style) : root.cut
    readonly property real _grownCut: (root._partCut + LithicTokens.size.focusCutGrow) * root._scale
    visible: keyboardFocusVisible
    readonly property bool _round: root._style.shape === "round"

    // the ring is drawn only while it shows, so an idle control carries no shape for it; a
    // design that rounds its corners rounds the ring with them
    Rectangle {
        id: outer
        visible: root.visible && root._round
        anchors.fill: parent
        color: "transparent"
        border.width: root.ringWidth
        border.color: root.color
        radius: root.part !== ""
            ? (root._partCut > 0 ? Math.min(root._partCut * root._scale + root.outset, root.width / 2, root.height / 2) : 0)
            : Lithic.cornerRadius(root._grownCut, root.width, root.height, root._style.id)
    }
    // a second line inside the first keeps the ring seen on a fill of its own colour
    Rectangle {
        readonly property color line: Lithic.paint("focusInner", root._style)
        visible: root.visible && root._round && line.a > 0
        anchors.fill: parent
        anchors.margins: root.ringWidth
        color: "transparent"
        border.width: 1
        border.color: line
        radius: Math.max(0, outer.radius - root.ringWidth)
    }
    Loader {
        anchors.fill: parent
        active: root.visible && !root._round
        sourceComponent: Component {
            Shape {
                anchors.fill: parent
                antialiasing: true
                ShapePath {
                    fillColor: "transparent"
                    strokeColor: root.color
                    strokeWidth: root.ringWidth
                    joinStyle: ShapePath.MiterJoin
                    startX: root._grownCut
                    startY: root.ringWidth / 2
                    PathLine { x: root.width - root._grownCut; y: root.ringWidth / 2 }
                    PathLine { x: root.width - root.ringWidth / 2; y: root._grownCut }
                    PathLine { x: root.width - root.ringWidth / 2; y: root.height - root._grownCut }
                    PathLine { x: root.width - root._grownCut; y: root.height - root.ringWidth / 2 }
                    PathLine { x: root._grownCut; y: root.height - root.ringWidth / 2 }
                    PathLine { x: root.ringWidth / 2; y: root.height - root._grownCut }
                    PathLine { x: root.ringWidth / 2; y: root._grownCut }
                    PathLine { x: root._grownCut; y: root.ringWidth / 2 }
                }
            }
        }
    }
}
