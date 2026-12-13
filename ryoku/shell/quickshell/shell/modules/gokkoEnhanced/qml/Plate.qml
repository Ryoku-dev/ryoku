import QtQuick
import shell.services

Rectangle {
    property real cut: Preferences.get("curve")
    property bool sheen: true
    radius: Math.min(cut, width / 2, height / 2)
    color: Qt.rgba(0.055, 0.055, 0.085, Preferences.get("opacity") / 100)
    border.width: Preferences.get("border")
    border.color: "#35ffffff"
    Rectangle {
        anchors.fill: parent
        visible: parent.sheen
        anchors.topMargin: 1
        radius: parent.radius
        gradient: Gradient {
            GradientStop {
                position: 0
                color: "#20ffffff"
            }
            GradientStop {
                position: 0.55
                color: "transparent"
            }
        }
    }
}
