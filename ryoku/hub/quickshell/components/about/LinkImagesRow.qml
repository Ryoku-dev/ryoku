import QtQuick
import Lithic
import Ryoku.Ui.Singletons

SettingRow {
    id: root
    property bool linked: false
    onVisibleChanged: if (!visible) linked = false
    width: parent.width
    stacked: width < 400
    first: true
    title: I18n.tr("Play from a shared image")
    detail: I18n.tr("Team badge or Ember required. Copying or saving a linked image uploads the card, profile and specs for 30 days. Anyone with the image can play it.")
    Plaque {
        small: true
        kind: root.linked ? "on" : "line"
        glyph: "link"
        text: root.linked ? I18n.tr("Linked") : I18n.tr("Link images")
        onClicked: root.linked = !root.linked
    }
}
