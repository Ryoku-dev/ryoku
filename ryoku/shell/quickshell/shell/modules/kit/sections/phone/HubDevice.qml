pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root

    required property var panel
    readonly property var store: panel.store
    readonly property var device: store.device
    readonly property real s: panel.s
    readonly property string hint: settings.hovered ? settings.accessibleName : android.hovered ? android.accessibleName : ""
    readonly property bool compact: width < 710 * s
    spacing: LithicTokens.space.s4 * s
    Reveal { id: enter; item: root }
    onVisibleChanged: if (visible) enter.play()

    RowLayout {
        width: parent.width
        spacing: LithicTokens.space.s4 * root.s

        CutRect {
            Layout.preferredWidth: 46 * root.s
            Layout.preferredHeight: 78 * root.s
            part: "pane"
            strokeColor: root.device?.active ? Lithic.sel : Lithic.vein
            strokeWidth: 2 * root.s
            fill: Lithic.mix(Lithic.stone2, Lithic.sel, root.device?.active ? 0.12 : 0)
            ChiselColorBehavior on fill {}
            RyokuMark {
                anchors.centerIn: parent
                width: 27 * root.s
                height: width
                ink: Lithic.fg
                accent: Lithic.sel
            }
            CutRect {
                anchors.horizontalCenter: parent.horizontalCenter
                anchors.bottom: parent.bottom
                anchors.bottomMargin: LithicTokens.space.s2 * root.s
                width: parent.width * 0.34
                height: 2 * root.s
                part: "progress"
                fill: Lithic.fg2
            }
        }

        Column {
            Layout.fillWidth: true
            spacing: LithicTokens.space.s1 * root.s
            Label {
                width: parent.width
                typeRole: "sentence"
                maximumLineCount: 2
                wrapMode: Text.Wrap
                text: root.device?.name || ""
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s3 * root.s
                Row {
                    spacing: LithicTokens.space.s1 * root.s
                    Glyph {
                        anchors.verticalCenter: parent.verticalCenter
                        size: 17
                        name: root.device?.active ? "link" : "link_off"
                        ink: root.device?.active ? Lithic.jade : Lithic.fg2
                    }
                    Label {
                        typeRole: "label"
                        ink: root.device?.active ? Lithic.jade : Lithic.fg2
                        text: root.device?.active ? I18n.tr("Connected") : root.store.running ? I18n.tr("Paired · Offline") : I18n.tr("Sharing is off")
                    }
                }
                Row {
                    visible: root.store.charge >= 0
                    spacing: LithicTokens.space.s2 * root.s
                    Blade {
                        anchors.verticalCenter: parent.verticalCenter
                        width: 68 * root.s
                        fraction: Math.max(0, root.store.charge / 100)
                        fill: root.store.charge < 15 ? Lithic.amber : Lithic.jade
                        ChiselNumberBehavior on fraction {}
                    }
                    Label {
                        typeRole: "label"
                        numeric: true
                        text: root.store.charge + "%" + (root.device?.charging ? " · " + I18n.tr("Charging") : "")
                    }
                }
            }
        }
        HubAndroidButton {
            id: android
            compact: root.compact
            enabled: !root.store.busy
            onClicked: root.panel.act("install")
        }
        Plaque {
            visible: !root.compact
            glyph: "qr_code_2"
            kind: "line"
            text: I18n.tr("Pair phone")
            enabled: !root.store.busy
            onClicked: root.panel.act("add")
        }
        IconPlaque {
            visible: root.compact
            glyph: "qr_code_2"
            kind: "line"
            accessibleName: I18n.tr("Pair phone")
            enabled: !root.store.busy
            onClicked: root.panel.act("add")
        }
        IconPlaque {
            id: settings
            kind: "quiet"
            glyph: "settings"
            accessibleName: I18n.tr("Phone settings")
            onClicked: root.panel.settings()
        }
    }

    Picker {
        width: parent.width
        visible: root.store.devices.length > 1
        options: root.store.devices.map(d => d.name + " · " + d.id.slice(-6))
        currentIndex: root.store.devices.indexOf(root.device)
        enabled: !root.store.busy
        Accessible.name: I18n.tr("Paired phone")
        onActivated: index => root.store.selected = root.store.devices[index].id
    }
    GridLayout {
        width: parent.width
        columns: root.compact ? 2 : 4
        columnSpacing: LithicTokens.space.s2 * root.s
        rowSpacing: columnSpacing
        uniformCellWidths: true
        Plaque {
            Layout.fillWidth: true
            text: root.store.running ? I18n.tr("Send file") : I18n.tr("Start sharing")
            glyph: root.store.running ? "upload_file" : "power_settings_new"
            enabled: !root.store.busy && (root.panel.canSend || !root.store.running)
            busy: root.store.job === "send" || root.store.job === "service"
            onClicked: root.panel.act(root.store.running ? "send" : "start")
        }
        Plaque {
            Layout.fillWidth: true
            kind: "tonal"
            glyph: "photo_camera"
            text: I18n.tr("Take photo")
            enabled: !root.store.busy && root.panel.canSend
            busy: root.store.job === "capture"
            onClicked: root.panel.act("photo")
        }
        Plaque {
            Layout.fillWidth: true
            kind: "tonal"
            glyph: "music_note"
            text: I18n.tr("Send song")
            enabled: !root.store.busy && root.panel.canSend && root.store.state.controls === true
            busy: root.store.job === "tune"
            onClicked: root.panel.act("tune")
        }
        Plaque {
            Layout.fillWidth: true
            kind: "tonal"
            readonly property var session: root.store.state.screenSession
            readonly property bool live: session?.phoneId === root.device?.id &&
                (session?.phase === "casting" || session?.phase === "streaming")
            glyph: live ? "stop_screen_share" : "cast"
            text: live ? I18n.tr("Stop sharing") : I18n.tr("Mirror screen")
            enabled: !root.store.busy
            onClicked: {
                if (live) root.store.command(["screen", "stop", session.phoneId]);
                else root.panel.act("mirror");
            }
        }
    }
}
