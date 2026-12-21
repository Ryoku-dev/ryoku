import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../schema/oni-helper.js" as Schema
import "oni-helper-guidance.js" as Guidance

Item {
    id: root

    required property var hub
    property var prefs: null
    property var states: ({})
    property string modelWhy: ""
    property var browsers: []
    property string selectedId: ""
    property string job: ""
    property string notice: ""
    property string failure: ""
    property bool missing: false
    property bool loaded: false
    property string pendingRow: ""
    // The voice this desktop reads answers with. A cloud voice takes the answer's
    // text to its own service, so the row names it like the helper's own line does.
    readonly property string readVoice: String(Changes.value({ store: "dictation", key: "tts" }) || "")
    // Which switch is moving and which way, while its job runs.
    property var switchJob: null
    onJobChanged: if (!job) switchJob = null
    readonly property var browser: browsers.find(b => b.id === selectedId) || browsers[0] || null
    readonly property bool active: !!prefs && prefs.enabled && prefs.browser
    readonly property string browserState: !browser || !browser.registered ? "" : !active ? "helper-off" : states[browser.id] || ""
    readonly property bool live: browserState === "ready"
    readonly property bool gecko: !!browser && browser.family === "firefox"
    readonly property bool busy: job !== ""
    readonly property bool sandboxed: !!browser && browser.reason !== ""
    readonly property bool canInstall: !!browser && browser.automatic && !browser.installed && !live && !root.unread
    // The plaque and the sentence under it are both picked from this one answer.
    readonly property string control: browser ? Guidance.browserControl(browser, root.live) : ""
    // A state the helper could not read is not a clean one: the row keeps its action
    // and says what may remain instead of "Oni reads nothing more".
    readonly property bool unread: !!browser && browser.unknown === true

    function focusRow(id) {
        if (!root.loaded || !page.layout.length)
            root.pendingRow = id;
        else
            page.focusRow(id);
    }

    function selectBrowser(index) {
        if (root.busy || !root.browsers[index])
            return;
        root.selectedId = root.browsers[index].id;
        root.failure = root.notice = "";
    }

    function parse(text) {
        try { return JSON.parse(text); } catch (_) { return null; }
    }

    // A list is a read, even when the selected browser has never been set up.
    function refresh() {
        if (root.busy)
            return;
        root.job = "list";
        Changes.run(["oni-helper", "browser", "list"], function(ok, out, err, code) {
            var data = root.parse(out);
            root.missing = !ok && (code === -1 || /Usage: oni-helper/.test(err));
            root.browsers = ok && data && Array.isArray(data.browsers) ? data.browsers : [];
            if (!root.browsers.length) {
                root.prefs = null;
                root.loaded = true;
                root.job = "";
                root.failure = root.missing ? "" : err.trim() || I18n.tr("Reinstall Oni Helper to add its browser files.");
                return;
            }
            root.selectedId = root.browser.id;
            root.readState();
        }, { timeout: 6000 });
    }

    function readState() {
        Changes.run(["oni-helper", "browser", "status"], function(ok, out) {
            var data = ok && root.parse(out);
            root.prefs = data && data.preferences || null;
            if (!root.prefs && root.job === "start")
                root.failure = I18n.tr("Oni Helper did not start. Check its service and try again.");
            root.states = data && data.states || {};
            root.modelWhy = "";
            if (root.prefs && root.prefs.enabled && root.prefs.harness === "ryoni" && root.prefs.provider === "ember") {
                Changes.run(["oni-helper", "status"], function(ok, out) {
                    var state = ok && root.parse(out);
                    root.modelWhy = state && state.ready ? "" : state && state.why || I18n.tr("Could not check Ryoku Ember. Try again.");
                }, { timeout: 7000 });
            }
            root.loaded = true;
            root.job = "";
        }, { timeout: 4000 });
    }

    // The root half of an install or a disconnect waits for a typed password, so
    // it is not killed on the read bound; if the call still fails, the browser's
    // own state is what the row gets to say.
    function privileged(action) {
        return action === "install" || action === "remove";
    }

    function run(action, argv, next) {
        if (root.busy)
            return;
        root.notice = root.failure = "";
        root.job = action;
        Changes.run(argv, function(ok, out, err) {
            var data = root.parse(out);
            if (!ok) {
                root.failure = (data && data.message) || err.trim() || I18n.tr("Could not finish this action. Try again.");
                root.job = "";
                if (root.privileged(action))
                    root.refresh();
                return;
            }
            if (data && Array.isArray(data.browsers)) {
                root.browsers = data.browsers;
                // Each row already carries the control the sentence ends with.
                root.notice = Guidance.plainNote(data.message || "");
            }
            if (next) {
                root.job = "";
                next();
            } else if (action === "copy") {
                root.notice = I18n.tr("Path copied");
                root.job = "";
            } else if (action === "start")
                started.restart();
            else
                root.readState();
        }, { timeout: root.privileged(action) ? 120000 : 15000 });
    }

    function changeSwitch(selections, on) {
        if (root.busy || !root.prefs || (selections && !root.prefs.enabled))
            return;
        root.switchJob = { selections: selections, on: on };
        var argv = selections ? ["oni-helper", "browser"] : ["oni-helper"];
        root.run("switch", argv.concat(on ? "enable" : "disable"));
    }

    function install() {
        var b = root.browser;
        if (!b || root.busy)
            return;
        var command = ["oni-helper", "browser", "install", b.id];
        if (!b.registered && !b.installed && !b.automatic && root.gecko && b.signed) {
            root.run("install", command, () => root.run("open", ["oni-helper", "browser", "open", b.id]));
            return;
        }
        if (!b.registered && !b.installed && !b.automatic) {
            root.hub.confirm({
                title: I18n.tr("Set up %1?").arg(b.name),
                text: (root.gecko ? I18n.tr("Oni will connect Firefox, Zen and LibreWolf and copy the manifest path.")
                                 : I18n.tr("Oni will connect %1 and copy the extension folder path.").arg(b.name))
                    + " " + root.guidance(b),
                actionText: I18n.tr("Copy path and open")
            }, () => root.run("install", command, () => {
                root.run("copy", ["wl-copy", "--", b.path], () => {
                    root.run("open", ["oni-helper", "browser", "open", b.id]);
                });
            }));
            return;
        }
        if (!b.registered || root.canInstall) {
            root.run("install", command);
            return;
        }
        root.hub.confirm({
            title: I18n.tr("Disconnect %1?").arg(b.name),
            text: (root.gecko ? I18n.tr("Firefox, Zen and LibreWolf share this connection.") + " " : "")
                + I18n.tr("Oni will stop receiving selections through this browser connection.")
                + " " + (b.system ? I18n.tr("Ryoku's system setup added the extension here, so Settings asks for an administrator's password to take it back.")
                    : I18n.tr("You can remove the extension in the browser.")),
            actionText: I18n.tr("Disconnect")
        }, () => root.run("remove", ["oni-helper", "browser", "remove", b.id]));
    }

    function guidance(b) {
        return Guidance.browserStep(b, root.browserState, text => I18n.tr(text));
    }

    readonly property var schema: {
        var rows = [];
        if (root.loaded && !root.browsers.length) {
            rows.push({ id: "oni-get", section: "helper", label: "Install or update Oni Helper",
                detail: "Install Oni Helper and connect the Ryoku browser extension from Ryoni.",
                control: "action", actionText: "Set up in Ryoni",
                command: ["ryoku-ryoni", "--oni-helper-settings"] });
        } else if (root.loaded && !root.prefs) {
            rows.push({ id: "oni-start", section: "helper", label: "Start Oni Helper",
                detail: "The service is stopped. Start it now and at sign-in.", control: "custom", activatable: true });
        } else if (root.prefs && root.browser) {
            var b = root.browser;
            rows = Schema.rows.map(function(row) {
                switch (row.id) {
                case "oni-enabled":
                    return root.switchJob && !root.switchJob.selections
                        ? Object.assign({}, row, { detail: root.switchJob.on ? I18n.tr("Turning on…") : I18n.tr("Turning off…") })
                        : row;
                case "oni-selections":
                    return Object.assign({}, row, { detail: root.switchJob && root.switchJob.selections
                        ? I18n.tr("Saving…") : Schema.selectionsDetail(root.readVoice) });
                case "oni-model":
                    return Object.assign({}, row, { detail: Guidance.modelName(root.prefs, text => I18n.tr(text))
                        + (root.modelWhy ? " · " + root.modelWhy : "") });
                case "oni-browser":
                    return Object.assign({}, row, { detail: root.gecko
                        ? I18n.tr("Firefox, Zen and LibreWolf share a connection. Load the add-on in each browser.")
                        : I18n.tr("Setup applies to the selected browser for this account.") });
                case "oni-install":
                    return Object.assign({}, row, { label: root.live ? I18n.tr("Ready")
                        : b.registered && !root.canInstall ? I18n.tr("Browser connection") : row.label,
                        detail: root.unread ? Guidance.unreadNote(b, text => I18n.tr(text)) : root.guidance(b) });
                case "oni-path":
                    return root.live || root.sandboxed ? null : Object.assign({}, row, { label: root.gecko
                        ? b.signed ? "Signed extension" : "Extension manifest" : row.label, detail: b.path });
                case "oni-open":
                    return root.live || root.sandboxed ? null : Object.assign({}, row, { detail: root.gecko && b.signed
                        ? b.installed ? "about:addons" : I18n.tr("Open Ryoku in %1 and choose Add.").arg(b.name) : b.page });
                }
                return row;
            }).filter(Boolean);
        }
        return { title: Schema.title, lead: Schema.lead, sections: Schema.sections, related: Schema.related, rows: rows };
    }

    Component.onCompleted: {
        Changes.ensureStore("dictation", Qt.resolvedUrl("../components/voice-typing/DictationStore.qml"));
        refresh();
    }
    onWindowActiveChanged: if (windowActive) revisited()
    readonly property bool windowActive: Window.active
    function revisited() {
        if (root.loaded && !root.busy) {
            root.notice = root.failure = "";
            root.refresh();
        }
    }
    Timer {
        id: started
        interval: 600
        onTriggered: root.readState()
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "oni-helper"
        schema: root.schema
        stateLine: !root.loaded ? I18n.tr("Checking Oni Helper…")
            : root.missing ? I18n.tr("Oni Helper needs to be installed or updated.")
            : root.prefs ? (root.prefs.enabled ? I18n.tr("On") : I18n.tr("Off")) : ""
        controls: ({
            "oni-start": startButton, "oni-enabled": masterSwitch, "oni-selections": browserSwitch,
            "oni-browser": browserPicker, "oni-install": installButton, "oni-path": copyButton, "oni-open": openButton
        })
        footers: root.failure || root.notice ? (root.prefs ? { extension: result } : { helper: result }) : ({})
        onLayoutChanged: {
            if (root.pendingRow && page.layout.length) {
                page.focusRow(root.pendingRow);
                root.pendingRow = "";
            }
        }
    }

    Component {
        id: result
        Label {
            text: root.failure || root.notice
            ink: root.failure ? Lithic.jasper : Lithic.fg2
            typeRole: "body"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    // A row nobody could read. This asks Ryoku what the browser holds with the
    // person's own command, no password, and re-reads the list so the row gets the
    // control its real state has.
    function checkAgain() {
        var b = root.browser;
        if (!b || root.busy)
            return;
        root.notice = root.failure = "";
        root.job = "check";
        Changes.run(["ryoku", "browser", "status", b.id], function (ok, out) {
            var data = ok ? root.parse(out) : null;
            root.job = "";
            root.notice = Guidance.checkedNote(b, data, text => I18n.tr(text));
            root.refresh();
        }, { timeout: 15000 });
    }

    component HelperSwitch: Toggle {
        id: control
        property bool selections: false
        readonly property bool saved: !!root.prefs && (selections ? root.prefs.browser : root.prefs.enabled)
        enabled: !root.busy && !!root.prefs && (!selections || root.prefs.enabled)
        Accessible.name: selections ? I18n.tr("Show on browser selections") : I18n.tr("Enable Oni Helper")
        Binding { target: control; property: "checked"; value: control.saved; when: !root.busy }
        function activate() { root.changeSwitch(selections, !saved); }
        onToggled: root.changeSwitch(selections, checked)
    }
    Component { id: masterSwitch; HelperSwitch {} }
    Component { id: browserSwitch; HelperSwitch { selections: true } }

    Component {
        id: browserPicker
        // RowControl binds a custom control's value. Picker exposes a read-only label.
        Item {
            implicitWidth: picker.implicitWidth
            implicitHeight: picker.implicitHeight
            Picker {
                id: picker
                overlayParent: root.hub.overlayItem
                Accessible.name: I18n.tr("Browser")
                enabled: !root.busy
                options: root.browsers.map(b => b.name)
                Binding { target: picker; property: "currentIndex"; value: root.browsers.indexOf(root.browser) }
                onActivated: index => root.selectBrowser(index)
            }
        }
    }

    component Action: Plaque {
        enabled: !root.busy
        kind: "quiet"
        small: true
        function activate() { if (enabled) clicked(); }
    }

    Component {
        id: startButton
        Action {
            text: I18n.tr("Start")
            kind: "gold"
            onClicked: root.run("start", ["systemctl", "--user", "enable", "--now", "oni-helper.service"])
        }
    }
    Component {
        id: installButton
        Action {
            readonly property bool quiet: root.control === "disconnect"
            enabled: !root.busy && !!root.browser && !root.sandboxed
                && (root.control === "check" || quiet || root.browser.available)
            text: I18n.tr(Guidance.controlWords[root.control])
            kind: quiet ? "quiet" : "gold"
            glyph: quiet || root.control === "check" ? "" : "add"
            onClicked: root.control === "check" ? root.checkAgain() : root.install()
        }
    }
    Component {
        id: copyButton
        Action {
            glyph: "content_copy"
            text: I18n.tr("Copy path")
            onClicked: root.run("copy", ["wl-copy", "--", root.browser.path])
        }
    }
    Component {
        id: openButton
        Action {
            glyph: "open_in_new"
            text: I18n.tr("Open")
            enabled: !root.busy && !!root.browser && root.browser.available
            onClicked: root.run("open", ["oni-helper", "browser", "open", root.browser.id])
        }
    }
}
