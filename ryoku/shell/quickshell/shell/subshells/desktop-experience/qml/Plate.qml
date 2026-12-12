import QtQuick
import shell.services

Rectangle {
    property real cut: Preferences.get("curve")
    radius: Theme.cornerRadius(cut, width, height)
    color: Qt.alpha(Theme.surfaceContainer, Preferences.get("opacity") / 100)
    border.width: Preferences.get("border")
    border.color: Qt.alpha(Theme.onSurface, 0.16)
    Rectangle {
        anchors.fill: parent
        anchors.topMargin: 1
        radius: parent.radius
        gradient: Gradient {
            GradientStop {
                position: 0
                color: Qt.alpha(Theme.onSurface, 0.065)
            }
            GradientStop {
                position: 0.55
                color: "transparent"
            }
        }
    }
}
