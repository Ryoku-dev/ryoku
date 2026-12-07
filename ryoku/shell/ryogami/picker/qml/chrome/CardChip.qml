import QtQuick
import Ryoku.Ui.Singletons

Rectangle {
    id: chip

    property string text
    property string family: Theme.sans

    radius: Theme.radius
    color: Theme.withAlpha(Theme.background, 0.72)
    border.width: 1
    border.color: Theme.withAlpha(Theme.outline, 0.40)
    implicitWidth: label.implicitWidth + 12 * Theme.scale
    implicitHeight: label.implicitHeight + 6 * Theme.scale

    Text {
        id: label
        anchors.centerIn: parent
        text: chip.text
        font.family: chip.family
        font.weight: Font.DemiBold
        font.pixelSize: Theme.fontFine
        color: Theme.withAlpha(Theme.surfaceText, 0.92)
        renderType: Text.NativeRendering
    }
}
