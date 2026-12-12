import QtQuick
import QtQuick.Controls
import shell.services

Button {
    id: root
    property bool selected: false
    property Item glassSample: null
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
        color: "#f5f5f7"
    }
    background: GlassPanel {
        sample: root.glassSample
        tint: root.selected ? .16 : root.hovered ? .26 : .12
        Rectangle {
            anchors.fill: parent
            radius: parent.radius
            color: root.selected ? "#45ffffff" : root.hovered ? "#15ffffff" : "transparent"
            border.width: root.visualFocus ? 2 : 0
            border.color: "#a0ffffff"
        }
        radius: Theme.cornerRadius(Preferences.get("curve"), width, height)

    }
}
