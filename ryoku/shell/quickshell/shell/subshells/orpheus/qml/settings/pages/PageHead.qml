import QtQuick
import Lithic as L
import "../../kit" as K
import Ryoku.Ui.Singletons

Column {
    id: head

    property string title: ""
    property string description: ""

    spacing: K.Style.s1

    Row {
        visible: K.Look.lithic
        spacing: K.Style.s2

        Rectangle {
            anchors.verticalCenter: parent.verticalCenter
            width: 14
            height: K.Style.border
            color: K.Style.lineStrong
        }

        K.Label {
            text: UiPreferences.brandMark("力")
            role: "micro"
            tone: "accent"
            font.family: K.Style.jp
        }

        K.Label {
            text: I18n.tr("ORPHEUS")
            role: "micro"
            tone: "muted"
        }
    }

    L.Label {
        width: parent.width
        text: head.title
        typeRole: "sentence"
        ink: K.Style.ink
    }

    K.Label {
        width: parent.width
        text: I18n.tr(head.description)
        role: "body"
        tone: "muted"
        wrapMode: Text.WordWrap
    }
}
