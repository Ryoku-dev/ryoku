pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "../logic.js" as Logic

// onid's approvals as the shell shows them, mirrored from the daemon's
// `oni_approval` topic. Two surfaces draw them: the Alt+Space bar, for the
// approval its own run raised, and the pop-up, for every other one. This is
// where they agree on who shows which, and the one place an answer is sent.
Singleton {
    id: root

    readonly property bool enabled: ShellSettings.get("oni.on", false) === true

    // every approval waiting for an answer, oldest first, as onid sent it
    property var pending: []
    // answered here and not yet gone from the topic
    property var sent: ({})
    // the daemon's sentence for each answer it refused
    property var errors: ({})
    // how many bar views are showing each id
    property var holds: ({})
    // when each id was first seen here
    property var seen: ({})
    // the approval the bar's run marks as its own
    property string marked: ""
    // the approvals Oni Helper shows inside its own window (the frame's `helper` ids)
    property var helper: ({})
    property real now: 0

    readonly property var state: ({ sent: root.sent, holds: root.holds, seen: root.seen, marked: root.marked, helper: root.helper })
    // what the pop-up shows
    readonly property var waiting: Logic.waiting(root.pending, root.state, root.now)

    function find(id) {
        for (let i = 0; i < root.pending.length; i++) {
            if (String(root.pending[i].id) === id)
                return root.pending[i];
        }
        return null;
    }
    function errorFor(id) {
        return root.errors[id] || "";
    }

    function hold(id) {
        if (id === "")
            return;
        const next = Object.assign({}, root.holds);
        next[id] = (next[id] || 0) + 1;
        root.holds = next;
    }
    function release(id) {
        if (id === "" || !root.holds[id])
            return;
        const next = Object.assign({}, root.holds);
        if (next[id] > 1)
            next[id] -= 1;
        else
            delete next[id];
        root.holds = next;
        root.arm();
    }

    // The approval leaves both surfaces at once. If the daemon refuses the
    // answer, it comes back carrying the daemon's sentence.
    function answer(id, verdict) {
        const sent = Object.assign({}, root.sent);
        sent[id] = true;
        root.sent = sent;
        if (root.errors[id]) {
            const errors = Object.assign({}, root.errors);
            delete errors[id];
            root.errors = errors;
        }
        Bus.call("oni.approval.answer", { id: id, verdict: verdict }, (ok, value, error) => {
            if (ok)
                return;
            const back = Object.assign({}, root.sent);
            delete back[id];
            root.sent = back;
            const errors = Object.assign({}, root.errors);
            errors[id] = String(error || I18n.tr("Oni could not take your answer."));
            root.errors = errors;
        });
    }

    function take(frame) {
        const list = frame && frame.pending ? frame.pending : [];
        const now = Date.now();
        const pending = [];
        const seen = {};
        const sent = {};
        const errors = {};
        for (let i = 0; i < list.length; i++) {
            const id = String(list[i].id);
            pending.push(list[i]);
            seen[id] = root.seen[id] === undefined ? now : root.seen[id];
            if (root.sent[id])
                sent[id] = true;
            if (root.errors[id])
                errors[id] = root.errors[id];
        }
        const helper = {};
        const claimed = frame && frame.helper ? frame.helper : [];
        for (let i = 0; i < claimed.length; i++)
            helper[String(claimed[i])] = true;
        root.helper = helper;
        root.seen = seen;
        root.sent = sent;
        root.errors = errors;
        root.pending = pending;
        root.arm();
    }
    // wake when the next approval that is being kept back may show
    function arm() {
        root.now = Date.now();
        const wait = Logic.nextWake(root.pending, root.state, root.now);
        if (wait > 0) {
            wake.interval = wait;
            wake.restart();
        } else {
            wake.stop();
        }
    }
    Timer {
        id: wake
        onTriggered: root.arm()
    }

    onEnabledChanged: {
        if (!root.enabled) {
            root.marked = "";
            root.take(null);
        }
    }

    BusTopic {
        topic: "oni_approval"
        active: root.enabled
        onUpdated: root.take(data)
    }
    BusTopic {
        topic: "oni_machine"
        active: root.enabled
        onUpdated: {
            root.marked = data && data.state === "approval" ? String(data.approval || "") : "";
            root.arm();
        }
    }
}
