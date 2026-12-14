import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// One thing that waits for the owner, with its two answers.
WorkRow {
    id: root

    required property var item
    required property var source
    property real now: 0
    // on a bot's own page and in its chat, whose it is goes without saying
    property bool solo: false
    signal openRequested(var item)
    signal ryoniRequested(var command)

    readonly property var bot: source.fleet.find(bot => bot.id === item.botId) ?? null
    readonly property string kind: item.kind
    readonly property bool asking: kind === "approval"
    // a secret is typed, and a saved credential unlocked, only in Ryoni itself
    readonly property bool locked: asking && (!!item.approval.secret || item.approval.action === "vault" || item.approval.vault === true)
    readonly property bool waiting: source.pending(item.id) || kind === "failed" && source.pending(item.task.id)

    function answer(request) {
        if (!source.settling)
            source.request(request);
    }

    portrait: solo ? "" : bot?.portrait ?? ""
    glyph: asking ? "front_hand" : kind === "failed" ? "error" : kind === "question" ? "help" : kind === "review" ? "rate_review" : "flag"
    tone: kind === "failed" ? Lithic.jasper : Lithic.amber
    title: asking ? Words.ask(item.approval) : kind === "goal" ? item.goal.title : item.task.title
    meta: asking ? [solo ? "" : bot?.name ?? item.approval.origin?.title, item.approval.target !== bot?.name ? item.approval.target : ""].filter(Boolean).join(" · ")
        : kind === "goal" ? I18n.tr("Goal paused")
        : [solo ? "" : bot?.name, kind === "failed" ? I18n.tr("Run failed") : kind === "question" ? I18n.tr("Has a question") : I18n.tr("Finished"), Words.ago(item.at, now)].filter(Boolean).join(" · ")
    metaInk: kind === "failed" ? Lithic.jasper : Lithic.fg2
    detail: asking ? Words.request(item.approval) : kind === "goal" ? item.goal.reason : kind === "question" ? item.task.flow.question ?? "" : source.resultOf(item.run)
    command: asking

    Plaque {
        visible: root.asking && !root.locked || root.kind === "failed"
        enabled: !root.waiting
        small: true
        kind: "quiet"
        text: root.asking ? I18n.tr("Deny") : I18n.tr("Dismiss")
        onClicked: root.answer(root.asking ? { op: "conversation-approval", approvalId: root.item.id, allow: false }
            : { op: "bot-work", action: "seen", runId: root.item.id })
    }
    Plaque {
        visible: root.kind === "review"
        small: true
        kind: "quiet"
        text: I18n.tr("Review")
        onClicked: root.openRequested(root.item)
    }
    // Controller asks before any chat exists, so its question is answered in Ryoni.
    Plaque {
        visible: root.kind === "question"
        small: true
        kind: "tonal"
        text: I18n.tr("Answer")
        onClicked: {
            if (root.item.threadId)
                root.openRequested(root.item);
            else
                root.ryoniRequested(["ryoni://view/tasks"]);
        }
    }
    Plaque {
        visible: root.kind !== "question"
        enabled: !root.waiting && !(root.kind === "failed" && root.bot?.paused)
        small: true
        kind: root.asking ? "gold" : "tonal"
        glyph: root.kind === "failed" ? "refresh" : root.kind === "review" ? "check" : ""
        text: root.kind === "goal" || root.locked ? I18n.tr("Open Ryoni") : root.asking ? I18n.tr("Allow once")
            : root.kind === "failed" ? I18n.tr("Try again") : I18n.tr("Done")
        onClicked: {
            if (root.kind === "goal" || root.locked)
                root.ryoniRequested([root.locked ? "ryoni://view/inbox" : "ryoni://view/goals"]);
            else
                root.answer(root.asking ? { op: "conversation-approval", approvalId: root.item.id, allow: true }
                    : root.kind === "failed" ? { op: "run", taskId: root.item.task.id }
                    : { op: "bot-work", action: "status", taskId: root.item.task.id, status: "done" });
        }
    }
}
