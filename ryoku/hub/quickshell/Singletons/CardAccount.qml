pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Ryoku.Ui.Singletons

Singleton {
    id: root
    property var status: ({ state: "unread" })
    property var draft: null
    property var submission: null
    property string job: ""
    property string error: ""
    property string message: ""
    property bool active: false
    // this month's share of Ember's assistant, from `account ember status`; null until read
    property var emberUsage: null
    readonly property bool signedIn: status.state === "signed_in"
    readonly property bool pending: status.state === "pending"
    readonly property bool busy: job !== ""
    // Ryoku Ember (plan id creator-ember features), or a team grant; the card gate takes submissions from no one else
    readonly property bool creator: signedIn && !!status.creator && status.creator.active === true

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
                if (args[0] === "submission") {
                    Changes.run(["ryoku-hub", "account", "submission", "local"], function(readOK, localOut) {
                        if (readOK) {
                            try { root.submission = JSON.parse(localOut); }
                            catch (e) {}
                        }
                    });
                }
                return;
            }
            if (done)
                done(value);
        }, { timeout: 60000 });
    }
    function refresh() {
        root.run(["status"], function(value) {
            root.status = value;
            if (value.job && value.job.id)
                root.submission = value.job;
            root.refreshEmber();
        });
    }
    // its own call, not run(): a slow answer must not hold the page's buttons busy
    function refreshEmber() {
        if (!root.signedIn) {
            root.emberUsage = null;
            return;
        }
        Changes.run(["ryoku-hub", "account", "ember", "status"], function(ok, out) {
            try { root.emberUsage = ok ? JSON.parse(out) : null; }
            catch (e) { root.emberUsage = null; }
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
            root.draft = null;
            root.submission = null;
            root.emberUsage = null;
        });
    }
    function website() { root.run(["website"], function() { root.message = I18n.tr("Continue in your system browser, then refresh here."); }); }
    // links this computer's card in one step: the service's challenge is signed with the exact
    // confirmation it discloses, so the reader's click is the consent
    function linkNow() {
        root.run(["link"], function(challenge) {
            root.run(["link", challenge.challengeID, challenge.confirmation], function() {
                root.message = I18n.tr("This computer is linked to your Ryoku Account.");
                root.refresh();
            });
        });
    }
    function unlink(accountID, cardID) { root.run(["unlink", accountID, cardID], function() { root.refresh(); }); }
    function prepare(kind, path) {
        root.draft = null;
        root.run(["submission", "prepare", kind, path], function(value) { root.draft = value; });
    }
    function submit() {
        if (!root.draft)
            return;
        root.run(["submission", "submit", root.draft.nonce, root.draft.originalSha, "rights", "policy", "review"], function(value) {
            root.submission = value;
            root.draft = null;
            root.message = I18n.tr("Submitted for independent inspection and review. Queued is not approved.");
        });
    }
    function submissionAction(action) {
        if (action !== "clear" && !root.submission)
            return;
        var args = action === "clear" ? ["submission", action] : ["submission", action, root.submission.id];
        root.run(args, function(value) {
            root.submission = value;
            if (action === "select" || action === "clear") {
                Badge.scheduleSync();
                Badge.refresh(false);
                root.refresh();
            }
        });
    }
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
