import QtQuick
import QtQuick.Controls
import shell.services

TextField {
    id: root
    property Item glassSample: null
    implicitHeight: 40
    leftPadding: 16
    rightPadding: 16
    color: "#f5f5f7"
    placeholderTextColor: "#a8a8b4"
    selectionColor: Theme.primary
    selectedTextColor: Theme.onPrimary
    font.family: "Inter"
    font.pixelSize: Preferences.get("type")
    background: GlassPanel {
        sample: root.glassSample
        radius: height / 2
        tint: root.activeFocus ? .27 : .18
    }
}
