pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons
import "bots.js" as Bots

// A bot in the fleet: who it is, its state, and what it is doing. The list's
// first row is the inbox, which has a count in place of a state.
Controls.AbstractButton {
    id: root

    required property var bot
    required property bool selected
    property real now: 0

    readonly property real unit: Lithic.scaleOf(root)
    readonly property bool inbox: !bot.portrait
    readonly property color ink: selected ? Lithic.containerInk : Lithic.fg
    readonly property color quiet: selected ? Lithic.containerInk : Lithic.fg2
    readonly property string doing: {
        const need = bot.need;
        if (bot.state === "needs")
            return need.kind === "approval" ? Words.ask(need.approval) : need.task.title;
        if (bot.state === "working")
            return (bot.turn.task?.title ?? I18n.tr("Replying in chat")) + " · " + Words.clock(bot.turn.at, now);
        if (bot.state === "scheduled")
            return [Words.when(bot.timer.at), bot.timer.task?.title].filter(Boolean).join(" · ");
        return bot.job || (bot.id === Bots.CONTROLLER ? I18n.tr("Runs the team") : bot.purpose) || "";
    }

    implicitHeight: Math.round((inbox ? 44 : 56) * unit)
    leftPadding: LithicTokens.space.s2 * unit
    rightPadding: LithicTokens.space.s3 * unit
    focusPolicy: Qt.StrongFocus
    hoverEnabled: true

    Accessible.name: root.inbox ? I18n.tr("Inbox") : bot.name
    Accessible.description: root.inbox ? String(bot.waiting) : [Words.states[bot.state], doing].join(". ")
    Accessible.role: Accessible.RadioButton
    Accessible.checked: selected

    Keys.onReturnPressed: root.click()
    Keys.onEnterPressed: root.click()

    background: RowPlane {
        bare: true
        hovered: root.hovered && !root.selected
        held: root.pressed
        focused: root.visualFocus
    }

    contentItem: RowLayout {
        spacing: LithicTokens.space.s2 * root.unit

        Item {
            implicitWidth: Math.round(36 * root.unit)
            implicitHeight: implicitWidth

            BotPortrait {
                visible: !root.inbox
                character: root.bot.portrait ?? "crown"
                size: 36
                paused: root.bot.paused ?? false
            }
            Glyph {
                anchors.centerIn: parent
                visible: root.inbox
                name: "inbox"
                size: 20
                ink: root.quiet
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            Layout.minimumWidth: 0
            spacing: Math.round(2 * root.unit)

            RowLayout {
                Layout.fillWidth: true
                spacing: LithicTokens.space.s2 * root.unit

                Label {
                    Layout.fillWidth: true
                    text: root.inbox ? I18n.tr("Inbox") : root.bot.name
                    typeRole: "label"
                    ink: root.ink
                }
                BotState {
                    visible: !root.inbox
                    status: root.bot.state ?? "ready"
                    plain: root.quiet
                    tinted: !root.selected
                }
                CutRect {
                    visible: root.inbox && root.bot.waiting > 0
                    implicitWidth: Math.max(height, count.implicitWidth + LithicTokens.space.s2 * root.unit)
                    implicitHeight: Math.round(20 * root.unit)
                    part: "badge"
                    fill: Lithic.amber

                    Label {
                        id: count
                        anchors.centerIn: parent
                        text: root.bot.waiting
                        typeRole: "group"
                        numeric: true
                        ink: Lithic.inkOn(Lithic.amber)
                    }
                }
            }
            Label {
                Layout.fillWidth: true
                visible: !root.inbox
                text: root.doing
                typeRole: "caption"
                numeric: true
                ink: root.quiet
            }
        }
    }
}
