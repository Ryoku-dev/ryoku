pragma Singleton
pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io

// the GUI's one link to the machine: `ryoku-tui bridge`, a long-lived JSON-lines process
// (installation/tui/bridge.go). It holds the facts the bridge reports, the reader's answers,
// and the state of a running install. Requests carry ids; replies call their callback as
// cb(ok, result, error). Events (step, log, done, failed) carry no id
Singleton {
    id: root

    // ───────────── the bridge ─────────────

    // SHINKIGEN_BRIDGE names the ryoku-tui executable (split on spaces, so a wrapper with
    // arguments works); "bridge" is appended
    readonly property var bridgeCommand: {
        const named = String(Quickshell.env("SHINKIGEN_BRIDGE") || "ryoku-tui").trim();
        const words = named.split(/\s+/).filter(w => w.length > 0);
        return (words.length > 0 ? words : ["ryoku-tui"]).concat(["bridge"]);
    }
    property bool bridgeUp: false
    property string bridgeError: ""
    // the bridge stopped and its restarts ran out: the frame hands over to the text installer
    property bool bridgeDead: false

    // ───────────── facts and answers ─────────────

    property var facts: null
    readonly property bool universal: root.facts?.universal === true
    readonly property bool nixos: root.facts?.variant === "nixos"
    // a shared boot partition holds another system's loader, so only a whole disk signs
    readonly property bool signsBoot: ["plain", "cachyos"].indexOf(root.facts?.variant) >= 0
        && root.answers.strategy === "whole"
    property bool selecting: false
    property string targetError: ""
    signal targetChangedByUser()
    property bool ready: false
    property string factsError: ""
    readonly property bool dryRun: root.facts ? root.facts.dryRun === true : false
    readonly property bool online: root.facts ? root.facts.online === true : false
    // answers this image cannot change (the NixOS offline image's prebuilt setup)
    readonly property var fixed: root.facts?.fixed || ({})

    // see the contract's install.answers; seeded from the facts' defaults when they arrive,
    // over the answers a relaunch restored. Replace it whole (set/setComponent do) so every
    // binding on answers.<key> follows
    property var answers: ({})
    // Keep the second entries only in memory. Unloading a page must never
    // turn an incomplete or mismatched pair into confirmed credentials.
    property string passwordAgain: ""
    property string rootAgain: ""
    property string passphraseAgain: ""
    readonly property bool secretsMatch: root.passwordAgain === String(root.answers.password || "")
        && (root.answers.rootMode !== "password" || root.rootAgain === String(root.answers.rootPassword || ""))
        && (!root.answers.encrypt || root.passphraseAgain === String(root.answers.luksPassphrase || ""))
    // the page the GUI was on when it last wrote its answers (the keyboard relaunch path),
    // or -1
    property int restoredPage: -1

    // ───────────── the install ─────────────

    readonly property var stepIds: ["partition", "filesystems", "mount", "pacstrap", "configure", "bootloader"]
    property string phase: "idle"           // idle | running | done | failed
    property int stepIndex: -1
    property int stepCount: 6
    property string stepId: ""
    // 0..1: the steps done plus a creep inside the current one that never reaches the next
    property real progress: 0
    property var logTail: []
    property string lastLine: ""
    property string error: ""
    property string errorStage: ""
    // the real cause of a failure (the backend's last ERROR line, failed.reason)
    property string reason: ""
    // the install log: from done/failed, or from the facts when another process runs the install
    property string logPath: ""
    // what the install did for Secure Boot: "enrolled" (the firmware took this
    // machine's keys), "signed" (it kept its factory keys) or ""
    property string secureBootResult: ""
    // Restart on the last page opens the firmware settings instead
    property bool restartToFirmware: false
    // cancel() was asked before the failed event arrived
    property bool cancelled: false
    // another process holds the install lock (facts.installRunning): this GUI only watches
    readonly property bool installRunning: root.facts ? root.facts.installRunning === true : false

    // every bridge event as it arrives (step, log, done, failed, verify, ...), for pages that
    // follow events the Installer does not keep (Check reads `verify`)
    signal bridgeEvent(var e)

    readonly property string answersPath: (Quickshell.env("XDG_RUNTIME_DIR") || "/tmp") + "/shinkigen-answers.json"

    // ───────────── public API ─────────────

    function set(key, value) {
        if (key in root.fixed)
            return;
        const next = Object.assign({}, root.answers);
        next[key] = value;
        root.answers = next;
        root._persistSoon();
    }

    function setComponent(id, on) {
        const next = Object.assign({}, root.answers);
        const components = Object.assign({}, next.components || {});
        components[id] = on === true;
        next.components = components;
        root.answers = next;
        root._persistSoon();
    }

    // send one request; cb(ok, result, error) runs once with the reply
    function call(op, args, cb) {
        const id = ++root._nextId;
        const request = Object.assign({}, args || {});
        request.id = id;
        request.op = String(op);
        if (typeof cb === "function")
            root._pending[id] = cb;
        root._send(JSON.stringify(request));
        return id;
    }

    // cb(ok, networks, error); networks [{ssid, signal, secure, connected}]
    function scanWifi(cb) {
        root.call("wifi.scan", {}, (ok, result, error) => {
            if (typeof cb === "function")
                cb(ok, ok && Array.isArray(result) ? result : [], error);
        });
    }

    // cb(ok, error); a success re-reads the facts so `online` follows
    function connectWifi(ssid, pass, cb) {
        root.call("wifi.connect", { ssid: String(ssid || ""), password: String(pass || "") }, (ok, result, error) => {
            if (ok)
                root.refreshFacts();
            if (typeof cb === "function")
                cb(ok, error);
        });
    }

    property int _keyboardRequest: 0
    property string pendingKeyboard: ""
    property string keyboardError: ""

    function setKeyboard(id) {
        if (!id)
            return;
        const request = ++root._keyboardRequest;
        root.pendingKeyboard = String(id);
        root.keyboardError = "";
        root.call("keyboard.set", { keymap: String(id) }, (ok, result, error) => {
            if (request !== root._keyboardRequest)
                return;
            if (ok)
                root.set("keymap", String(id));
            else
                root.keyboardError = error || T.tr("Could not apply the keyboard layout.");
            root.pendingKeyboard = "";
        });
    }

    // the answer, the GUI's own words (T) and the backend's language, in one move
    function setLang(id) {
        if (!id)
            return;
        root.set("lang", String(id));
        T.use(String(id));
        // the facts carry the backend's words (choice labels, details): read them again
        root.call("lang.set", { lang: String(id) }, (ok, result, error) => {
            if (ok)
                root.refreshFacts();
            else
                console.warn("shinkigen: lang.set:", error);
        });
    }

    function factsArgs() {
        return root.answers.target ? { target: root.answers.target } : {};
    }

    function refreshFacts() {
        if (root.selecting)
            return;
        const request = root.factsArgs();
        root.call("facts", request, (ok, result, error) => {
            if (ok && result && !root.selecting && request.target === root.answers.target)
                root._takeFacts(result);
        });
    }

    function chooseTarget(id) {
        if (!root.ready || !root.universal || root.selecting || root.phase === "running" || !id)
            return;
        root.targetError = "";
        if (id === root.answers.target && id === root.facts.target)
            return;
        root.selecting = true;
        root.call("facts", { target: id, keymap: root.answers.keymap }, (ok, result, error) => {
            if (!ok || result?.target !== id) {
                root.targetError = error || T.tr("Could not load the chosen system.");
            } else {
                // The disk plan and erase consent belong to one target only.
                const previous = root.answers;
                root.passwordAgain = "";
                root.rootAgain = "";
                root.passphraseAgain = "";
                root.answers = { target: id, lang: previous.lang, keymap: previous.keymap,
                    locale: previous.locale, timezone: previous.timezone, verify: previous.verify };
                root._takeFacts(result);
                root.targetChangedByUser();
                root._persistSoon();
            }
            root.selecting = false;
        });
    }

    function install() {
        if (!root.ready || root.phase === "running" || root.selecting || !root.secretsMatch
            || root.keyboardError || root.pendingKeyboard || (root.nixos && root.answers.confirmDisk !== root.answers.disk))
            return false;
        root.phase = "running";
        root.error = "";
        root.errorStage = "";
        root.reason = "";
        root.cancelled = false;
        root.stepIndex = -1;
        root.stepId = "";
        root.progress = 0;
        root._logBuffer = [];
        root.logTail = [];
        root.lastLine = "";
        root._stepStarted = Date.now();
        const plan = Object.assign({}, root.answers);
        if (root.nixos) {
            delete plan.layout;
            delete plan.fileManager;
            delete plan.people;
        }
        root.call("install", { answers: plan }, (ok, result, error) => {
            if (!ok)
                root._fail(error || "The installer could not start", "", "");
        });
        return true;
    }

    // stop a running install; the bridge answers with a failed event
    function cancel() {
        if (root.phase !== "running")
            return;
        root.cancelled = true;
        root.call("cancel", {}, null);
    }

    function power(action) {
        root.call("power", { action: action === "poweroff" || action === "firmware" ? action : "reboot" }, null);
    }

    // the host calls this on every page change, so a relaunch comes back to the same page
    function rememberPage(index) {
        root._page = index;
        root._persistSoon();
    }

    // ───────────── internals ─────────────

    property int _nextId: 0
    property var _pending: ({})
    property var _queue: []
    property var _logBuffer: []
    property real _stepStarted: 0
    property int _page: -1
    property int _restarts: 0
    property int _factsTries: 0

    // how long each step usually takes, in seconds; the creep inside a step follows it
    readonly property var _expected: ({
        partition: 8, filesystems: 10, mount: 4, pacstrap: 420, configure: 150, bootloader: 40
    })

    function _send(line) {
        if (bridge.running && root.bridgeUp)
            bridge.write(line + "\n");
        else
            root._queue.push(line);
    }

    function _flush() {
        const waiting = root._queue;
        root._queue = [];
        for (const line of waiting)
            bridge.write(line + "\n");
    }

    function _handle(line) {
        const text = String(line).trim();
        if (text.length === 0)
            return;
        let message;
        try {
            message = JSON.parse(text);
        } catch (e) {
            console.warn("shinkigen: bridge said something that is not JSON:", text.slice(0, 200));
            return;
        }
        if (!message || typeof message !== "object")
            return;
        if (typeof message.event === "string") {
            root._event(message);
            return;
        }
        const cb = root._pending[message.id];
        if (cb === undefined)
            return;
        delete root._pending[message.id];
        try {
            cb(message.ok === true, message.result, message.error ? String(message.error) : "");
        } catch (e) {
            console.warn("shinkigen: reply handler for", message.id, "threw:", e);
        }
    }

    function _event(e) {
        root.bridgeEvent(e);
        switch (e.event) {
        case "step": {
            const index = typeof e.index === "number" ? e.index : root.stepIds.indexOf(String(e.id));
            if (typeof e.count === "number" && e.count > 0)
                root.stepCount = e.count;
            root.stepIndex = Math.max(root.stepIndex, index);
            root.stepId = String(e.id || root.stepIds[index] || "");
            root._stepStarted = Date.now();
            root.progress = Math.max(root.progress, root.stepIndex / root.stepCount);
            break;
        }
        case "log":
            if (typeof e.line === "string" && e.line.trim().length > 0)
                root._logBuffer.push(e.line);
            break;
        case "done":
            root._flushLog();
            if (typeof e.logPath === "string" && e.logPath.length > 0)
                root.logPath = e.logPath;
            root.secureBootResult = typeof e.secureBoot === "string" ? e.secureBoot : "";
            root.stepIndex = root.stepCount;
            root.progress = 1;
            root.phase = "done";
            break;
        case "failed":
            root._flushLog();
            if (typeof e.logPath === "string" && e.logPath.length > 0)
                root.logPath = e.logPath;
            root._fail(String(e.error || "The install stopped"), String(e.stage || root.stepId),
                typeof e.reason === "string" ? e.reason : "");
            break;
        default:
            break;
        }
    }

    function _fail(message, stage, reason) {
        root.error = message;
        root.errorStage = stage;
        root.reason = reason || "";
        if (root.nixos)
            root.set("confirmDisk", "");
        root.phase = "failed";
    }

    function _flushLog() {
        if (root._logBuffer.length === 0)
            return;
        const merged = root.logTail.concat(root._logBuffer);
        root._logBuffer = [];
        root.logTail = merged.length > 200 ? merged.slice(merged.length - 200) : merged;
        root.lastLine = root.logTail.length > 0 ? root.logTail[root.logTail.length - 1] : "";
    }

    function _creep() {
        if (root.stepIndex < 0 || root.stepCount <= 0)
            return;
        const id = root.stepIds[root.stepIndex] || root.stepId;
        const expected = Math.max(1, root._expected[id] || 30);
        const elapsed = Math.max(0, (Date.now() - root._stepStarted) / 1000);
        // approaches 92 % of the step and never passes it
        const inside = 0.92 * (1 - Math.exp(-elapsed / (expected * 0.6)));
        const value = Math.min(0.999, (root.stepIndex + inside) / root.stepCount);
        if (value > root.progress)
            root.progress = value;
    }

    // the facts' defaults under what is already chosen; an answer that no longer fits the
    // machine (a disk that went away) falls back to the default
    function _withDefaults(current, f) {
        const a = Object.assign({}, current || {});
        const has = k => a[k] !== undefined && a[k] !== null && a[k] !== "";
        const firstDefault = list => {
            const items = Array.isArray(list) ? list : [];
            const chosen = items.find(c => c && c.default === true) || items[0];
            return chosen ? String(chosen.id) : "";
        };
        const disks = Array.isArray(f.disks) ? f.disks : [];

        if (!has("lang"))
            a.lang = T.lang || "en";
        if (!has("keymap"))
            a.keymap = "us";
        if (!has("locale")) {
            const locales = Array.isArray(f.locales) ? f.locales : [];
            const lang = String(a.lang || "en").replace("-", "_");
            const match = locales.find(l => String(l.id).startsWith(lang + "_") || String(l.id).startsWith(lang + "."))
                || locales.find(l => l.id === "en_US.UTF-8") || locales[0];
            a.locale = match ? String(match.id) : "en_US.UTF-8";
        }
        if (!has("timezone"))
            a.timezone = String(f.timezoneGuess || "UTC");
        if (!has("disk") || !disks.some(d => d.dev === a.disk)) {
            // The bridge's guess: an internal disk that fits, never a USB or
            // removable one (a UAS enclosure reports removable false).
            a.disk = f.universal ? "" : String(f.diskGuess || "");
            delete a.confirmDisk;
            delete a.layout;
            a.strategy = "whole";
            a.wipeConfirmed = false;
        }
        if (!has("strategy"))
            a.strategy = "whole";
        if (a.wipeConfirmed !== true)
            a.wipeConfirmed = false;
        if (typeof a.encrypt !== "boolean")
            a.encrypt = false;
        if (typeof a.secureBoot !== "boolean")
            a.secureBoot = false;
        if (typeof a.luksPassphrase !== "string")
            a.luksPassphrase = "";

        const choices = f.choices || {};
        if (!has("compositor"))
            a.compositor = firstDefault(choices["compositor"]);
        if (!has("browser"))
            a.browser = firstDefault(choices["browser"]);
        if (!has("loginShell"))
            a.loginShell = firstDefault(choices["login-shell"]);
        if (!has("fileManager"))
            a.fileManager = firstDefault(choices["file-manager"]);

        const components = Object.assign({}, a.components || {});
        for (const c of (Array.isArray(f.components) ? f.components : [])) {
            if (!c || !c.id)
                continue;
            if (c.locked === true || c.available === false || typeof components[c.id] !== "boolean")
                components[c.id] = c.available === false ? false : c.default === true;
        }
        a.components = components;

        if (typeof a.gaming !== "boolean")
            a.gaming = false;
        if (typeof a.gpu !== "string")
            a.gpu = "";
        if (!has("profile"))
            a.profile = String(f.profileGuess || "");
        for (const k of ["fullName", "username", "password"])
            if (typeof a[k] !== "string")
                a[k] = "";
        // root stays locked unless the reader gives it a password
        if (a.rootMode !== "password")
            a.rootMode = "locked";
        if (typeof a.rootPassword !== "string")
            a.rootPassword = "";
        // the other people besides the main account: [{username, fullName, role, password}]
        if (!Array.isArray(a.people))
            a.people = [];
        // `layout` stays absent until the reader changes it: absent means the bridge's defaults
        if (a.layout !== undefined && (a.layout === null || typeof a.layout !== "object"))
            delete a.layout;
        if (!has("hostname"))
            a.hostname = String(f.hostnameGuess || "ryoku");
        return Object.assign(a, f.fixed || {});
    }

    function _loadFacts() {
        root.call("facts", root.factsArgs(), (ok, result, error) => {
            if (ok && result) {
                root._takeFacts(result);
                root.factsError = "";
                root.ready = true;
                return;
            }
            root.factsError = error || "The installer could not read this machine";
            if (root._factsTries++ < 4)
                factsRetry.restart();
        });
    }

    function _takeFacts(result) {
        root.facts = result;
        root.answers = root._withDefaults(root.answers, result);
        // the running install's log, when this GUI only watches it
        if (result.installRunning === true && root.logPath.length === 0) {
            const path = result.logPath || result.installLogPath || "";
            if (typeof path === "string")
                root.logPath = path;
        }
    }

    function _persistSoon() {
        persistTimer.restart();
    }

    // secrets never reach the file: passwords, the passphrase, the erase consent, and every
    // other person's password
    function _persist() {
        const kept = Object.assign({}, root.answers);
        delete kept.password;
        delete kept.luksPassphrase;
        delete kept.wipeConfirmed;
        delete kept.confirmDisk;
        delete kept.rootPassword;
        if (Array.isArray(kept.people))
            kept.people = kept.people.map(p => {
                const person = Object.assign({}, p || {});
                delete person.password;
                return person;
            });
        answersFile.setText(JSON.stringify({ answers: kept, page: root._page }) + "\n");
    }

    function _restore() {
        let saved = null;
        try {
            const text = answersFile.text();
            saved = text ? JSON.parse(text) : null;
        } catch (e) {
            saved = null;
        }
        if (!saved || typeof saved !== "object")
            return;
        const restored = saved.answers && typeof saved.answers === "object" ? saved.answers : {};
        root.answers = Object.assign({}, restored);
        root.restoredPage = typeof saved.page === "number" ? saved.page : -1;
        root._page = root.restoredPage;
        if (restored.lang)
            T.use(String(restored.lang));
    }

    Component.onCompleted: {
        root._restore();
        root._startBridge();
    }

    function _startBridge() {
        root._factsTries = 0;
        bridge.running = true;
        // Each new process needs both the language and the selected target.
        if (root.answers.lang && root.answers.lang !== "en")
            root.call("lang.set", { lang: String(root.answers.lang) }, null);
        root._loadFacts();
    }

    Process {
        id: bridge
        command: root.bridgeCommand
        stdinEnabled: true
        onStarted: {
            root.bridgeUp = true;
            root.bridgeError = "";
            root._flush();
        }
        stdout: SplitParser {
            onRead: data => root._handle(data)
        }
        stderr: SplitParser {
            onRead: data => console.info("[bridge]", data)
        }
        onExited: (code, status) => {
            root.bridgeUp = false;
            root.ready = false;
            root._queue = [];
            const waiting = root._pending;
            root._pending = {};
            for (const id in waiting) {
                try {
                    waiting[id](false, null, "The installer bridge stopped");
                } catch (e) {}
            }
            factsRetry.stop();
            if (root.phase === "running")
                root._fail("The installer stopped unexpectedly", root.stepId, "");
            if (root._restarts >= 5) {
                root.bridgeError = "The installer bridge keeps stopping (exit " + code + ")";
                root.bridgeDead = true;
                return;
            }
            root._restarts++;
            restartTimer.interval = 400 * root._restarts;
            restartTimer.restart();
        }
    }

    Timer {
        id: restartTimer
        onTriggered: root._startBridge()
    }

    Timer {
        id: factsRetry
        interval: 1500
        onTriggered: root._loadFacts()
    }

    // the log reaches the screen four times a second, however fast the backend talks
    Timer {
        interval: 250
        repeat: true
        running: root.phase === "running"
        onTriggered: {
            root._flushLog();
            if (root.phase === "running")
                root._creep();
        }
    }

    Timer {
        id: persistTimer
        interval: 300
        onTriggered: root._persist()
    }

    FileView {
        id: answersFile
        path: root.answersPath
        blockLoading: true
        printErrors: false
        atomicWrites: true
    }
}
