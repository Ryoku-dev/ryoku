import QtQuick
import QtQuick.Controls
import shell.services

Slider {
    id: root
    implicitHeight: 24
    opacity: enabled ? 1 : 0.4
    background: Rectangle {
        x: root.leftPadding
        y: (root.height - height) / 2
        width: root.availableWidth
        height: 4
        radius: height / 2
        color: "#35ffffff"
        Rectangle {
            height: parent.height
            width: root.visualPosition * parent.width
            radius: height / 2
            color: "#c8e0e8ef"
        }
    }
    handle: GlassPanel {
        width: root.pressed ? 18 : 14
        height: width
        radius: width / 2
        x: root.leftPadding + root.visualPosition * (root.availableWidth - width)
        y: (root.height - height) / 2
        tint: .1
        Rectangle {anchors.fill:parent;radius:parent.radius;color:"#70ffffff";border.color:"#b0ffffff";border.width:root.visualFocus?2:1}
    }
}
