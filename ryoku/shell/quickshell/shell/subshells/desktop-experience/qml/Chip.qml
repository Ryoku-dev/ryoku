import QtQuick
import QtQuick.Controls
import shell.services

Button {
    id: root
    property bool selected: false
    property Item glassSample: null
    implicitHeight: 36
    implicitWidth: Math.max(36, contentItem.implicitWidth + 24)
    padding: 8
    leftPadding: Math.min(12,width*.14)
    rightPadding: leftPadding
    topPadding: Math.min(6,height*.12)
    bottomPadding: topPadding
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
        font.pixelSize:Math.max(11,Math.min(Preferences.get("type"),root.height*.48))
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
        radius: Math.min(Preferences.get("curve"),width/2,height/2)

    }
}
