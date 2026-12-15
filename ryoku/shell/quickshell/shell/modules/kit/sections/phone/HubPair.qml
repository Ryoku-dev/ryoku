pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

GridLayout {
    id: root

    required property var panel
    readonly property var store: panel.store
    readonly property real s: panel.s
    readonly property bool showing: !!store.invite
    readonly property var tailscale: store.networks.find(n => n.kind === "tailscale")
    readonly property var local: store.networks.filter(n => n.kind !== "tailscale")
    readonly property bool usingTailnet: store.network?.kind === "tailscale"
    columns: width >= 650 * s ? 2 : 1
    columnSpacing: 54 * s
    rowSpacing: 24 * s

    function networkName(n) {
        return n.kind === "tailscale" ? "Tailscale" : n.kind === "emulator" ? I18n.tr("Android emulator") : I18n.tr("Local network");
    }

    Column {
        id: instructions
        Layout.fillWidth: true
        Layout.alignment: Qt.AlignVCenter
        spacing: LithicTokens.space.s5 * root.s
        Reveal { id: rise; item: instructions }
        onVisibleChanged: if (visible) rise.play()

        RowLayout {
            width: parent.width
            spacing: LithicTokens.space.s2 * root.s
            RyokuMark {
                Layout.preferredHeight: 20 * root.s
                Layout.preferredWidth: 24 * root.s
                ink: Lithic.fg
                accent: Lithic.sel
            }
            Label { Layout.fillWidth: true; typeRole: "group"; stamp: true; text: "Ryoku Hub" }
            HubAndroidButton {
                compact: parent.width < 330 * root.s
                enabled: !root.store.busy
                onClicked: root.panel.act("install")
            }
        }
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3 * root.s
            Label {
                width: parent.width
                typeRole: "sentence"
                wrapMode: Text.Wrap
                text: root.showing ? I18n.tr("Scan with Ryoku Hub") : I18n.tr("Connect your phone")
            }
            Label {
                width: parent.width
                ink: Lithic.fg2
                wrapMode: Text.Wrap
                text: root.showing ? I18n.tr("Only pair your own phone. PC control and Ryoni approvals start on. Change them under Access.")
                    : !root.store.running ? I18n.tr("Start local sharing to pair with this desktop. Your phone can send files, share text and control playback.")
                    : !root.store.network ? I18n.tr("Join a local network or turn on Tailscale to get a pairing code.")
                    : root.store.network.kind === "tailscale" ? I18n.tr("Connect your phone to the same tailnet, then open Ryoku Hub.")
                    : I18n.tr("Join the same network on your phone, then open Ryoku Hub.")
            }
        }
        Segmented {
            id: route
            visible: !!root.tailscale && !!root.local.length && !root.showing
            width: parent.width
            enabled: !root.store.busy
            accessibleName: I18n.tr("Pairing network")
            model: [I18n.tr("Local network"), "Tailscale"]
            Binding on currentIndex { value: root.usingTailnet ? 1 : 0 }
            onActivated: index => root.store.host = (index ? root.tailscale : root.local[0]).host
        }
        Picker {
            id: address
            visible: root.local.length > 1 && !root.usingTailnet && !root.showing
            width: parent.width
            enabled: !root.store.busy
            Accessible.name: I18n.tr("Pairing network")
            options: root.local.map(n => root.networkName(n) + " · " + n.host)
            currentIndex: root.local.indexOf(root.store.network)
            onActivated: index => root.store.host = root.local[index].host
        }
        Label {
            width: parent.width
            visible: !!root.store.network && !address.visible
            typeRole: "label"
            text: root.store.network ? (route.visible ? "" : root.networkName(root.store.network) + " · ") + root.store.network.host : ""
        }
        Disclosure {
            visible: !root.showing
            width: parent.width
            text: I18n.tr("How to connect with Tailscale")
            Label {
                width: parent.width
                typeRole: "detail"
                wrapMode: Text.Wrap
                text: I18n.tr("Install Tailscale on both devices and sign in to the same tailnet. Turn it on, choose Tailscale here and scan a new code with Ryoku Hub.")
            }
        }
        Flow {
            width: parent.width
            spacing: LithicTokens.space.s2 * root.s
            Plaque {
                visible: !root.showing
                enabled: !root.store.busy && (!root.store.running || !!root.store.network)
                busy: root.store.busy
                text: root.store.running ? I18n.tr("Show QR code") : I18n.tr("Start sharing")
                glyph: "qr_code_2"
                onClicked: root.panel.activate()
            }
            Plaque {
                visible: root.showing || !!root.store.device
                kind: "line"
                text: I18n.tr("Cancel")
                onClicked: root.panel.act("cancel")
            }
            Plaque {
                visible: !root.showing && !root.store.device
                kind: "quiet"
                glyph: "cast"
                text: I18n.tr("Mirror screen")
                onClicked: root.panel.act("mirror")
            }
            Plaque {
                kind: "quiet"
                text: I18n.tr("Phone settings")
                onClicked: root.panel.settings()
            }
        }
    }

    Item {
        Layout.alignment: Qt.AlignCenter
        Layout.preferredWidth: Math.min(root.width * (root.columns === 1 ? 1 : 0.44), 350 * root.s)
        Layout.preferredHeight: width

        Image {
            id: qr
            width: Math.min(parent.width, Math.floor(276 * root.s))
            height: width
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.top: parent.top
            source: root.showing ? "data:image/png;base64," + root.store.invite.png : ""
            cache: false
            smooth: false
            visible: root.showing
            Accessible.name: I18n.tr("Ryoku Hub pairing code")
            Reveal { id: arrive; item: qr }
            onStatusChanged: if (status === Image.Ready) arrive.play()
        }
        Column {
            visible: root.showing
            width: qr.width
            anchors.top: qr.bottom
            anchors.topMargin: 16 * root.s
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: LithicTokens.space.s2 * root.s

            Blade {
                width: parent.width
                fraction: root.store.remaining / 120
                fill: Lithic.sel
                ChiselNumberBehavior on fraction {}
            }
            Label {
                width: parent.width
                horizontalAlignment: Text.AlignHCenter
                typeRole: "detail"
                numeric: true
                text: I18n.tr("Expires in %1").arg(Math.floor(root.store.remaining / 60) + ":" + ("0" + root.store.remaining % 60).slice(-2))
            }
        }
        Item {
            id: art
            visible: !root.showing
            anchors.centerIn: parent
            width: parent.width
            height: width * 0.8
            Reveal { id: devices; item: art; order: 1 }
            onVisibleChanged: if (visible) devices.play()
            CutRect {
                width: art.width * 0.92
                height: art.height * 0.74
                part: "pane"
                strokeColor: Lithic.fg3
                strokeWidth: 2 * root.s
                fill: Lithic.slab
                RyokuMark {
                    anchors.centerIn: parent
                    width: parent.width * 0.32
                    height: width
                    ink: Lithic.fg
                    accent: Lithic.sel
                }
            }
            CutRect {
                x: art.width * 0.34
                y: art.height * 0.74
                width: art.width * 0.24
                height: art.height * 0.1
                fill: Lithic.fg3
                part: "row"
            }
            CutRect {
                x: art.width * 0.23
                y: art.height * 0.83
                width: art.width * 0.46
                height: 4 * root.s
                fill: Lithic.fg3
                part: "progress"
            }
            CutRect {
                anchors.right: parent.right
                anchors.bottom: parent.bottom
                width: art.width * 0.26
                height: art.height * 0.64
                fill: Lithic.mix(Lithic.stone2, Lithic.sel, 0.18)
                strokeWidth: 2 * root.s
                strokeColor: Lithic.sel
                part: "card"
                Glyph { anchors.centerIn: parent; name: "qr_code_scanner"; size: 38; ink: Lithic.fg }
                CutRect {
                    anchors.horizontalCenter: parent.horizontalCenter
                    y: parent.height * 0.9
                    width: parent.width * 0.4
                    height: 3 * root.s
                    fill: Lithic.fg
                    part: "progress"
                }
            }
        }
    }
}
