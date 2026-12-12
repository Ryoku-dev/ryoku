import QtQuick
import QtQuick.Controls
import shell.services

Button {
    id: root
    property bool selected: false
    implicitHeight: 36
    implicitWidth: Math.max(36, contentItem.implicitWidth + 24)
    opacity: enabled ? 1 : 0.42
    scale: down ? 0.94 : 1
    Behavior on scale {
        NumberAnimation {
            duration: Preferences.ms(110)
        }
    }
    contentItem: LabelText {
        text: root.text
        horizontalAlignment: Text.AlignHCenter
        color: root.selected ? Theme.onPrimary : Theme.onSurface
    }
    background: Rectangle {
        radius: Theme.cornerRadius(Preferences.get("curve"), width, height)
        color: root.selected ? Theme.primary : Qt.alpha(Theme.onSurface, root.hovered ? 0.17 : 0.07)
        border.width: root.visualFocus ? 2 : 0
        border.color: Theme.primary
        Behavior on color {
            ColorAnimation {
                duration: Preferences.ms(150)
            }
        }
    }
}
