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
    readonly property string hint: photo.hovered ? photo.accessibleName : settings.hovered ? settings.accessibleName : ""
    spacing: LithicTokens.space.s3 * s
    Reveal { id: enter; item: root }
    onVisibleChanged: if (visible) enter.play()

    RowLayout {
        width: parent.width
        spacing: LithicTokens.space.s2 * root.s
        RyokuMark {
            Layout.preferredHeight: 18 * root.s
            Layout.preferredWidth: 22 * root.s
            ink: Lithic.fg
            accent: Lithic.sel
        }
        Label { Layout.fillWidth: true; typeRole: "group"; stamp: true; text: "Ryoku Hub" }
        Plaque {
            kind: "quiet"
            small: true
            glyph: "qr_code_2"
            text: I18n.tr("Pair phone")
            enabled: !root.store.busy
            accessibleName: I18n.tr("Pair another phone")
            onClicked: root.panel.act("add")
        }
        IconPlaque {
            id: settings
            kind: "quiet"
            small: true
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

    Slab {
        width: parent.width
        inset: LithicTokens.space.s3 * root.s
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3 * root.s
            Column {
                width: parent.width
                spacing: LithicTokens.space.s2 * root.s
                Row {
                    spacing: LithicTokens.space.s2 * root.s
                    Glyph {
                        anchors.verticalCenter: parent.verticalCenter
                        size: 20
                        name: root.device?.active ? "mobile_friendly" : "smartphone"
                        ink: root.device?.active ? Lithic.jade : Lithic.fg2
                    }
                    Label {
                        typeRole: "label"
                        anchors.verticalCenter: parent.verticalCenter
                        text: root.device?.active ? I18n.tr("Connected") : root.store.running ? I18n.tr("Paired · Offline") : I18n.tr("Sharing is off")
                    }
                }
                Label {
                    width: parent.width
                    typeRole: "sentence"
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    text: root.device?.name || ""
                }
            }
            RowLayout {
                visible: root.store.charge >= 0
                width: parent.width
                spacing: LithicTokens.space.s2 * root.s
                Glyph {
                    size: 20
                    name: root.device?.charging ? "battery_charging_full" : "battery_full"
                    ink: Lithic.fg2
                }
                Label {
                    typeRole: "row"
                    numeric: true
                    text: root.store.charge + "%"
                }
                Label { visible: !!root.device?.charging; typeRole: "detail"; text: I18n.tr("Charging") }
                Blade {
                    Layout.fillWidth: true
                    fraction: Math.max(0, root.store.charge / 100)
                    fill: root.store.charge < 15 ? Lithic.amber : Lithic.jade
                    ChiselNumberBehavior on fraction {}
                }
            }
            Label {
                visible: !root.device?.active && root.store.running
                width: parent.width
                wrapMode: Text.Wrap
                typeRole: "detail"
                text: I18n.tr("Open Ryoku Hub on your phone to pick up files.")
            }
            Flow {
                width: parent.width
                spacing: LithicTokens.space.s2 * root.s
                Plaque {
                    text: !root.store.running ? I18n.tr("Start sharing") : I18n.tr("Send file")
                    glyph: !root.store.running ? "power_settings_new" : "upload_file"
                    enabled: !root.store.busy && (root.panel.canSend || !root.store.running)
                    busy: root.store.job === "send" || root.store.job === "service"
                    onClicked: root.panel.act(root.store.running ? "send" : "start")
                }
                Plaque {
                    visible: root.store.running && root.store.state.controls === true
                    kind: "line"
                    text: I18n.tr("Send song")
                    glyph: "music_note"
                    enabled: !root.store.busy && root.panel.canSend
                    busy: root.store.job === "tune"
                    onClicked: root.panel.act("tune")
                }
                IconPlaque {
                    id: photo
                    visible: root.panel.canSend
                    kind: "quiet"
                    accessibleName: I18n.tr("Take a photo here")
                    glyph: "photo_camera"
                    enabled: !root.store.busy
                    onClicked: root.panel.act("photo")
                }
            }
        }
    }

    Label { typeRole: "group"; stamp: true; ink: Lithic.fg2; text: I18n.tr("Shared with all phones") }
    Slab {
        width: parent.width
        Column {
            width: parent.width
            Repeater {
                model: [
                    { key: "files", label: I18n.tr("Files"), detail: I18n.tr("Send and receive files and photos") },
                    { key: "clipboard", label: I18n.tr("Clipboard"), detail: I18n.tr("Read and replace copied text") },
                    { key: "music", label: I18n.tr("RyoTunes library"), detail: I18n.tr("Likes, downloads, playlists and audio levels") },
                    { key: "controls", label: I18n.tr("Desktop controls"), detail: I18n.tr("Music, volume, wallpaper and screen lock") },
                    { key: "preview", label: I18n.tr("Desktop preview"), detail: I18n.tr("Wallpaper and system stats") }
                ]
                delegate: SettingRow {
                    id: row
                    required property var modelData
                    required property int index
                    width: parent.width
                    title: modelData.label
                    detail: modelData.detail
                    first: index === 0
                    activatable: !root.store.busy
                    readonly property bool allowed: root.store.state[modelData.key] === true
                    function toggle() {
                        root.store.command(["allow", modelData.key, allowed ? "off" : "on"]);
                    }
                    onActivated: toggle()
                    Toggle {
                        anchors.verticalCenter: parent.verticalCenter
                        checked: row.allowed
                        Accessible.name: row.title
                        enabled: !root.store.busy
                        onToggled: {
                            checked = Qt.binding(() => row.allowed);
                            row.toggle();
                        }
                    }
                }
            }
        }
    }
}
