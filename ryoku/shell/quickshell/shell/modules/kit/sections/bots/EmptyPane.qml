pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// No bots to show: Ryoni is not installed, is not answering, or has none yet.
// Each has one thing to do about it.
Item {
    id: root

    required property var source
    property bool busy: false
    signal acted(string what)

    readonly property real unit: Lithic.scaleOf(root)
    readonly property string why: source?.missing ? "missing" : source?.failure ? "offline" : source?.connected ? "none" : "wait"
    readonly property var copy: ({
        missing: [I18n.tr("Put some bots to work"), I18n.tr("Ryoni runs bots that answer questions, do tasks on a schedule and ask before they act. Once it is installed they show up here."), I18n.tr("Get Ryoni"), "download"],
        offline: [I18n.tr("Ryoni is not answering"), I18n.tr("Your bots and chats are safe. Open Ryoni to start it again."), I18n.tr("Open Ryoni"), "open_in_new"],
        none: [I18n.tr("No bots yet"), I18n.tr("Create your first bot in Ryoni and it shows up here."), I18n.tr("Create a bot"), "add"],
        wait: [I18n.tr("Connecting to Ryoni…"), "", "", ""]
    })[why]

    function takeFocus() {
        (action.visible ? action : root).forceActiveFocus();
    }

    Column {
        anchors.centerIn: parent
        width: Math.min(420 * root.unit, parent.width - 2 * LithicTokens.space.s4 * root.unit)
        spacing: LithicTokens.space.s3 * root.unit

        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: LithicTokens.space.s3 * root.unit

            Repeater {
                model: ["cat", "crown", "rocket"]
                BotPortrait {
                    required property string modelData
                    required property int index
                    anchors.bottom: parent?.bottom
                    character: modelData
                    size: index === 1 ? 88 : 64
                    paused: root.why === "offline" || root.why === "wait"
                }
            }
        }
        Label {
            width: parent.width
            horizontalAlignment: Text.AlignHCenter
            text: root.copy[0]
            typeRole: "section"
            wrapMode: Text.Wrap
        }
        Label {
            width: parent.width
            visible: text.length > 0
            horizontalAlignment: Text.AlignHCenter
            text: root.copy[1]
            inkRole: "fg2"
            wrapMode: Text.Wrap
        }
        Plaque {
            id: action
            anchors.horizontalCenter: parent.horizontalCenter
            visible: text.length > 0
            text: root.copy[2]
            glyph: root.copy[3]
            onClicked: root.acted(root.why)
        }
    }
}
