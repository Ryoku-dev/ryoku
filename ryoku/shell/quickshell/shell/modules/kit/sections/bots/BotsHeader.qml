import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

// The tab's band: its name over the list, and who or what is open over the page.
RowLayout {
    id: root

    property bool narrow: false
    property bool listing: false
    property bool ready: false
    property real listWidth: 0
    property var bot: null
    property bool chatting: false
    property bool pausing: false
    signal backRequested()
    signal chatRequested(bool on)
    signal pauseRequested()
    signal ryoniRequested()
    signal newChatRequested()

    readonly property real unit: Lithic.scaleOf(root)
    readonly property real gutter: LithicTokens.space.s4 * unit

    spacing: LithicTokens.space.s2 * unit

    RowLayout {
        visible: root.listing || !root.ready
        Layout.preferredWidth: root.narrow || !root.ready ? -1 : root.listWidth
        Layout.fillWidth: root.narrow || !root.ready
        Layout.maximumWidth: root.narrow || !root.ready ? Number.POSITIVE_INFINITY : root.listWidth
        spacing: LithicTokens.space.s2 * root.unit

        Glyph {
            Layout.leftMargin: root.gutter
            name: "smart_toy"
            ink: Lithic.fg2
        }
        Label {
            Layout.fillWidth: true
            text: I18n.tr("Bots")
            typeRole: "section"
            Accessible.role: Accessible.Heading
        }
    }
    IconPlaque {
        visible: root.ready && !root.listing
        Layout.leftMargin: LithicTokens.space.s3 * root.unit
        small: true
        kind: "quiet"
        glyph: "arrow_back"
        accessibleName: I18n.tr("Back to all bots")
        onClicked: root.backRequested()
    }
    Item {
        visible: root.ready && root.listing && !root.narrow
        implicitWidth: root.gutter - 2 * root.spacing
    }
    BotPortrait {
        visible: !!root.bot
        character: root.bot?.portrait ?? "crown"
        paused: root.bot?.paused ?? false
        size: 36
    }
    ColumnLayout {
        visible: root.ready && !(root.narrow && root.listing)
        Layout.fillWidth: true
        Layout.minimumWidth: 0
        spacing: 0

        RowLayout {
            Layout.fillWidth: true
            spacing: LithicTokens.space.s2 * root.unit

            Label {
                Layout.maximumWidth: Math.ceil(implicitWidth) + 1
                Layout.fillWidth: true
                text: root.bot?.name ?? I18n.tr("Inbox")
                typeRole: root.bot ? "title" : "section"
                Accessible.role: Accessible.Heading
            }
            BotState {
                visible: !!root.bot
                status: root.bot?.state ?? "ready"
            }
            Item { Layout.fillWidth: true }
        }
        Label {
            Layout.fillWidth: true
            visible: text.length > 0
            text: root.bot ? root.bot.job || (root.bot.controller ? I18n.tr("Runs the team") : "") : ""
            typeRole: "caption"
            inkRole: "fg2"
        }
    }

    Plaque {
        visible: !!root.bot && !root.bot.controller && !root.chatting && !root.narrow
        enabled: !root.pausing
        small: true
        kind: "quiet"
        glyph: root.bot?.paused ? "play_arrow" : "pause"
        text: root.bot?.paused ? I18n.tr("Resume") : I18n.tr("Pause")
        onClicked: root.pauseRequested()
    }
    IconPlaque {
        visible: !!root.bot && !root.bot.controller && !root.chatting && root.narrow
        enabled: !root.pausing
        small: true
        kind: "quiet"
        glyph: root.bot?.paused ? "play_arrow" : "pause"
        accessibleName: root.bot?.paused ? I18n.tr("Resume") : I18n.tr("Pause")
        onClicked: root.pauseRequested()
    }
    Plaque {
        visible: !!root.bot && !root.bot.controller
        small: true
        kind: root.chatting ? "tonal" : "gold"
        glyph: root.chatting ? "assignment" : "chat_bubble"
        text: root.chatting ? I18n.tr("Overview") : I18n.tr("Chat")
        onClicked: root.chatRequested(!root.chatting)
    }
    Plaque {
        visible: root.ready && !root.bot
        small: true
        kind: "tonal"
        glyph: "add_comment"
        text: I18n.tr("New chat")
        accessibleName: I18n.tr("New chat in Ryoni")
        onClicked: root.newChatRequested()
    }
    IconPlaque {
        visible: root.ready
        Layout.rightMargin: LithicTokens.space.s3 * root.unit
        small: true
        kind: "quiet"
        glyph: "open_in_new"
        accessibleName: root.bot ? I18n.tr("Open bot in Ryoni") : I18n.tr("Open Ryoni")
        onClicked: root.ryoniRequested()
    }
}
