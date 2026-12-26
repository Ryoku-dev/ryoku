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
    // the newest question about it; an older one's answer that comes late is dropped
    property int emberAsk: 0
    readonly property bool signedIn: status.state === "signed_in"
    readonly property bool pending: status.state === "pending"
    readonly property bool busy: job !== ""

    function forgetEmber(read) {
        root.emberAsk++;
        root.emberUsage = null;
        root.emberRead = read;
    }
    // Ember's answer belongs to the account and plan it was asked for, whichever call changes them
    function take(value) {
        const whose = s => JSON.stringify([s.state, s.accountID, s.ember]);
        if (whose(value) !== whose(root.status))
            root.forgetEmber(false);
        root.status = value;
    }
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
                if (args[0] === "status")
                    root.forgetEmber(true);
                root.error = String(err || I18n.tr("The Account request failed.")).trim().replace(/^ryoku-hub:\s*/, "");
                return;
            }
            if (done)
                done(value);
        }, { timeout: 60000 });
    }
    function refresh() {
        root.run(["status"], function(value) {
            root.take(value);
            root.refreshEmber();
        });
    }
    // its own call, not run(): a slow answer must not hold the page's buttons busy
    function refreshEmber() {
        if (!root.signedIn)
            return;
        const ask = ++root.emberAsk;
        Changes.run(["ryoku-hub", "account", "ember", "status"], function(ok, out) {
            if (ask !== root.emberAsk)
                return;
            try { root.emberUsage = ok ? JSON.parse(out) : null; }
            catch (e) { root.emberUsage = null; }
            root.emberRead = true;
        }, { timeout: 30000 });
    }
    function signIn() { root.run(["signin"], root.take); }
    function poll() {
        root.run(["poll"], function(value) {
            root.take(value);
            if (value.state === "signed_in")
                root.refresh();
        });
    }
    function cancel() { root.run(["cancel"], root.take); }
    function signOut() { root.run(["signout"], root.take); }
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
