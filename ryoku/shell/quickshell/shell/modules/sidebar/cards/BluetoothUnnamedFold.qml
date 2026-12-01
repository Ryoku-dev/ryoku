import QtQuick
import Ryoku.Ui.Singletons

// The one row the unnamed nearby devices fold into on the sidebar's Bluetooth
// page: how many there are, and Show or Hide. The whole row is the button.
Rectangle {
    id: fold

    required property real s
    required property int count
    required property bool open
    signal toggled()

    width: parent ? parent.width : implicitWidth
    implicitHeight: 40 * fold.s
    radius: Tokens.radius * fold.s * 1.5
    color: foldHover.hovered ? Tokens.tint10 : "transparent"
    border.width: Tokens.border
    border.color: foldHover.hovered ? Tokens.lineStrong : Tokens.lineSoft

    Text {
        anchors.left: parent.left
        anchors.right: foldAction.left
        anchors.leftMargin: Tokens.s4 * fold.s
        anchors.rightMargin: Tokens.s3 * fold.s
        anchors.verticalCenter: parent.verticalCenter
        text: fold.count === 1 ? I18n.tr("1 unnamed device") : I18n.tr("%1 unnamed devices").arg(fold.count)
        color: Tokens.inkMuted
        font.family: Tokens.ui
        font.pixelSize: Tokens.fSmall * fold.s
        elide: Text.ElideRight
    }
    Text {
        id: foldAction
        anchors.right: parent.right
        anchors.rightMargin: Tokens.s4 * fold.s
        anchors.verticalCenter: parent.verticalCenter
        text: fold.open ? I18n.tr("Hide") : I18n.tr("Show")
        color: Tokens.ink
        font.family: Tokens.ui
        font.pixelSize: Tokens.fSmall * fold.s
        font.weight: Font.Medium
    }
    HoverHandler { id: foldHover; cursorShape: Qt.PointingHandCursor }
    TapHandler { onTapped: fold.toggled() }
}
