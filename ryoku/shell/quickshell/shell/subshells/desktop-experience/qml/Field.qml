import QtQuick
import QtQuick.Controls
import shell.services

TextField {
    implicitHeight: 40
    leftPadding: 16
    rightPadding: 16
    color: Theme.onSurface
    placeholderTextColor: Theme.onSurfaceVariant
    selectionColor: Theme.primary
    selectedTextColor: Theme.onPrimary
    font.family: Theme.fontPrimary
    font.pixelSize: Preferences.get("type")
    background: Plate {
        border.color: parent.activeFocus ? Theme.primary : Theme.frameBorder
    }
}
