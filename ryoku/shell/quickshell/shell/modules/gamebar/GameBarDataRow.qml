import QtQuick
import Lithic
import "look"

Item {
    id: root

    property string label: ""
    property string value: ""
    property color valueInk: GameBarTone.ink
    property bool rule: false

    readonly property real _scale: Lithic.scaleOf(root)

    implicitHeight: Math.round(22 * root._scale)

    Rectangle {
        visible: root.rule
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.top: parent.top
        height: LithicTokens.size.hairline
        color: Lithic.alpha(GameBarTone.line, 0.65)
    }

    Label {
        anchors.left: parent.left
        anchors.verticalCenter: parent.verticalCenter
        width: Math.max(0, root.width - valueLabel.implicitWidth - 10 * root._scale)
        text: root.label
        elide: Text.ElideRight
        typeRole: GameBarTone.engraved ? "monoSm" : "detail"
        font.capitalization: GameBarTone.engraved ? Font.AllUppercase : Font.MixedCase
        font.letterSpacing: GameBarTone.engraved ? 1.0 : 0
        inkRole: "fg3"
    }

    Label {
        id: valueLabel
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: Math.min(implicitWidth, Math.max(0, root.width * 0.62))
        text: root.value
        elide: Text.ElideRight
        typeRole: "detail"
        ink: root.valueInk
        numeric: true
        horizontalAlignment: Text.AlignRight
    }
}
