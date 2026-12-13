import QtQuick
import shell.services

Text {
    color: "#f5f5f7"
    font.family: "Inter"
    font.pixelSize: Preferences.get("type")
    elide: Text.ElideRight
    textFormat: Text.PlainText
    verticalAlignment: Text.AlignVCenter
}
