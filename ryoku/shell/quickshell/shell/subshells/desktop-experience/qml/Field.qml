import QtQuick
import QtQuick.Controls
import shell.services

TextField {
    implicitHeight: 40
    leftPadding: 16
    rightPadding: 16
    color: "#f5f5f7"
    placeholderTextColor: "#a8a8b4"
    selectionColor: Theme.primary
    selectedTextColor: Theme.onPrimary
    font.family: "Inter"
    font.pixelSize: Preferences.get("type")
    background: Plate {
        color: "#a0101016"
        border.color: parent.activeFocus ? "#60ffffff" : "#20ffffff"
    }
}
