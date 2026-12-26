pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

Singleton {
    id: root
    property var status: ({ state: "unread" })
    property string job: ""
    property string error: ""
    property string message: ""
    property bool active: false
    // this month's share of Ember's assistant, from `account ember status`; null until read
    property var emberUsage: null
    // whether that was asked and came back, even without an answer
    property bool emberRead: false
    readonly property bool signedIn: status.state === "signed_in"
    readonly property bool pending: status.state === "pending"
    readonly property bool busy: job !== ""

    function run(args, done) {
        if (root.busy)
            return;
        root.job = args.join(" ");
        root.error = "";
        Changes.run(["ryoku-hub", "account"].concat(args), function(ok, out, err) {
            root.job = "";
            var value = null;
            if (ok) {
                try { value = JSON.parse(out); }
                catch (e) { ok = false; err = I18n.tr("The Account tool returned unreadable data."); }
            }
            if (!ok) {
                root.error = String(err || I18n.tr("The Account request failed.")).trim().replace(/^ryoku-hub:\s*/, "");
                return;
            }
            if (done)
                done(value);
        }, { timeout: 60000 });
    }
    function refresh() {
        root.run(["status"], function(value) {
            root.status = value;
            root.refreshEmber();
        });
    }
    // its own call, not run(): a slow answer must not hold the page's buttons busy
    function refreshEmber() {
        if (!root.signedIn) {
            root.emberUsage = null;
            root.emberRead = false;
            return;
        }
        Changes.run(["ryoku-hub", "account", "ember", "status"], function(ok, out) {
            try { root.emberUsage = ok ? JSON.parse(out) : null; }
            catch (e) { root.emberUsage = null; }
            root.emberRead = true;
        }, { timeout: 30000 });
    }
    function signIn() { root.run(["signin"], function(value) { root.status = value; }); }
    function poll() {
        root.run(["poll"], function(value) {
            root.status = value;
            if (value.state === "signed_in")
                root.refresh();
        });
    }
    function cancel() { root.run(["cancel"], function(value) { root.status = value; }); }
    function signOut() {
        root.run(["signout"], function(value) {
            root.status = value;
            root.emberUsage = null;
            root.emberRead = false;
        });
    }
    function website() { root.run(["website"], function() { root.message = I18n.tr("Continue in your system browser, then refresh here."); }); }
    property Timer pollTimer: Timer {
        interval: 1000
        repeat: true
        running: root.active && root.pending && !root.busy && root.error === ""
        onTriggered: {
            if (Date.now() / 1000 >= Number(root.status.nextPollAt || 0))
                root.poll();
        }
    }
}
