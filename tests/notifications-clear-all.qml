import QtQuick
import Quickshell
import Quickshell.Io
import shell.services as Shell

// Clear all must dismiss the whole history in one pass.
//
// The card built its app groups as a live binding over Notifs.history, and each
// dismissal re-evaluates that history, so every message rebuilt every row:
// quadratic work that froze the panel. With 100 notifications the shipped card
// held the GUI thread for 9,268 ms here; one rebuild per burst takes about
// 160 ms. The probe loads the real card against the shell's notification server
// (tests/notifications-clear-all.sh gives it a private bus) and times the same
// call the Clear all button makes.
ShellRoot {
    id: probe

    readonly property string repo: Quickshell.env("RYOKU_REPO") || "/repo"
    readonly property int target: 100
    // the shipped card is an order of magnitude above this; one rebuild is far
    // below it, so the gate survives a slow or loaded runner.
    readonly property int budgetMs: 2000
    property int phase: 0
    property int waited: 0
    property int sent: 0
    property int clearedMs: -1
    // Date.now() does not fit in a QML int.
    property double clearStarted: 0

    QtObject {
        id: stubScene
        property real cardMaxHeight: 700
    }

    function log(message) { console.log("PROBE: " + message) }

    // Groups are per app, so one sender is one group. The count that matters
    // is the notifications inside them: an empty card has zero of those.
    function shownCount() {
        const groups = card.item && card.item.groups ? card.item.groups : [];
        let count = 0;
        for (let index = 0; index < groups.length; ++index)
            count += (groups[index].notifications || []).length;
        return count;
    }

    Process {
        id: publish
        onExited: probe.sent += 10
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
            + "/ryoku/shell/quickshell/shell/modules/bar/barstyles/orpheus/cards/NotificationsCard.qml",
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
            const groups = card.item ? card.item.groups.length : -1;
            const shown = probe.shownCount();
            const history = Shell.Notifs.history.length;
            const total = Date.now() - probe.clearStarted;
            if ((groups !== 0 || history !== 0) && total < probe.budgetMs) {
                settle.restart();
                return;
            }
            probe.log("groups " + groups + ", shown " + shown + ", history " + history
                + ", settled in " + total + " ms");
            const ok = groups === 0 && history === 0
                && probe.clearedMs < probe.budgetMs && total < probe.budgetMs;
            probe.log((ok ? "PASS" : "FAIL")
                + ": clear all emptied the card within " + total + " ms");
            Qt.quit();
        }
    }

    Timer {
        interval: 100
        repeat: true
        running: true
        onTriggered: {
            probe.waited += 100;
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
            }
        }
    }
}
