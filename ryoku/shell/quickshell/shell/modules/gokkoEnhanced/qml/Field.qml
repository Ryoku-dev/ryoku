import QtQuick
import QtQuick.Controls
import shell.services

TextField {
    id: root
    implicitHeight: 40
    leftPadding: 16
    rightPadding: 16
    color: Theme.dark ? "#f5f5f7" : "#19191b"
    placeholderTextColor: Theme.dark ? "#e3ffffff" : "#b5000000"
    selectionColor: Theme.primary
    selectedTextColor: Theme.onPrimary
    font.family: "Inter"
    font.pixelSize: Preferences.get("type")
    background: GlassPanel {
        radius: height / 2
    }
}
