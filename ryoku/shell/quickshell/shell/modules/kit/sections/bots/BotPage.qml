pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

// One bot: what it waits for, its tasks, its next run and what it last said.
Page {
    id: root

    required property var source
    required property var bot
    property real now: 0
    property bool adding: false
    signal openRequested(string threadId)
    signal ryoniRequested(var command)

    function add() {
        adding = true;
        toTop();
        form.takeFocus();
    }

    readonly property string botId: bot?.id ?? ""
    readonly property var asks: (source?.needs ?? []).filter(item => item.botId === botId)
    onBotIdChanged: adding = false

    ColumnLayout {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s2 * root.unit

        Label {
            Layout.fillWidth: true
            visible: text.length > 0
            text: root.bot?.purpose ?? ""
            inkRole: "fg2"
            wrapMode: Text.Wrap
        }
        Label {
            Layout.fillWidth: true
            visible: root.bot?.paused ?? false
            text: I18n.tr("Paused. Its tasks and schedules wait until you resume it. Chats still answer.")
            typeRole: "detail"
            ink: Lithic.fg
            wrapMode: Text.Wrap
        }
        Plaque {
            visible: root.bot?.storage ?? false
            enabled: !(root.bot?.busy ?? false)
            kind: "tonal"
            small: true
            glyph: "storage"
            text: I18n.tr("Review Downloads")
            onClicked: {
                root.source.send(root.bot, I18n.tr("Review Downloads and tell me what’s taking up space."));
                root.openRequested("");
            }
        }
    }
    NeedsList {
        solo: true
        source: root.source
        rows: root.asks
        now: root.now
        onOpenRequested: item => root.openRequested(item.threadId)
        onRyoniRequested: command => root.ryoniRequested(command)
    }
    WorkGroup {
        id: tasks
        visible: !(root.bot?.controller ?? true)
        title: I18n.tr("Tasks")
        note: String(rows.filter(task => task.status !== "done").length || "")
        // what waits is already above, here and in the last result
        rows: (root.bot?.tasks ?? []).filter(task => !root.asks.some(item => item.task?.id === task.id))
        tools: Plaque {
            visible: !root.adding
            small: true
            kind: "tonal"
            glyph: "add"
            text: I18n.tr("New task")
            onClicked: root.add()
        }
        delegate: TaskRow {
            required property var modelData
            required property int index

            task: modelData
            bot: root.bot
            source: root.source
            now: root.now
            first: index === 0
            last: index === tasks.rows.length - 1
            onOpenRequested: threadId => root.openRequested(threadId)
        }

        NewTask {
            id: form
            visible: root.adding
            width: parent.width
            paused: root.bot?.paused ?? false
            onClosed: root.adding = false
            onCreated: (title, detail, start) => {
                root.source.request({ op: "bot-work", action: "add", botId: root.bot.id, title: title, detail: detail, start: start });
                root.adding = false;
            }
        }
        Label {
            visible: root.bot?.tasks.length === 0 && !root.adding
            text: I18n.tr("No tasks yet")
            typeRole: "detail"
        }
    }
    WorkGroup {
        id: later
        visible: rows.length > 0
        title: I18n.tr("Next scheduled run")
        rows: root.bot?.timer ? [root.bot.timer] : []
        delegate: WorkRow {
            required property var modelData

            glyph: "schedule"
            title: modelData.task?.title ?? I18n.tr("Scheduled run")
            meta: Words.when(modelData.at)
        }
    }
    WorkGroup {
        id: past
        visible: rows.length > 0
        title: I18n.tr("Last result")
        rows: root.bot?.last && !root.asks.some(item => item.run?.id === root.bot.last.id) ? [root.bot.last] : []
        delegate: WorkRow {
            required property var modelData

            glyph: modelData.failed ? "error" : "check_circle"
            tone: modelData.failed ? Lithic.jasper : Lithic.jade
            title: modelData.title || I18n.tr("Finished")
            meta: [modelData.failed ? I18n.tr("Run failed") : I18n.tr("Finished"), Words.ago(modelData.at, root.now)].join(" · ")
            detail: modelData.text
            opens: true
            onClicked: root.openRequested(modelData.threadId)
        }
    }
}
