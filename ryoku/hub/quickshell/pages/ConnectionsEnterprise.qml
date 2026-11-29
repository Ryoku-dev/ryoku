pragma ComponentBehavior: Bound
import QtQuick
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "../Singletons"

// The extra fields an enterprise (802.1X) network asks for before its
// password: the username, and under Advanced the EAP method, phase 2, CA
// certificate and server domain. The draft lives on `store` (the Wi-Fi body),
// because a rescan rebuilds the row that holds this box.
Column {
    id: ent

    required property var store
    signal accepted()

    spacing: Tokens.s2

    component BoxLabel: Text {
        width: 96
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        color: Tokens.inkDim
        font.family: Tokens.ui
        font.pixelSize: Tokens.fMicro
        font.weight: Font.Medium
        font.letterSpacing: Tokens.trackLabel
    }

    Row {
        spacing: Tokens.s3
        BoxLabel { text: I18n.tr("USERNAME") }
        Field {
            id: identityField
            width: Math.min(260, ent.width - 96 - Tokens.s3)
            placeholder: I18n.tr("name@university.edu")
            Component.onCompleted: text = ent.store.entIdentity
            onEdited: function(value) { ent.store.entIdentity = value; }
            onAccepted: ent.accepted()
        }
    }

    Item {
        width: ent.width
        height: 24
        Row {
            anchors.verticalCenter: parent.verticalCenter
            spacing: Tokens.s2
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: ">"
                rotation: ent.store.entAdvanced ? 90 : 0
                color: advHov.hovered ? Tokens.ink : Tokens.inkMuted
                font.family: Tokens.ui
                font.pixelSize: Tokens.fMicro
                Behavior on rotation { NumberAnimation { duration: Tokens.move; easing.type: Tokens.ease } }
            }
            Text {
                anchors.verticalCenter: parent.verticalCenter
                text: ent.store.entAdvanced ? I18n.tr("Hide advanced") : I18n.tr("Advanced · method, certificate")
                color: advHov.hovered ? Tokens.ink : Tokens.inkMuted
                font.family: Tokens.ui
                font.pixelSize: Tokens.fMicro
                font.weight: Font.Medium
                font.letterSpacing: Tokens.trackLabel
            }
        }
        HoverHandler { id: advHov; cursorShape: Qt.PointingHandCursor }
        TapHandler { onTapped: ent.store.entAdvanced = !ent.store.entAdvanced }
    }

    Column {
        visible: ent.store.entAdvanced
        spacing: Tokens.s2

        Row {
            spacing: Tokens.s3
            BoxLabel { text: I18n.tr("METHOD") }
            Seg {
                options: ["peap", "ttls"]
                labels: ({ "peap": "PEAP", "ttls": "TTLS" })
                current: ent.store.entMethod
                onChose: function(key) { ent.store.entMethod = key; }
            }
        }
        Row {
            spacing: Tokens.s3
            BoxLabel { text: I18n.tr("PHASE 2") }
            Seg {
                options: ["mschapv2", "pap", "gtc"]
                labels: ({ "mschapv2": "MSCHAPv2", "pap": "PAP", "gtc": "GTC" })
                current: ent.store.entPhase2
                onChose: function(key) { ent.store.entPhase2 = key; }
            }
        }
        Row {
            spacing: Tokens.s3
            BoxLabel { text: I18n.tr("CA CERTIFICATE") }
            Field {
                width: Math.min(260, ent.width - 96 - Tokens.s3)
                tabular: true
                placeholder: I18n.tr("/path/to/ca.pem (optional)")
                Component.onCompleted: text = ent.store.entCaCert
                onEdited: function(value) { ent.store.entCaCert = value; }
            }
        }
        Row {
            spacing: Tokens.s3
            BoxLabel { text: I18n.tr("DOMAIN") }
            Field {
                width: Math.min(260, ent.width - 96 - Tokens.s3)
                tabular: true
                placeholder: I18n.tr("radius.university.edu (optional)")
                Component.onCompleted: text = ent.store.entDomain
                onEdited: function(value) { ent.store.entDomain = value; }
            }
        }
    }
}
