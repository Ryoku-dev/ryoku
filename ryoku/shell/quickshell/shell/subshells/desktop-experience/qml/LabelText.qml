import QtQuick
import shell.services

Text {
    color: Theme.onSurface
    font.family: Theme.fontPrimary
    font.pixelSize: Preferences.get("type")
    elide: Text.ElideRight
    textFormat: Text.PlainText
    verticalAlignment: Text.AlignVCenter
}
