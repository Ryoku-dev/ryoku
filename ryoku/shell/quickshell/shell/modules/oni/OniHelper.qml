pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "helper"

// Oni Helper: the selection pill, its menus, the composer, the answer window,
// the dictionary card and the read-aloud pill. The shell daemon gathers
// everything (the selection, its place, the run, the pins) and publishes it
// on the `oni_helper` topic; this renders it and sends intent back through
// `oni.helper.*`.
//
// Built only while Oni and Oni Helper are both on (ShellBody). At rest it holds
// one topic subscription; the window and every surface in it exist only while
// something shows, and go again once their fold has finished.
Scope {
    id: oni

    property var frame: ({})
    readonly property bool on: oni.frame.on === true
    readonly property string surface: String(oni.frame.surface || "none")
    readonly property var anchor: oni.frame.anchor || null
    readonly property var selection: oni.frame.selection || ({})
    readonly property string mode: oni.selection.mode === "write" ? "write" : "read"
    readonly property var pages: oni.frame.pages || []
    readonly property int pageIndex: Math.max(0, Math.min(Number(oni.frame.page || 0), oni.pages.length - 1))
    readonly property var page: oni.pages.length ? oni.pages[oni.pageIndex] : null
    readonly property var actions: oni.frame.actions || []
    readonly property var languages: oni.frame.languages && oni.frame.languages.length ? oni.frame.languages : ["English"]
    readonly property var status: oni.frame.status || ({ ready: true })
    readonly property var speak: oni.frame.speak || ({ state: "idle" })
    readonly property var models: oni.frame.models || []
    readonly property string model: String(oni.frame.model || "")
    readonly property var approval: oni.frame.approval || null

    // what outlives one window: kept here, the window reads it
    property var drafts: ({})
    property string lastQuestion: ""
    property real winWidth: 0
    property real winHeight: 0
    property string tone: "professional"

    // the window is up while anything shows or folds away
    property bool up: false
    property int seq: -1
    property bool probing: false
    property string listening: ""          // "" | "composer" | "follow": where dictation goes
    property bool listenSeen: false
    property string imagePath: ""          // a picture ryoshot handed over

    signal heard(string target, string text)

    function call(method, args, cb) {
        Bus.call("oni.helper." + method, args || {}, (ok, value, error) => {
            if (!ok && error && !cb)
                oni.say(String(error));
            if (cb)
                cb(ok, value, error);
        });
    }
    // a call that ends the helper: the dismiss waits for its answer, since a
    // dismiss beside it would clear the selection or the answer it works on.
    // Here, not on the window, which may be gone by then.
    function finish(method, args) {
        oni.call(method, args, (ok, value, error) => {
            if (!ok && error)
                oni.say(String(error));
            oni.call("dismiss", {}, () => {});   // refused once the call turned the helper off
        });
    }
    // a one-line note on a placard (the window shows it)
    property string said: ""
    property bool saidUndo: false
    property int saidSeq: 0
    function say(text, undo) {
        oni.said = text;
        oni.saidUndo = !!undo;
        oni.saidSeq++;
        oni.up = true;
    }
    // the last surface the window showed and closed: a later frame of the
    // same surface (a reading that stopped, a page that changed) does not
    // bring it back
    property int doneSeq: -1
    property string lastNotice: ""
    property bool primed: false

    // entry points (ShellBody's `oni` target)
    function open() { oni.call("open"); }
    function tap() { oni.call("tap"); }
    function summon() { oni.call("summon"); }
    // a picture the screenshot tool cut for Oni, no place known: the composer
    // opens where the summon puts it
    function image(path) {
        oni.forgetImage();
        oni.imagePath = path;
        oni.call("summon");
    }
    // the same, with where the cut sat (output-local logical px): the composer
    // opens at it with the picture attached
    function region(path, output, x, y, w, h) {
        oni.forgetImage();
        oni.imagePath = path;
        oni.call("region", { output: String(output), x: Number(x), y: Number(y), w: Number(w), h: Number(h) }, (ok, value, error) => {
            if (ok) return;
            oni.discard(path);
            if (oni.imagePath === path) oni.imagePath = "";
            oni.say(String(error || I18n.tr("Oni could not open with the picture.")));
        });
    }
    // a picture nobody sent is not left in the runtime directory (the daemon
    // deletes one it has read)
    function discard(path) {
        if (path.indexOf("/oni-shot-") >= 0)
            Quickshell.execDetached(["rm", "-f", "--", path]);
    }
    function forgetImage() {
        if (oni.imagePath !== "") oni.discard(oni.imagePath);
        oni.imagePath = "";
    }

    function take(data) {
        const f = data && typeof data === "object" ? data : { on: false };
        oni.frame = f;
        if (f.on !== true) {
            oni.drop();
            return;
        }
        const seq = Number(f.seq || 0);
        const fresh = seq !== oni.seq;
        oni.seq = seq;
        // a placard for each notice: a new count, or new words
        const notice = String(f.notice || "");
        const mark = f.noticeSeq !== undefined ? "#" + f.noticeSeq : notice;
        if (!oni.primed) {
            oni.primed = true;
            oni.lastNotice = mark;
        } else if (mark !== oni.lastNotice) {
            oni.lastNotice = mark;
            if (notice !== "") oni.say(notice, f.undo === true);
        }
        if (f.anchor && f.anchor.kind === "probe" && fresh && f.surface !== "none") {
            oni.probing = true;
            probe.start();
            return;
        }
        if (f.anchor && f.anchor.kind !== "probe")
            oni.probing = false;
        if (f.surface !== "none" && seq !== oni.doneSeq)
            oni.up = true;
    }
    // everything goes at once (Oni Helper turned off)
    function drop() {
        probe.stop();
        oni.probing = false;
        oni.stopListening();
        oni.up = false;
        oni.forgetImage();
    }

    // the model chip: the Gate's list as the daemon sends it, in groups
    readonly property var modelGroups: {
        const names = { auto: "", chosen: I18n.tr("Your models"), light: I18n.tr("Light"), standard: I18n.tr("Standard"), strong: I18n.tr("Strong") };
        const tints = ["lapis", "amber", "jasper", "jade"];
        const groups = [];
        const index = {};
        const list = oni.models.length ? oni.models : [{ id: "", name: I18n.tr("Auto"), group: "auto" }];
        for (let i = 0; i < list.length; i++) {
            const m = list[i];
            const g = String(m.group || "");
            if (index[g] === undefined) {
                index[g] = groups.length;
                groups.push({ title: names[g] !== undefined ? names[g] : "", rows: [] });
            }
            const name = String(m.name || m.id || "");
            groups[index[g]].rows.push({
                id: String(m.id || ""),
                name: name,
                note: String(m.note || (g === "auto" ? I18n.tr("Picks a model for each question") : "")),
                provider: g === "auto" ? "" : String(m.provider || ""),
                vision: m.vision === true,
                tools: m.tools === true,
                local: m.local === true,
                oni: g === "auto",
                letter: name.charAt(0).toUpperCase(),
                tint: tints[(name.charCodeAt(0) || 0) % tints.length],
                chosen: String(m.id || "") === oni.model
            });
        }
        return groups;
    }
    readonly property var modelNow: {
        for (let g = 0; g < oni.modelGroups.length; g++)
            for (let r = 0; r < oni.modelGroups[g].rows.length; r++)
                if (oni.modelGroups[g].rows[r].id === oni.model) return oni.modelGroups[g].rows[r];
        return { id: "", name: I18n.tr("Auto"), oni: true, letter: "" };
    }

    // dictation into the composer or the follow-up field
    function listen(target) {
        if (oni.listening !== "") {
            oni.stopListening(true);
            return;
        }
        oni.listening = target;
        oni.listenSeen = false;
        Bus.call("oni.voice.start", {}, (ok, value, error) => {
            if (!ok) {
                oni.listening = "";
                oni.say(String(error || I18n.tr("Could not start voice capture.")));
            }
        });
    }
    function stopListening(transcribe) {
        if (oni.listening === "") return;
        if (transcribe) {
            Bus.call("oni.voice.stop", {});
        } else {
            Bus.call("oni.voice.cancel", {});
            oni.listening = "";
        }
    }
    BusTopic {
        id: dictation
        topic: "dictation"
        active: oni.listening !== ""
        onUpdated: {
            const f = dictation.data || {};
            if (f.state === "recording") oni.listenSeen = true;
            if (!oni.listenSeen) return;
            if (f.text) {
                oni.heard(oni.listening, String(f.text));
                oni.listening = "";
            } else if (f.state === "idle" || f.error) {
                if (f.error) oni.say(String(f.error));
                oni.listening = "";
            }
        }
    }

    // window size and tone, remembered across windows and sessions
    function remember(w, h) {
        oni.winWidth = w;
        oni.winHeight = h;
        rememberLater.restart();
    }
    function rememberTone(t) {
        oni.tone = t;
        rememberLater.restart();
    }
    Timer {
        id: rememberLater
        interval: 150
        onTriggered: ShellSettings.patch("oniHelperView", { width: Math.round(oni.winWidth), height: Math.round(oni.winHeight), tone: oni.tone })
    }
    Component.onCompleted: {
        const v = ShellSettings.get("oniHelperView", null);
        if (v && typeof v === "object") {
            oni.winWidth = Number(v.width || 0);
            oni.winHeight = Number(v.height || 0);
            if (v.tone) oni.tone = String(v.tone);
        }
    }

    BusTopic {
        id: topic
        topic: "oni_helper"
        onUpdated: oni.take(topic.data)
    }

    // the compositor cannot say where the pointer is: the first output the
    // pointer enters tells it
    OniPointerProbe {
        id: probe
        onFinished: (screen, x, y) => {
            // the daemon re-anchors and publishes again; with nothing found
            // the surface opens on the focused output
            if (screen)
                oni.call("pointer", { output: screen.name, x: Math.round(x), y: Math.round(y) });
            else
                oni.probing = false;
        }
    }

    LazyLoader {
        id: host
        active: oni.up && !oni.probing
        HelperHost {
            helper: oni
            onFinished: {
                oni.doneSeq = oni.seq;
                oni.up = false;
                oni.forgetImage();
            }
        }
    }
}
