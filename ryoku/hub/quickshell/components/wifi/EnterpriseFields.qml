import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// The fields an enterprise (802.1X) network asks for besides its password: the
// username, and under Advanced the EAP method, phase 2, CA certificate and
// server domain. The draft lives on `page` (the Wi-Fi page) so the join reads it
// from one place.
Column {
    id: ent

    required property var page
    required property string ssid
    signal accepted()

    function focusIdentity() {
        identity.forceActiveFocus();
    }

    spacing: LithicTokens.space.s3

    TextField {
        id: identity
        width: parent.width
        label: I18n.tr("Username for %1").arg(ent.ssid)
        enabled: !ent.page.connecting
        text: ent.page.entIdentity
        onTextEdited: ent.page.entIdentity = identity.text
        onAccepted: ent.accepted()
    }

    Disclosure {
        width: parent.width
        text: I18n.tr("Advanced")

        Column {
            width: parent ? parent.width : 0
            spacing: LithicTokens.space.s3

            Item {
                width: parent.width
                height: Math.max(methodLabel.implicitHeight, methodSeg.implicitHeight)
                Label {
                    id: methodLabel
                    anchors.left: parent.left
                    anchors.right: methodSeg.left
                    anchors.rightMargin: LithicTokens.space.s4
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Sign-in method. Most campus networks and eduroam use PEAP.")
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Segmented {
                    id: methodSeg
                    readonly property var values: ["peap", "ttls"]
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    model: ["PEAP", "TTLS"]
                    accessibleName: I18n.tr("Sign-in method for %1").arg(ent.ssid)
                    onActivated: index => ent.page.entMethod = methodSeg.values[index]
                    Binding {
                        target: methodSeg
                        property: "currentIndex"
                        value: Math.max(0, methodSeg.values.indexOf(ent.page.entMethod))
                    }
                }
            }

            Item {
                width: parent.width
                height: Math.max(phaseLabel.implicitHeight, phaseSeg.implicitHeight)
                Label {
                    id: phaseLabel
                    anchors.left: parent.left
                    anchors.right: phaseSeg.left
                    anchors.rightMargin: LithicTokens.space.s4
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("Inner sign-in (phase 2).")
                    typeRole: "detail"
                    inkRole: "fg2"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }
                Segmented {
                    id: phaseSeg
                    readonly property var values: ["mschapv2", "pap", "gtc"]
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    model: ["MSCHAPv2", "PAP", "GTC"]
                    accessibleName: I18n.tr("Inner sign-in for %1").arg(ent.ssid)
                    onActivated: index => ent.page.entPhase2 = phaseSeg.values[index]
                    Binding {
                        target: phaseSeg
                        property: "currentIndex"
                        value: Math.max(0, phaseSeg.values.indexOf(ent.page.entPhase2))
                    }
                }
            }

            TextField {
                id: caCert
                width: parent.width
                label: I18n.tr("CA certificate file (optional)")
                helpText: I18n.tr("A full path, such as /etc/ssl/certs/university.pem. Without one the network's server is not checked.")
                mono: true
                text: ent.page.entCaCert
                onTextEdited: ent.page.entCaCert = caCert.text
            }

            TextField {
                id: domain
                width: parent.width
                label: I18n.tr("Server domain (optional)")
                mono: true
                text: ent.page.entDomain
                onTextEdited: ent.page.entDomain = domain.text
            }
        }
    }
}
