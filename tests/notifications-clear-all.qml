import QtQuick
import Quickshell
import Quickshell.Io
import shell.services as Shell

// Clear all must dismiss the whole history in one pass, and a notification
// replaced in place must move under its new app heading.
//
// The card built its app groups as a live binding over Notifs.history, and each
// dismissal re-evaluates that history, so every message rebuilt every row:
// quadratic work that froze the panel. With 100 notifications the shipped card
// held the GUI thread for 9,268 ms here; one rebuild per burst takes about
// 160 ms. The probe loads the real card against the shell's notification server
// (tests/notifications-clear-all.sh gives it a private bus) and times the same
// call the Clear all button makes.
//
// The groups are a copy of appName and appIcon, and a sender can replace a
// notification in place, which writes those fields and leaves Notifs.history
// unchanged. The second case sends one notification, then replaces the same id
// twice: once with only the app name changed, then once with only the icon
// changed. Each step reads the group back, so dropping either the appName or
// the appIcon watch leaves one heading or icon stale.
//
// The last case has the sender close its own message, as browsers and chat apps
// do seconds after sending: it must stay in the inbox until dismissed. The copy
// must not reach tracked or history, whose items Store subshells call methods on.
ShellRoot {
    id: probe

    readonly property string repo: Quickshell.env("RYOKU_REPO") || "/repo"
    readonly property int target: 100
    // the shipped card is an order of magnitude above this; one rebuild is far
    // below it, so the gate survives a slow or loaded runner.
    readonly property int budgetMs: 2000
    property int phase: 0
    property int waited: 0
    property int caseWaited: 0
    property int sent: 0
    property int clearedMs: -1
    property string replaceId: ""
    // Date.now() does not fit in a QML int.
    property double clearStarted: 0

    QtObject {
        id: stubScene
        property real cardMaxHeight: 700
    }

    function log(message) { console.log("PROBE: " + message) }

    function groups() {
        return card.item && card.item.groups ? card.item.groups : [];
    }

    // Groups are per app, so one sender is one group. The count that matters
    // is the notifications inside them: an empty card has zero of those.
    function shownCount() {
        const list = groups();
        let count = 0;
        for (let index = 0; index < list.length; ++index)
            count += (list[index].notifications || []).length;
        return count;
    }

    function heading() {
        const list = groups();
        return list.length > 0 ? String(list[0].name) : "";
    }

    function groupIcon() {
        const list = groups();
        return list.length > 0 ? String(list[0].icon) : "";
    }

    Process {
        id: publish
        onExited: probe.sent += 10
    }

    // notify-send -p prints the id the server assigned. The later calls send
    // that id back with -r, so the server replaces the same notification rather
    // than adding a second one.
    Process {
        id: replace
        property bool capture: true
        stdout: StdioCollector {
            id: replaceOut
            waitForEnd: true
            onStreamFinished: {
                if (!replace.capture)
                    return;
                replace.capture = false;
                probe.replaceId = String(text).trim();
                if (probe.replaceId.length === 0) {
                    probe.log("FAIL: notify-send printed no notification id");
                    Qt.quit();
                    return;
                }
                probe.log("sent notification " + probe.replaceId + " as \"" + probe.heading() + "\"");
            }
        }
    }

    // The server owns the bus name a moment after load, so the messages go out
    // in batches and every one that arrives is counted.
    Timer {
        interval: 300
        repeat: true
        running: probe.phase === 0
        onTriggered: {
            if (publish.running || probe.sent >= probe.target)
                return;
            const from = probe.sent;
            const to = Math.min(from + 10, probe.target);
            publish.command = ["sh", "-c",
                "i=$1; while [ $i -lt $2 ]; do notify-send -a Probe \"Message $i\" \"body $i\"; i=$((i+1)); done",
                "sh", String(from), String(to)];
            publish.running = true;
        }
    }

    Loader {
        id: card
        active: true
        Component.onCompleted: card.setSource(probe.repo
            + "/ryoku/shell/quickshell/shell/subshells/orpheus/qml/cards/NotificationsCard.qml",
            { "scene": stubScene })
        onStatusChanged: if (status === Loader.Error) probe.log("FAIL: the card did not load")
    }

    Timer {
        id: settle
        interval: 100
        onTriggered: {
            // clearAll returns before the zero-interval rebuild runs. Keep
            // polling until that rebuild has emptied the card, and count the
            // wait: a rebuild that blocks the thread shows up as a late settle.
            const count = card.item ? card.item.groups.length : -1;
            const shown = probe.shownCount();
            const history = Shell.Notifs.history.length;
            const total = Date.now() - probe.clearStarted;
            if ((count !== 0 || history !== 0) && total < probe.budgetMs) {
                settle.restart();
                return;
            }
            probe.log("groups " + count + ", shown " + shown + ", history " + history
                + ", settled in " + total + " ms");
            const ok = count === 0 && history === 0
                && probe.clearedMs < probe.budgetMs && total < probe.budgetMs;
            probe.log((ok ? "PASS" : "FAIL")
                + ": clear all emptied the card within " + total + " ms");
            if (!ok) {
                Qt.quit();
                return;
            }
            // The server is warm and the history is empty, which is what the
            // in-place replace case needs.
            probe.phase = 3;
            probe.caseWaited = 0;
            replace.capture = true;
            replace.command = ["notify-send", "-p", "-a", "Probe Before", "-n", "dialog-warning",
                "Replace me", "one notification"];
            replace.running = true;
        }
    }

    Timer {
        interval: 100
        repeat: true
        running: true
        onTriggered: {
            probe.waited += 100;
            if (probe.phase >= 3)
                probe.caseWaited += 100;
            if (probe.phase === 0) {
                const history = Shell.Notifs.history.length;
                const shown = probe.shownCount();
                // The card rebuilds on a timer, so the history can be full while
                // the rows are still empty. Clearing before they appear would
                // pass even if the card never built a group at all.
                if (history >= probe.target && probe.sent >= probe.target && shown === history) {
                    probe.phase = 1;
                    probe.log("arrived " + history + " notifications, card shows " + shown
                        + ", in " + probe.waited + " ms");
                    probe.log("PASS: the card shows the history before clear all");
                } else if (probe.waited > 30000) {
                    probe.log("FAIL: history " + history + ", card shows " + shown);
                    Qt.quit();
                }
            } else if (probe.phase === 1) {
                probe.phase = 2;
                const count = Shell.Notifs.history.length;
                const started = Date.now();
                probe.clearStarted = started;
                Shell.Notifs.clearAll();
                probe.clearedMs = Date.now() - started;
                probe.log("clear all of " + count + " notifications returned in " + probe.clearedMs + " ms");
                probe.log((probe.clearedMs < probe.budgetMs ? "PASS" : "FAIL")
                    + ": clear all returned in " + probe.clearedMs + " ms");
                settle.restart();
            } else if (probe.phase === 3) {
                if (replace.running || probe.replaceId.length === 0)
                    return;
                const name = probe.heading();
                const icon = probe.groupIcon();
                if (name !== "Probe Before" || icon !== "dialog-warning"
                        || probe.shownCount() !== 1) {
                    if (probe.caseWaited > 5000) {
                        probe.log("FAIL: the card shows \"" + name + "\", icon \"" + icon
                            + "\" and " + probe.shownCount() + " notifications before the replace");
                        Qt.quit();
                    }
                    return;
                }
                probe.phase = 4;
                probe.caseWaited = 0;
                probe.log("card shows \"" + name + "\" and icon \"" + icon + "\" before the replace");
                // Only the app name changes here: the appIcon watch must not be
                // what rebuilds the heading.
                replace.command = ["notify-send", "-r", probe.replaceId,
                    "-a", "Probe After", "-n", "dialog-warning",
                    "Replace me", "one notification"];
                replace.running = true;
            } else if (probe.phase === 4) {
                if (replace.running)
                    return;
                const name = probe.heading();
                const icon = probe.groupIcon();
                const count = probe.groups().length;
                const shown = probe.shownCount();
                // The same id must stay one notification under one group: a
                // second group would mean the server added rather than replaced.
                if (name !== "Probe After" || icon !== "dialog-warning"
                        || count !== 1 || shown !== 1) {
                    if (probe.caseWaited > 5000) {
                        probe.log("FAIL: the renamed notification left heading \"" + name
                            + "\", icon \"" + icon + "\", groups " + count + ", shown " + shown);
                        Qt.quit();
                    }
                    return;
                }
                probe.log("PASS: the app name replace moved the group heading to \"" + name
                    + "\" in place");
                probe.phase = 5;
                probe.caseWaited = 0;
                // Only the app icon changes here: the appName watch must not be
                // what rebuilds the icon.
                replace.command = ["notify-send", "-r", probe.replaceId,
                    "-a", "Probe After", "-n", "dialog-information",
                    "Replace me", "one notification"];
                replace.running = true;
            } else if (probe.phase === 5) {
                if (replace.running)
                    return;
                const name = probe.heading();
                const icon = probe.groupIcon();
                const count = probe.groups().length;
                const shown = probe.shownCount();
                if (name !== "Probe After" || icon !== "dialog-information"
                        || count !== 1 || shown !== 1) {
                    if (probe.caseWaited > 5000) {
                        probe.log("FAIL: the icon replace left heading \"" + name
                            + "\", icon \"" + icon + "\", groups " + count + ", shown " + shown);
                        Qt.quit();
                    }
                    return;
                }
                probe.log("PASS: the icon replace moved the group icon to \"" + icon + "\" in place");
                probe.phase = 6;
                // The sender closes that message and a progress card, the way a
                // browser and a file manager do.
                replace.command = ["sh", "-c", "close() { gdbus call --session"
                    + " --dest org.freedesktop.Notifications --object-path /org/freedesktop/Notifications"
                    + " --method org.freedesktop.Notifications.CloseNotification \"$1\"; };"
                    + " close \"$1\"; close \"$(notify-send -p -a Files -h int:value:40 Copying)\"",
                    "sh", probe.replaceId];
                replace.running = true;
            } else if (probe.phase === 6) {
                if (replace.running)
                    return;
                // Two ticks, so the card has rebuilt from the final history.
                probe.phase = 7;
            } else if (probe.phase === 7) {
                const history = Shell.Notifs.inbox;
                const kept = history.length === 1 && history[0].summary === "Replace me"
                    && history[0].body === "one notification" && Shell.Notifs.tracked.length === 0
                    && Shell.Notifs.history.length === 0
                    && Shell.Notifs.timeLabel(history[0]).length > 0
                    && Shell.Notifs.hasUnread && probe.shownCount() === 1;
                probe.log((kept ? "PASS" : "FAIL") + ": a message its sender closed stays unread in the"
                    + " history, a finished progress card does not (history " + history.length
                    + ", shown " + probe.shownCount() + ", unread " + Shell.Notifs.hasUnread + ")");
                if (kept)
                    Shell.Notifs.dismiss(card.item.groups[0].notifications[0]);
                const left = Shell.Notifs.inbox.length;
                probe.log((left === 0 && !Shell.Notifs.hasUnread ? "PASS" : "FAIL")
                    + ": dismissing it empties the history (" + left + " left)");
                Qt.quit();
            }
        }
    }
}
