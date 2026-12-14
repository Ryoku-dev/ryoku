import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"

QtObject {
    id: store

    required property bool shown
    readonly property string unit: "ryoku-hub-mobile.service"
    property var state: ({})
    property bool ready: false
    property bool enabled: false
    property string job: ""
    property string error: ""
    property string note: ""
    property string link: ""
    property double expires: 0
    property int seconds: 0
    property int revision: 0
    readonly property bool running: state.running === true
    readonly property bool busy: job !== ""
    readonly property var devices: state.devices || []

    function failure(err) {
        return String(err || "").trim().replace(/^ryoku-hub:\s*/, "") || I18n.tr("Ryoku Hub did not answer. Try again.");
    }

    function refresh() {
        if (busy || !shown)
            return;
        const seq = ++revision;
        Changes.run(["ryoku-hub", "mobile", "status"], function(ok, out, err) {
            if (seq !== revision)
                return;
            let next;
            try {
                next = JSON.parse(out);
                if (!ok || typeof next.running !== "boolean")
                    throw new Error();
            } catch (e) {
                error = failure(err);
                ready = false;
                return;
            }
            if (link && (!next.pairing || !next.running)) {
                const fresh = (next.devices || []).find(d => !devices.some(old => old.id === d.id));
                note = fresh ? I18n.tr("Connected to %1").arg(fresh.name) : "";
                link = "";
            }
            if (running !== next.running)
                Changes.readCommand({ store: "command", get: ["ryoku-hub", "mobile", "status"] });
            state = next;
            ready = true;
            if (!next.running && Host.init === "systemd") {
                Changes.run(["ryoku-host", "svc", "--user", "is-enabled", unit], function(on) {
                    if (seq === revision)
                        enabled = on;
                }, { timeout: 5000 });
            } else {
                enabled = next.running;
            }
        }, { timeout: 5000 });
    }

    function run(action, argv, done) {
        if (busy)
            return;
        revision++;
        job = action;
        note = "";
        error = "";
        Changes.run(argv, function(ok, out, err) {
            job = "";
            if (!ok)
                error = !err && action === "send" ? I18n.tr("Could not send the file.") : failure(err);
            else if (done)
                done(out);
            if (!busy)
                refresh();
        }, { timeout: action === "send" ? 120000 : 10000 });
    }

    function activate(on) {
        link = "";
        run("service", ["ryoku-host", "svc", "--user", on ? "enable" : "disable", "--now", unit], function() {
            enabled = on;
            if (on)
                settle.restart();
        });
    }

    function command(args, done) {
        run(args[0], ["ryoku-hub", "mobile"].concat(args), done);
    }

    function pair() {
        command(["pair"], function(out) {
            try {
                const result = JSON.parse(out);
                if (!result.uri || !result.expires)
                    throw new Error();
                expires = result.expires;
                seconds = Math.max(0, Math.ceil(expires - Date.now() / 1000));
                link = result.uri;
                if (!shown)
                    cancel();
            } catch (e) {
                error = I18n.tr("Could not create a pairing code. Try again.");
            }
        });
    }

    function cancel() {
        if (!link)
            return;
        link = "";
        command(["cancel"]);
    }

    onShownChanged: {
        if (shown)
            refresh();
        else
            cancel();
    }

    Component.onDestruction: {
        if (link)
            Changes.run(["ryoku-hub", "mobile", "cancel"]);
    }

    property Timer settle: Timer {
        interval: 900
        onTriggered: store.refresh()
    }
    property Timer countdown: Timer {
        interval: 1000
        repeat: true
        running: store.shown && !!store.link
        onTriggered: {
            store.seconds = Math.max(0, Math.ceil(store.expires - Date.now() / 1000));
            if (store.seconds === 0) {
                store.link = "";
                store.note = I18n.tr("Code expired. Pair again to get a new one.");
            }
            store.refresh();
        }
    }
}
