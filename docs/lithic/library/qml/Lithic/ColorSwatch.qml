import QtQuick

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property color color: "transparent"
    property real cut: face.partCut("swatch", "")

    implicitWidth: root._s.size.swatch
    implicitHeight: implicitWidth

    CutRect {
        anchors.fill: parent
        fill: Lithic.field
        part: "swatch"
        cut: root.cut
    }

    CutClip {
        anchors.fill: parent
        visible: root._s.look.swatch === "hatch"
        cut: root.cut

        Hatch {
            width: root.width
            height: root.height
        }
    }

    CutRect {
        id: face
        anchors.fill: parent
        part: "swatch"
        fill: root.color
        strokeColor: Lithic.edge
        strokeWidth: root._s.size.hairline
        cut: root.cut
    }
}
