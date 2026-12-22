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
    // a design this machine wears: drawn on this machine's own card only
    readonly property var worn: status.worn || null
    readonly property string wornError: status.wornError || ""
    readonly property string designError: status.designError || ""
    // the built-in card styles this badge's login owns: a style is one holder's own look
    readonly property var ownStyles: root.badge && Array.isArray(status.styles) ? status.styles : []
    property var preview: null
    property var checked: null
    property var candidate: null
    // what this machine's own card draws: the studio's preview, then the worn design
    readonly property var ownDesign: root.preview || root.worn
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
    property bool reread: false
    property bool rereadFresh: false
    property int statusRevision: 0
    property bool reading: false
    // the error came from a background status read, so its next success clears it
    property string errorFrom: ""
    function words(err) {
        var s = String(err || "").trim().replace(/^ryoku-hub:\s*/, "");
        if (/timeout|deadline|timed out/i.test(s))
            return I18n.tr("Ryoku's servers took too long. Try again when you are online.");
        if (/network|connection|no such host|dial tcp|TLS/i.test(s))
            return I18n.tr("Ryoku's servers could not be reached. Check your connection and try again.");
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
    // fresh asks the team list again, so a badge issued a moment ago shows; plain reads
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
    function clearPreview() { root.preview = null; }
    // keeps a checked design folder on this machine's card after the studio closes
    function wear(dir) {
        root.run("wear", ["ryoku-hub", "design", "wear", dir], function(result) {
            root.status = result;
            root.preview = null;
            root.message = I18n.tr("Applied to your card on this machine.");
        });
    }
    function unwear() {
        root.run("unwear", ["ryoku-hub", "design", "unwear"], function(result) {
            root.status = result;
            root.message = I18n.tr("Your card is back to its classic look.");
        });
    }
    function saveDesign(dir, out) {
        root.run("pack", ["ryoku-hub", "design", "pack", dir, out], function() {
            root.message = I18n.tr("Saved to %1.").replace("%1", out);
        });
    }
    Timer { interval: 600000; repeat: true; running: root.settingsOpen; onTriggered: root.refresh(true) }
    onSettingsOpenChanged: { if (root.settingsOpen) root.refresh(true); }
    Component.onCompleted: root.refresh()
}
