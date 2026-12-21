pragma Singleton

import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

Singleton {
    id: root

    property bool settingsOpen: false
    property var status: ({})
    property bool loaded: false
    readonly property string request: status.request || ""
    readonly property var badge: status.badge || null
    readonly property var ownBadge: root.badge
    readonly property bool owner: status.owner === true
    // the card's signed record is published for friends' binders; anyone may opt in, badge or not
    readonly property bool online: status.online === true
    // the approved design friends see on this card
    readonly property var design: status.design || null
    // a design this machine wears privately until it is approved: drawn on this machine's own
    // card only, never on the published record or in friends' binders
    readonly property var worn: status.worn || null
    readonly property string wornError: status.wornError || ""
    readonly property string designError: status.designError || ""
    // the built-in card styles this badge's login owns: a style is one holder's own look
    readonly property var ownStyles: root.badge && Array.isArray(status.styles) ? status.styles : []
    property var preview: null
    property var checked: null
    property var candidate: null
    // what this machine's own card draws: the studio's preview, then the approved design, then the
    // privately worn one
    readonly property var ownDesign: root.preview || root.design || root.worn
    readonly property bool previewing: root.preview !== null
    // the Card Studio project this machine's card draws itself, {id, dir}, or null: the reader's
    // last word on their own machine, over every pack (`ryoku-hub studio wear`)
    property var live: null
    property var video: null
    property bool videoLoading: false
    property bool videoFailed: false
    property int videoRequest: 0
    onLiveChanged: {
        root.video = null;
        root.refreshVideo();
    }
    function refreshVideo() {
        const id = root.live?.id;
        const request = ++root.videoRequest;
        root.videoLoading = !!id;
        root.videoFailed = false;
        if (!id)
            return;
        Changes.run(["ryoku-hub", "studio", "video", "get", id], (ok, out) => {
            if (request !== root.videoRequest)
                return;
            let data = null;
            try { data = ok && JSON.parse(out); } catch (_) {}
            root.video = data?.revision ? data : null;
            root.videoFailed = !data;
            root.videoLoading = false;
        }, {timeout: 15000});
    }
    FileView {
        path: root.live ? root.live.dir + "/project.json" : ""
        watchChanges: true
        printErrors: false
        onFileChanged: { reload(); root.refreshVideo(); }
    }
    readonly property bool dressed: !!root.ownDesign || !!root.live
    readonly property string studioHome: (Quickshell.env("XDG_DATA_HOME") || (Quickshell.env("HOME") + "/.local/share")) + "/ryoku/card-studio"
    // worn.json may not be there to be watched yet; whoever wrote it says so
    function readLive() { liveFile.reload(); }
    FileView {
        id: liveFile
        path: root.studioHome + "/worn.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            var id = "";
            try { id = String(JSON.parse(text()).project || ""); } catch (e) { id = ""; }
            root.live = /^[0-9a-f]{12}$/.test(id) ? { id: id, dir: root.studioHome + "/projects/" + id } : null;
        }
        onLoadFailed: root.live = null
    }
    property string job: ""
    property string error: ""
    property string message: ""
    property string issuedCode: ""
    property bool reread: false
    property bool rereadFresh: false
    property int statusRevision: 0
    property bool reading: false
    property bool syncing: false
    property bool syncAgain: false
    // the error came from a background sync or status read, so their next success clears it
    property string errorFrom: ""
    // a record carries the facts the share still shows: published before the machine's full
    // read-out, it gave friends' binders a card with no threads, refresh or width
    readonly property bool factsReady: SysInfo.baseLanded && !SysInfo.loading && CardCode.ready

    function words(err) {
        var s = String(err || "").trim().replace(/^ryoku-hub:\s*/, "");
        if (/timeout|deadline|timed out/i.test(s))
            return I18n.tr("Ryoku's servers took too long. Try again when you are online.");
        if (/network|connection|no such host|dial tcp|TLS/i.test(s))
            return I18n.tr("Ryoku's servers could not be reached. Check your connection and try again.");
        if (/keyring|secret-tool|owner key/i.test(s))
            return I18n.tr("The owner's signing key is not available in the keyring.");
        var refused = /refused the card: (.*)$/i.exec(s);
        if (refused)
            return I18n.tr("Ryoku's card service refused your card: %1").replace("%1", refused[1]);
        return s || I18n.tr("The badge tool could not finish. Update Ryoku and try again.");
    }
    function fail(from, err) {
        root.error = root.words(err);
        root.errorFrom = from;
    }
    function recovered(from) {
        if (root.errorFrom === from) {
            root.error = "";
            root.errorFrom = "";
        }
    }
    // fresh asks the servers, so an approval or a withdrawal made a moment ago shows; plain reads
    // answer from what this machine already verified, so the card draws at once
    function refresh(fresh) {
        if (root.reading) {
            root.reread = true;
            root.rereadFresh = root.rereadFresh || fresh === true;
            return;
        }
        root.reading = true;
        const revision = root.statusRevision;
        Changes.run(fresh ? ["ryoku-hub", "badge", "status", "--refresh"] : ["ryoku-hub", "badge", "status"], function(ok, out, err) {
            root.reading = false;
            if (root.reread) {
                const again = root.rereadFresh;
                root.reread = false;
                root.rereadFresh = false;
                Qt.callLater(() => root.refresh(again));
            }
            if (revision !== root.statusRevision)
                return;
            if (!ok)
                root.fail("status", err);
            else {
                try { root.status = JSON.parse(out); root.recovered("status"); }
                catch (e) { root.error = I18n.tr("The badge status could not be read. Try again."); root.errorFrom = "status"; }
            }
            root.loaded = true;
        }, { timeout: 45000 });
    }
    function run(action, argv, done) {
        if (root.job !== "")
            return;
        root.job = action;
        root.error = "";
        root.errorFrom = "";
        root.message = "";
        Changes.run(argv, function(ok, out, err) {
            if (!ok) {
                if (action === "check") {
                    try { root.checked = JSON.parse(out); } catch (e) { root.checked = null; }
                }
                root.error = root.words(err);
                root.errorFrom = action;
            }
            if (ok) {
                try {
                    const result = out.trim() === "" ? ({}) : JSON.parse(out);
                    if (!result || typeof result !== "object" || (action === "wear" && !result.worn))
                        throw new Error("invalid badge result");
                    root.statusRevision++;
                    done(result);
                } catch (e) {
                    root.error = I18n.tr("The badge tool returned an unreadable answer. Try again.");
                    root.errorFrom = action;
                }
            }
            // Listeners read both the result and its error when the job clears.
            root.job = "";
            root.refresh();
        }, { timeout: 45000 });
    }
    function activate(code) {
        root.run("activate", ["ryoku-hub", "badge", "activate", String(code).trim()], function(result) {
            root.status = result;
            root.message = I18n.tr("Badge activated");
            root.scheduleSync();
        });
    }
    function setOnline(on) {
        root.run("online", ["ryoku-hub", "badge", "online", on ? "on" : "off"], function(result) {
            root.status = result;
        });
    }
    // deletes this machine's card from Ryoku's card service and from every friend's binder; the
    // card goes offline with it
    function erase() {
        root.run("erase", ["ryoku-hub", "badge", "erase"], function() {
            root.message = I18n.tr("Your card was deleted. It disappears from your friends' binders the next time their Ryoku checks for updates.");
        });
    }
    function issue(fields) {
        root.issuedCode = "";
        var program = String(fields.program || "").trim();
        root.run("issue", ["ryoku-hub", "badge", "issue", "--issuer", "owner", "--request", String(fields.request).trim(),
            "--login", String(fields.login).trim(), "--role", String(fields.role)].concat(program !== "" ? ["--program", program] : []), function(result) {
            root.issuedCode = result.code || "";
            root.message = result.published ? I18n.tr("Code made and published. Send it to the member.")
                : I18n.tr("Code made. Send it to the member; activation will try publishing it again.");
        });
    }
    function revoke(codeOrId) {
        root.run("revoke", ["ryoku-hub", "badge", "revoke", "--issuer", "owner", String(codeOrId).trim()], function(result) {
            root.message = result.published ? I18n.tr("Badge revoked") : I18n.tr("The revocation was not published. Try again when you are online.");
        });
    }
    function previewFolder(dir) {
        root.clearPreview();
        root.checked = null;
        root.candidate = null;
        root.run("check", ["ryoku-hub", "design", "check", dir], function(result) {
            root.checked = result;
            if (result.ok && result.design) {
                root.candidate = { dir: dir, name: result.design.name, spec: result.design, approved: false };
                root.preview = root.candidate;
            }
        });
    }
    function previewPending(sha) {
        root.run("fetch", ["ryoku-hub", "design", "fetch", String(sha).trim(), "--pending", "--issuer", "owner"], function(result) {
            root.candidate = { dir: result.dir, name: result.design.name, spec: result.design, approved: false };
            root.preview = root.candidate;
            root.message = I18n.tr("Preview only. This design has not been approved.");
        });
    }
    function clearPreview() { root.preview = null; }
    // keeps a checked design folder on this machine's card after the studio closes
    function wear(dir) {
        root.run("wear", ["ryoku-hub", "design", "wear", dir], function(result) {
            root.status = result;
            root.preview = null;
            root.message = I18n.tr("Applied to your card on this machine. Online sharing is unchanged.");
        });
    }
    function unwear() {
        root.run("unwear", ["ryoku-hub", "design", "unwear"], function(result) {
            root.status = result;
            root.message = I18n.tr("Your card is back to its classic look.");
        });
    }
    // takes the login's approved team design off this card, here and in friends' binders
    function retireDesign() {
        root.run("retire", ["ryoku-hub", "design", "retire"], function() {
            root.message = I18n.tr("Your approved design is off your card, here and in your friends' binders. Put it back with ryoku-hub design restore.");
        });
    }
    function saveDesign(dir, out) {
        root.run("pack", ["ryoku-hub", "design", "pack", dir, out], function() {
            root.message = I18n.tr("Saved to %1. To have friends see it, submit it from Card Studio.").replace("%1", out);
        });
    }
    function scheduleSync() {
        if (root.online && !Quickshell.env("RYOKU_STUDIO_JOB"))
            settle.restart();
    }
    function sync() {
        if (!root.online)
            return;
        if (!root.factsReady) {
            // the full read-out runs only for pages that show it; onFactsReadyChanged comes back
            if (!SysInfo.loaded && !SysInfo.loading)
                SysInfo.load();
            return;
        }
        if (root.syncing) {
            root.syncAgain = true;
            return;
        }
        root.syncing = true;
        root.syncAgain = false;
        var hero = ProfileStore.get("hero", ({})) || {};
        if (hero.kind === "custom")
            root.captureRequested();
        else
            root.publish("");
    }
    function publish(picture) {
        var argv = ["ryoku-hub", "badge", "sync"].concat(CardCode.argv.slice(3));
        if (picture !== "")
            argv = argv.concat(["--picture", picture]);
        Changes.run(argv, function(ok, out, err) {
            if (!ok)
                root.fail("sync", err);
            else {
                try { root.status = Object.assign({}, root.status, JSON.parse(out)); root.recovered("sync"); }
                catch (e) { root.error = I18n.tr("The card's publishing status could not be read."); root.errorFrom = "sync"; }
            }
            if (picture !== "")
                Changes.run(["rm", "-f", "--", picture], function() { root.finishSync(); });
            else
                root.finishSync();
        }, { timeout: 30000 });
    }
    function finishSync() {
        root.syncing = false;
        if (root.syncAgain)
            settle.restart();
    }
    // a custom picture needs a fresh still of the card; Settings renders it (a singleton can't hold
    // the card without importing the components that import it) and answers with publish() or this
    function captureFailed(reason) {
        root.error = reason;
        root.errorFrom = "sync";
        root.finishSync();
    }
    signal captureRequested()
    Timer { id: settle; interval: 3000; onTriggered: root.sync() }
    Timer { interval: 600000; repeat: true; running: root.settingsOpen; onTriggered: root.refresh(true) }
    onSettingsOpenChanged: { if (root.settingsOpen) root.refresh(true); }
    onBadgeChanged: root.scheduleSync()
    onOnlineChanged: root.scheduleSync()
    onFactsReadyChanged: { if (root.factsReady) root.scheduleSync(); }
    Connections { target: ProfileStore; function onDataChanged() { root.scheduleSync(); } }
    Component.onCompleted: root.refresh()
}
