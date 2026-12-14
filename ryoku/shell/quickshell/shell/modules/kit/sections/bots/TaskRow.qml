import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// One of a bot's tasks, with what can be done to it now. A team's task only
// shows: its goal runs it and Controller reviews it.
WorkRow {
    id: root

    required property var task
    required property var bot
    required property var source
    property real now: 0
    signal openRequested(string threadId)

    readonly property bool turning: !!task.running
    readonly property bool done: task.status === "done"
    readonly property bool asks: task.flow?.stage === "ask"
    readonly property bool review: task.status === "review"
    readonly property bool mine: !task.team && !bot?.controller
    readonly property bool waiting: source.pending(task.id)

    busy: turning
    dim: done
    glyph: failed ? "error" : done ? "check_circle" : review ? "rate_review" : task.status === "waiting" ? "hourglass_empty" : "radio_button_unchecked"
    readonly property bool failed: task.failed
    tone: failed ? Lithic.jasper : done ? Lithic.jade : review ? Lithic.amber : Lithic.fg3
    title: task.title
    meta: [task.team ? I18n.tr("Team goal") : "", turning ? I18n.tr("Working") + " · " + Words.clock(task.running.at, now)
        : failed ? I18n.tr("Run failed") : asks ? I18n.tr("Has a question") : review ? I18n.tr("Ready for review") : done ? I18n.tr("Done") : task.status === "waiting" ? I18n.tr("Waiting") : I18n.tr("Planned"),
        !turning && task.at ? Words.ago(task.at, now) : ""].filter(Boolean).join(" · ")
    metaInk: turning ? Lithic.lapis : tone === Lithic.fg3 || done ? Lithic.fg2 : tone
    detail: done ? "" : task.detail

    Plaque {
        readonly property string thread: (root.asks ? root.task.threadId : root.task.resultThread) ?? ""
        visible: root.review && root.mine && !!thread
        small: true
        kind: "quiet"
        text: root.asks ? I18n.tr("Answer") : I18n.tr("Review")
        onClicked: root.openRequested(thread)
    }
    Plaque {
        visible: root.mine && !root.turning && !root.done
        enabled: !root.waiting
        small: true
        kind: root.review ? "tonal" : "quiet"
        glyph: root.review ? "check" : ""
        text: I18n.tr("Done")
        onClicked: root.source.request({ op: "bot-work", action: "status", taskId: root.task.id, status: "done" })
    }
    Plaque {
        visible: root.mine && !root.done && !root.review
        enabled: !root.waiting && (root.turning || !root.bot?.paused)
        small: true
        kind: "tonal"
        glyph: root.turning ? "stop" : root.failed ? "refresh" : "play_arrow"
        text: root.turning ? I18n.tr("Stop") : root.failed ? I18n.tr("Try again") : I18n.tr("Run")
        onClicked: root.source.request(root.turning ? { op: "bot-cancel", threadId: root.task.running.threadId } : { op: "run", taskId: root.task.id })
    }
}
