import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

Slab {
    id: root
    property string title: ""
    property string glyph: "link_off"
    property string status: ""
    property string body: ""
    property string actionText: ""
    fill: Tone.card

    Column {
        width: parent.width
        spacing: LithicTokens.space.s3
        Row {
            spacing: LithicTokens.space.s2
            Glyph { name: root.glyph; ink: Lithic.fg2 }
            Label { text: root.title; typeRole: "title" }
        }
        Claim { text: root.status; tone: "idle" }
        Label {
            width: parent.width
            text: root.body
            typeRole: "detail"
            inkRole: "fg2"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
        Plaque {
            visible: root.actionText !== ""
            text: root.actionText
            kind: "quiet"
            small: true
            enabled: false
        }
    }
}
