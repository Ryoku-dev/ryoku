import QtQuick
import QtQuick.Window
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../schema/oni-helper.js" as Schema

Item {
    id: root

    required property var hub
    property var prefs: null
    property var connected: ({})
    property var browsers: []
    property string selectedId: ""
    property string job: ""
    property string notice: ""
    property string failure: ""
    property bool missing: false
    property bool loaded: false
    property string pendingRow: ""
    // Which switch is moving and which way, while its job runs.
    property var switchJob: null
    onJobChanged: if (!job) switchJob = null
    readonly property var browser: browsers.find(b => b.id === selectedId) || browsers[0] || null
    readonly property bool active: !!prefs && prefs.enabled && prefs.browser
    readonly property bool live: active && !!browser && browser.registered && connected[browser.id] === true
    readonly property bool gecko: !!browser && browser.family === "firefox"
    readonly property bool busy: job !== ""
    readonly property bool canInstall: !!browser && browser.automatic && !browser.installed && !live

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
            root.connected = data && data.connected || {};
            root.loaded = true;
            root.job = "";
        }, { timeout: 4000 });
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
                return;
            }
            if (data && Array.isArray(data.browsers)) {
                root.browsers = data.browsers;
                root.notice = data.message || "";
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
        }, { timeout: 15000 });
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
                + I18n.tr("Restart the browser to finish disconnecting. You can remove the extension in the browser."),
            actionText: I18n.tr("Disconnect")
        }, () => root.run("remove", ["oni-helper", "browser", "remove", b.id]));
    }

    function guidance(b) {
        if (root.live)
            return I18n.tr("Connected to %1. Select text on a web page to see actions.").arg(b.name);
        if (!b.available && !b.registered)
            return I18n.tr("%1 was not detected. You can still copy the path.").arg(b.name);
        if (!b.registered && b.installed && !b.pending)
            return I18n.tr("The Ryoku extension is installed. Connect it to Oni and reload it.");
        if (b.pending)
            return I18n.tr("Restart Chromium and approve the Ryoku extension.");
        if (root.canInstall)
            return I18n.tr("Install the signed Ryoku extension for this account. Chromium will ask you to approve it.");
        if (b.installed)
            return root.active ? I18n.tr("Reload the Ryoku extension or restart %1 to connect.").arg(b.name)
                               : I18n.tr("Turn on Oni and browser selections to show actions.");
        if (root.gecko)
            return I18n.tr("Choose Load Temporary Add-on and select manifest.json. Repeat after each restart.");
        return I18n.tr("Turn on Developer mode, choose Load unpacked and select the copied folder.");
    }

    readonly property var schema: {
        var rows = [];
        if (root.loaded && !root.browsers.length) {
            rows.push({ id: "oni-get", section: "helper", label: "Install or update Oni Helper",
                detail: "Install the desktop service and both browser extensions for this account.",
                control: "action", actionText: "Install guide",
                command: ["xdg-open", "https://github.com/Ryoku-dev/oni-helper#install-on-ryoku"] });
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
                    return root.switchJob && root.switchJob.selections
                        ? Object.assign({}, row, { detail: I18n.tr("Saving…") })
                        : row;
                case "oni-model":
                    return Object.assign({}, row, { detail: root.prefs.configured
                        ? (root.prefs.harness === "pi" ? "Pi" : root.prefs.harness.toUpperCase()) + " · " + root.prefs.model
                        : I18n.tr("Choose a default model in Ryoni. Pi is recommended.") });
                case "oni-browser":
                    return Object.assign({}, row, { detail: root.gecko
                        ? I18n.tr("Firefox, Zen and LibreWolf share a connection. Load the add-on in each browser.")
                        : I18n.tr("Setup applies to the selected browser for this account.") });
                case "oni-install":
                    return Object.assign({}, row, { label: root.live ? I18n.tr("Connected")
                        : b.registered && !root.canInstall ? I18n.tr("Browser connection") : row.label, detail: root.guidance(b) });
                case "oni-path":
                    return Object.assign({}, row, { label: root.gecko ? "Extension manifest" : row.label, detail: b.path });
                case "oni-open":
                    return Object.assign({}, row, { detail: b.page });
                }
                return row;
            });
        }
        return { title: Schema.title, lead: Schema.lead, sections: Schema.sections, related: Schema.related, rows: rows };
    }

    Component.onCompleted: refresh()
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
            readonly property bool registered: !!root.browser && root.browser.registered && !root.canInstall
            enabled: !root.busy && !!root.browser && (registered || root.browser.available)
            text: registered ? I18n.tr("Disconnect") : root.browser && root.browser.installed
                ? I18n.tr("Connect") : root.canInstall ? I18n.tr("Install") : I18n.tr("Set up…")
            kind: registered ? "quiet" : "gold"
            glyph: registered ? "" : "add"
            onClicked: root.install()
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
