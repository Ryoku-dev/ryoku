import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons
import "../../Singletons"
import "apps.js" as Apps

// the apps on this computer (`gpk apps`) and Ryoku's own (`ryoku apps list`), with the one
// removal or update that runs at a time. It lives in Changes so a removal keeps going, and is
// shown again, after the page is left. It has no settings of its own: showing an app in app
// search is the launcher's hidden list
Scope {
    id: store

    property var apps: []
    property bool appsLoaded: false
    property string appsError: ""
    // the gpk here is older than the one that lists apps, and the version it names ("" when it
    // named none)
    property bool gpkOld: false
    property string gpkHave: ""
    property var ryoku: []
    readonly property var optionalRyoku: Apps.optionalRyoku(ryoku)
    property bool ryokuLoaded: false
    property bool ryokuRefreshPending: false
    property string ryokuError: ""
    property string launcherWarning: ""
    readonly property alias job: appJob
    // a fresh read skips gpk's cache, after something was removed or updated
    property bool fresh: false

    // quitting waits a little for a removal or update to end
    readonly property bool unsettled: appJob.running || reconcileProc.running

    function read(key) {
        return undefined;
    }

    function write(key, value, done) {
        done(false, I18n.tr("Installed apps keeps no settings of its own."));
    }

    // gpk's version first: an older gpk takes `apps` for a search across every repository,
    // which is slow and lists no app
    function refresh() {
        if (!versionProc.running && !appsProc.running) {
            versionProc.started = false;
            versionProc.running = true;
        }
        if (ryokuProc.running)
            store.ryokuRefreshPending = true;
        else
            ryokuProc.running = true;
    }

    function readApps() {
        appsProc.command = store.fresh ? ["gpk", "apps", "--json", "--no-cache"] : ["gpk", "apps", "--json"];
        store.fresh = false;
        appsProc.running = true;
    }

    Process {
        id: versionProc
        property bool started: false
        command: ["gpk", "--version"]
        stdout: StdioCollector {
            id: versionOut
        }
        onStarted: versionProc.started = true
        onExited: (code, status) => {
            store.gpkOld = code === 0 && !Apps.gpkListsApps(versionOut.text);
            store.gpkHave = store.gpkOld ? Apps.gpkVersion(versionOut.text) : "";
            if (!store.gpkOld) {
                store.readApps();
                return;
            }
            store.apps = [];
            store.appsError = "";
            store.appsLoaded = true;
        }
        // gpk not there at all
        onRunningChanged: {
            if (!versionProc.running && !versionProc.started) {
                store.gpkOld = false;
                store.appsError = I18n.tr("The list of apps could not be read: gpk is missing. Update Ryoku, then try again.");
                store.appsLoaded = true;
            }
        }
    }

    function app(id) {
        return store.apps.find(a => a.id === id) || null;
    }

    function ryokuApp(id) {
        return store.optionalRyoku.find(a => a.id === id) || null;
    }

    function remove(id) {
        var a = store.app(id);
        var how = Apps.removeCommand(a);
        if (!how || how.kind !== "run")
            return false;
        return appJob.start(id, "remove", a.name, how.argv);
    }

    // The catalogue knows when an older desktop owns the system files.
    function changeRyoku(id, verb) {
        var a = store.ryokuApp(id);
        if (!a || store.unsettled)
            return false;
        return appJob.start("ryoku:" + id, verb, a.name, Apps.ryokuCommand(verb, id, a.checkout));
    }

    Component.onCompleted: Changes.registerStore("installed-apps", store)

    FileView {
        id: consent
        path: (Quickshell.env("XDG_STATE_HOME") || Quickshell.env("HOME") + "/.local/state") + "/ryoku/store/install-counts/enabled"
        preload: false
        blockLoading: true
        printErrors: false
    }

    RyokuUi.PackageJob {
        id: appJob
        property string installKey: ""
        // This runs before the package command starts, including on Retry.
        onRunningChanged: {
            if (!running)
                return;
            installKey = "";
            if (!target.startsWith("ryoku:") || ryokuProc.running || store.ryokuRefreshPending)
                return;
            const key = Apps.newInstallKey(store.ryokuApp(target.slice(6)), action);
            if (key) {
                consent.reload();
                if (consent.text() === "yes\n" && consent.loaded)
                    installKey = key;
            }
        }
        onFinished: (target, action, ok) => {
            if (ok && !appJob.cancelled && appJob.installKey) {
                ryokuProc.verifyInstalls[target.slice(6)] = appJob.installKey;
                if (ryokuProc.running)
                    store.ryokuRefreshPending = true;
            }
            appJob.installKey = "";
            store.fresh = true;
            const launchers = target === "ryoku:ryotunes" || target === "ryoku:ryoport";
            if (ok && target.startsWith("ryoku:") && (Apps.appliesChoice(action) || action === "update" && launchers)) {
                // The privileged helper cannot reach this account's launcher or user units.
                store.launcherWarning = "";
                reconcileProc.command = ["ryoku", "apps", Apps.appliesChoice(action) ? "apply" : "reconcile", target.slice(6)];
                reconcileProc.running = true;
                return;
            }
            store.refresh();
        }
    }

    Process {
        id: reconcileProc
        onExited: (code, status) => {
            if (code !== 0)
                store.launcherWarning = appJob.target;
        }
        onRunningChanged: {
            if (!running)
                Qt.callLater(store.refresh);
        }
    }

    Process {
        id: appsProc
        command: ["gpk", "apps", "--json"]
        stdout: StdioCollector {
            id: appsOut
        }
        stderr: StdioCollector {
            id: appsErr
        }
        onExited: (code, status) => {
            if (code !== 0) {
                // a gpk that does not know `apps` yet, whatever version it named
                if (/unknown (sub)?command|unknown option|flag provided but not defined/.test(appsErr.text)) {
                    store.gpkOld = true;
                    store.apps = [];
                    store.appsError = "";
                    store.appsLoaded = true;
                    return;
                }
                var said = appsErr.text.trim().split("\n").pop();
                store.appsError = I18n.tr("The list of apps could not be read.") + (said ? " " + I18n.tr("It said: %1").arg(said) : "");
                store.appsLoaded = true;
                return;
            }
            try {
                store.apps = Apps.parseApps(appsOut.text);
                store.appsError = "";
            } catch (e) {
                store.gpkOld = e.message === "old gpk";
                store.apps = [];
                store.appsError = store.gpkOld ? "" : I18n.tr("The list of apps could not be read. Update Ryoku, then try again.");
            }
            store.appsLoaded = true;
        }
    }

    Process {
        id: ryokuProc
        property var verifyInstalls: ({})
        command: ["ryoku", "apps", "list", "--json"]
        stdout: StdioCollector {
            id: ryokuOut
        }
        onExited: (code, status) => {
            if (store.ryokuRefreshPending) {
                store.ryokuRefreshPending = false;
                Qt.callLater(() => ryokuProc.running = true);
                return;
            }
            try {
                store.ryoku = code === 0 ? Apps.parseRyoku(ryokuOut.text) : [];
                store.ryokuError = code === 0 ? "" : I18n.tr("Ryoku's own apps could not be read.");
            } catch (e) {
                store.ryoku = [];
                store.ryokuError = I18n.tr("Ryoku's own apps could not be read.");
            }
            // A successful process can still leave the app absent. Use only
            // this fresh read and let the unprivileged helper recheck consent.
            const pending = ryokuProc.verifyInstalls;
            ryokuProc.verifyInstalls = {};
            for (const id of Object.keys(pending)) {
                const app = store.ryokuApp(id);
                if (app && app.installed)
                    Changes.run(["ryostore-content", "telemetry", "record", pending[id]], null, { timeout: 3000 });
            }
            store.ryokuLoaded = true;
        }
        onRunningChanged: {
            if (!ryokuProc.running && ryokuProc.processId === null && !store.ryokuLoaded) {
                store.ryokuError = I18n.tr("Ryoku's own apps could not be read.");
                store.ryokuLoaded = true;
            }
        }
    }
}
