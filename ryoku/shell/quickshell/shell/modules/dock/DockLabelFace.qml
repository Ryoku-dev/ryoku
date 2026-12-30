import QtQuick
import shell.services

// The hover name as it is drawn, in DockLabel's popup or DockLabelLayer.
Rectangle {
    id: face

    required property string name
    required property real maxWidth
    readonly property real pad: 16

    width: Math.ceil(labelText.width + face.pad)
    height: 22
    radius: 6
    color: Qt.rgba(Theme.surfaceContainerHigh.r, Theme.surfaceContainerHigh.g, Theme.surfaceContainerHigh.b, 0.96)
    border.width: 1
    border.color: Qt.rgba(Theme.onSurface.r, Theme.onSurface.g, Theme.onSurface.b, 0.12)

    Text {
        id: labelText
        anchors.centerIn: parent
        width: Math.min(implicitWidth, face.maxWidth - face.pad)
        elide: Text.ElideRight
        text: face.name
        color: Theme.onSurface
        font.family: Theme.fontPrimary
        font.pixelSize: 11
        font.weight: Font.DemiBold
    }
}
