pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

Column {
    id: root

    required property var panel
    property bool screenOnly: false
    readonly property var store: panel.store
    readonly property real s: panel.s
    readonly property var permissions: [
        [
            { key: "files", label: I18n.tr("Files"), detail: I18n.tr("Send and receive files and photos") },
            { key: "clipboard", label: I18n.tr("Clipboard"), detail: I18n.tr("Read and replace copied text") },
            { key: "binder", label: I18n.tr("Card Binder"), detail: I18n.tr("Share your system card, view the collection and add scanned cards") },
            { key: "music", label: I18n.tr("RyoTunes library"), detail: I18n.tr("Likes, downloads, playlists and audio levels") }
        ],
        [
            { key: "controls", label: I18n.tr("Desktop controls"), detail: I18n.tr("Music, volume, wallpaper and screen lock") },
            { key: "preview", label: I18n.tr("Desktop preview"), detail: I18n.tr("Wallpaper and system stats") },
            { key: "screen", label: I18n.tr("Share desktop"), detail: I18n.tr("Let a phone request a live view. Choose a display on Ryoku each time.") },
            { key: "input", label: I18n.tr("Trackpad & keyboard"), detail: I18n.tr("Click and type in any app while this computer is unlocked") }
        ],
        [
            { key: "downloads", label: I18n.tr("Downloads"), detail: I18n.tr("See the queue and start or pause downloads") },
            { key: "bots", label: I18n.tr("Bots"), detail: I18n.tr("Read recent chats and send messages to Ryoni bots") },
            { key: "updates", label: I18n.tr("App updates"), detail: I18n.tr("Offer a Hub APK to all paired phones. Installation needs approval on each phone.") }
        ]
    ]
    spacing: LithicTokens.space.s3 * s
    Reveal { id: rise; item: root; order: 1 }
    onVisibleChanged: if (visible) rise.play()

    RowLayout {
        width: parent.width
        Label { typeRole: "section"; text: I18n.tr("Access") }
        Label {
            Layout.fillWidth: true
            typeRole: "detail"
            horizontalAlignment: Text.AlignRight
            text: I18n.tr("All paired phones")
        }
    }
    Segmented {
        id: groups
        visible: !root.screenOnly
        width: parent.width
        model: [I18n.tr("Share"), I18n.tr("Remote"), I18n.tr("Tools")]
        accessibleName: I18n.tr("Sharing permissions")
        onActivated: reveal.play()
    }
    Slab {
        id: slab
        width: parent.width
        Reveal { id: reveal; item: slab }
        Column {
            width: parent.width
            Repeater {
                model: root.screenOnly ? root.permissions[1].slice(2) : root.permissions[groups.currentIndex]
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
    RowLayout {
        visible: !root.screenOnly && groups.currentIndex === 2 && root.store.state.updates === true
        width: parent.width
        Label {
            Layout.fillWidth: true
            typeRole: "detail"
            text: root.store.state.updateName || I18n.tr("No APK selected")
            elide: Text.ElideMiddle
        }
        Plaque {
            glyph: "android"
            kind: "line"
            text: I18n.tr("Choose APK")
            busy: root.store.job === "update"
            enabled: !root.store.busy
            onClicked: root.panel.act("update")
        }
    }
}
