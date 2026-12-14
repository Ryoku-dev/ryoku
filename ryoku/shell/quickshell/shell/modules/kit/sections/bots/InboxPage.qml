pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

// What waits for the owner, what runs now, what comes next, and the coding
// chats to go back to.
Page {
    id: root

    required property var source
    property real now: 0
    // a narrow tab shows what waits over its list of bots
    property bool asked: true
    signal openRequested(string botId, string threadId)
    signal ryoniRequested(var command)

    function face(id) {
        return source?.fleet.find(bot => bot.id === id) ?? null;
    }

    Label {
        Layout.fillWidth: true
        visible: root.asked && !needs.visible
        text: I18n.tr("Nothing needs you. Approvals, finished tasks and failed runs show up here.")
        inkRole: "fg2"
        wrapMode: Text.Wrap
    }
    NeedsList {
        id: needs
        visible: root.asked && rows.length > 0
        source: root.source
        rows: root.source?.needs ?? []
        now: root.now
        onOpenRequested: item => root.openRequested(item.botId, item.threadId)
        onRyoniRequested: command => root.ryoniRequested(command)
    }
    WorkGroup {
        id: turns
        visible: rows.length > 0
        title: I18n.tr("Working now")
        note: String(rows.length)
        rows: root.source?.turns ?? []
        delegate: WorkRow {
            id: turn
            required property var modelData
            required property int index
            readonly property var bot: root.face(modelData.botId)

            first: index === 0
            last: index === turns.rows.length - 1
            portrait: bot?.portrait ?? ""
            title: modelData.task?.title ?? I18n.tr("Replying in chat")
            meta: [bot?.name, Words.clock(modelData.at, root.now)].filter(Boolean).join(" · ")
            opens: modelData.threadId.length > 0
            onClicked: root.openRequested(modelData.botId, modelData.threadId)

            Plaque {
                visible: turn.modelData.threadId.length > 0
                small: true
                kind: "tonal"
                glyph: "stop"
                text: I18n.tr("Stop")
                onClicked: root.source.request({ op: "bot-cancel", threadId: turn.modelData.threadId })
            }
        }
    }
    WorkGroup {
        id: later
        visible: rows.length > 0
        title: I18n.tr("Coming up")
        rows: (root.source?.upcoming ?? []).slice(0, 4)
        delegate: WorkRow {
            required property var modelData
            required property int index
            readonly property var bot: root.face(modelData.botId)

            first: index === 0
            last: index === later.rows.length - 1
            portrait: bot?.portrait ?? ""
            title: modelData.task?.title ?? I18n.tr("Scheduled run")
            meta: [bot?.name, Words.when(modelData.at)].filter(Boolean).join(" · ")
            opens: !!bot
            onClicked: root.openRequested(modelData.botId, "")
        }
    }
    WorkGroup {
        id: coding
        visible: rows.length > 0
        title: I18n.tr("Coding chats")
        rows: (root.source?.chats ?? []).slice(0, 5)
        delegate: WorkRow {
            required property var modelData
            required property int index

            first: index === 0
            last: index === coding.rows.length - 1
            glyph: modelData.state === "needs" ? "front_hand" : "code"
            tone: modelData.state === "needs" ? Lithic.amber : Lithic.fg2
            busy: modelData.state === "working"
            title: modelData.title
            meta: [modelData.project, Words.ago(modelData.at, root.now)].join(" · ")
            opens: true
            onClicked: root.ryoniRequested(["ryoni://chat/" + modelData.id])

            Glyph {
                name: "open_in_new"
                size: 16
                ink: Lithic.fg3
            }
        }
    }
}
