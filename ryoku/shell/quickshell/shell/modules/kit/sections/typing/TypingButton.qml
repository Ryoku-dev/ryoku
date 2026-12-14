pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import "../../../ask/look"
FocusScope {
    id: root
    required property real s
    property string text: ""
    property bool chosen: false
    signal clicked()
    implicitWidth: label.implicitWidth + 22 * s
    implicitHeight: 28 * s
    activeFocusOnTab: true
    Shape { anchors.fill: parent; s: root.s; part: root.chosen ? "chipOn" : "chip"; cut: Look.lithic ? Look.cutToken * root.s : partCut(part, "") * root.s; fill: root.chosen ? Lithic.paint("chipOn") : Lithic.stateFill(Lithic.paint("chip"), Lithic.fg, hover.hovered || root.activeFocus, false); strokeColor: root.activeFocus ? Lithic.fg : Look.lithic ? Look.cardStroke : root.chosen ? "transparent" : Lithic.paint("chipStroke"); strokeWidth: 1; Behavior on fill { ColorAnimation { duration: Look.dur(Look.stateMs) } } }
    Text { id: label; anchors.centerIn: parent; text: root.text; color: root.chosen ? Lithic.paint("chipOnInk") : Lithic.fg; font.family: Look.sans; font.pixelSize: 12 * root.s }
    HoverHandler { id: hover; cursorShape: Qt.PointingHandCursor }
    TapHandler { onTapped: root.clicked() }
    Keys.onReturnPressed: root.clicked()
    Keys.onSpacePressed: root.clicked()
}
