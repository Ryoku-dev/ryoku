import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// One turn of a chat: the owner's words in a bubble, the bot's beside its
// portrait, and what happened in between as a quiet line.
Item {
    id: root

    required property var bot
    property string role: "bot"
    property string text: ""
    property var files: []
    property string stamp: ""
    property bool failed: false

    readonly property real unit: Lithic.scaleOf(root)
    readonly property real inset: LithicTokens.space.s3 * unit
    readonly property bool outgoing: role === "user"
    readonly property bool event: role === "event"

    implicitHeight: outgoing ? bubble.height : event ? happened.implicitHeight : Math.max(face.height, reply.implicitHeight)
    Accessible.role: Accessible.StaticText
    Accessible.name: outgoing ? I18n.tr("You said %1").arg(text) : event ? text : I18n.tr("%1 replied. %2").arg(bot?.name ?? "").arg(text)

    CutRect {
        id: bubble
        visible: root.outgoing
        anchors.right: parent.right
        width: Math.min(root.width * 0.78, words.implicitWidth + 2 * root.inset)
        height: words.implicitHeight + 2 * LithicTokens.space.s2 * root.unit
        part: "card"
        fill: Lithic.container

        Label {
            id: words
            x: root.inset
            y: LithicTokens.space.s2 * root.unit
            width: Math.max(0, parent.width - 2 * root.inset)
            text: root.outgoing ? [root.text, ...root.files.map(file => file.name)].filter(Boolean).join("\n") : ""
            ink: Lithic.containerInk
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    Label {
        id: happened
        visible: root.event
        width: root.width
        horizontalAlignment: Text.AlignHCenter
        text: root.event ? root.text : ""
        typeRole: "caption"
        inkRole: "fg2"
        wrapMode: Text.Wrap
        elide: Text.ElideNone
    }

    BotPortrait {
        id: face
        visible: !root.outgoing && !root.event
        character: root.bot?.portrait ?? "crown"
        size: 28
    }
    Column {
        id: reply
        visible: face.visible
        x: face.width + root.inset
        y: Math.round(4 * root.unit)
        width: root.width - x
        spacing: LithicTokens.space.s1 * root.unit

        MessageText {
            width: parent.width
            text: reply.visible ? root.text : ""
        }
        Label {
            visible: text.length > 0
            text: [root.failed ? I18n.tr("Run failed") : "", root.stamp].filter(Boolean).join(" · ")
            typeRole: "caption"
            ink: root.failed ? Lithic.jasper : Lithic.fg3
        }
    }
}
