import QtQuick
import Lithic
import "../../ask/look"
import ".."

Item {
    id: root

    property real s: 1
    property bool first: true
    property bool last: true
    property bool selected: false
    property bool hovered: false
    readonly property real inset: Math.round((QsLook.material ? 16 : QsLook.lithic ? 8 : 12) * root.s)
    readonly property real hairline: Math.max(1, Math.round(root.s))
    readonly property color rest: QsLook.material ? (root.selected ? Lithic.paint("rowOn") : Lithic.field)
        : QsLook.lithic ? "transparent"
        : QsLook.fluent && root.selected ? Look.plate
        : Look.card
    readonly property color plane: Qt.colorEqual(root.rest, "transparent")
        ? (root.hovered ? QsLook.hover : "transparent")
        : Lithic.mix(root.rest, QsLook.material && root.selected ? Lithic.containerInk : Lithic.fg,
            root.hovered ? (QsLook.adwaita ? 0.04 : 0.07) : 0)

    CutRect {
        id: face
        readonly property real outer: partCut("row", "") * root.s
        readonly property real inner: partCut("rowInner", "") * root.s
        anchors.fill: parent
        part: "row"
        cut: face.outer
        cutTopLeft: root.first ? face.outer : face.inner
        cutTopRight: cutTopLeft
        cutBottomLeft: root.last ? face.outer : face.inner
        cutBottomRight: cutBottomLeft
        fill: root.plane
        strokeColor: !QsLook.fluent ? "transparent" : root.selected ? Look.plateStroke : Look.cardStroke
        strokeWidth: root.hairline
        Behavior on fill {
            ColorAnimation { duration: QsLook.dur(QsLook.stateMs) }
        }
    }

    Rectangle {
        visible: QsLook.lithic
        width: parent.width
        height: root.hairline
        color: Lithic.vein
    }
    Rectangle {
        visible: QsLook.lithic && root.last
        anchors.bottom: parent.bottom
        width: parent.width
        height: root.hairline
        color: Lithic.vein
    }
    Rectangle {
        visible: QsLook.adwaita && !root.first
        x: root.inset
        width: parent.width - root.inset * 2
        height: root.hairline
        color: QsLook.divider
    }
}
