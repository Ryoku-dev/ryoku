pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import "../../Singletons"

QtObject {
    id: store
    property string state: "unread"
    property var usage: null
    property var periodEndsAt: null
    property bool busy: false
    property string accountID: ""
    property bool active: false
    onActiveChanged: if (!active) refreshAgain = false
    property bool refreshAgain: false

    function refresh() {
        if (!store.active)
            return;
        if (!CardAccount.signedIn) {
            store.state = CardAccount.status.state === "unavailable" ? "unavailable" : "account";
            store.periodEndsAt = null;
            store.usage = null;
            return;
        }
        if (store.busy) {
            store.refreshAgain = true;
            return;
        }
        store.busy = true;
        store.accountID = String(CardAccount.status.accountID || "");
        var p = worker.createObject(store, { accountID: store.accountID });
        p.running = true;
    }
    function finished(out, ok, accountID) {
        store.busy = false;
        store.usage = null;
        store.periodEndsAt = null;
        if (!CardAccount.signedIn || accountID !== String(CardAccount.status.accountID || "")) {
            store.state = CardAccount.status.state === "unavailable" ? "unavailable" : "account";
            store.refreshAgain = CardAccount.signedIn;
        } else if (!ok) {
            store.state = "unavailable";
        } else {
            try {
                var value = JSON.parse(out);
                store.state = String(value.state || "unavailable");
                if (typeof value.usedPercent === "number") store.usage = value.usedPercent;
                if (typeof value.periodEndsAt === "number") store.periodEndsAt = value.periodEndsAt;
            } catch (e) { store.state = "unavailable"; }
        }
        if (store.refreshAgain && store.active) {
            store.refreshAgain = false;
            Qt.callLater(function() { if (store.active) store.refresh(); });
        }
    }
    property Component worker: Component {
        Process {
            id: proc
            property string accountID: ""
            property bool started: false
            property bool finishedOnce: false
            command: ["ryoku-hub", "oni", "status"]
            stdout: StdioCollector { id: output }
            stderr: StdioCollector { }
            onStarted: { started = true; deadline.start(); }
            function finish(ok) {
                if (finishedOnce) return;
                finishedOnce = true;
                deadline.stop();
                store.finished(output.text, ok, accountID);
                destroy();
            }
            onExited: (code, status) => finish(code === 0)
            onRunningChanged: if (!running && !started) finish(false)
            property Timer deadline: Timer {
                interval: 60000
                onTriggered: { proc.running = false; proc.finish(false); }
            }
        }
    }
}
