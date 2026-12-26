import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"

// the update choices kept in hub.toml as a Changes store, so undo works from any page:
// interval is update_interval (the daemon reads it for its background checks),
// system is update_system ("on" makes Update now pass --system),
// notifications is update_notifications (ryoku, system or both: what the bar's indicator counts),
// snapshots is how many snapper keeps, read and set through ryoku-host; hasSnapshots is false without them
QtObject {
    id: store

    property string interval: ""
    property var system: undefined
    property string notifications: ""
    property var snapshots: undefined
    property var hasSnapshots: undefined

    readonly property var intervals: ["off", "hourly", "daily", "weekly"]
    readonly property var scopes: ["ryoku", "system", "both"]

    function read(key) {
        if (key === "interval")
            return store.interval === "" ? undefined : store.interval;
        if (key === "system")
            return store.system;
        if (key === "notifications")
            return store.notifications === "" ? undefined : store.notifications;
        if (key === "snapshots" || key === "hasSnapshots")
            return store[key];
        return undefined;
    }

    function configKey(key) {
        return key === "system" ? "update_system" : key === "notifications" ? "update_notifications" : "update_interval";
    }

    function assign(key, v) {
        if (key === "system")
            store.system = v;
        else if (key === "notifications")
            store.notifications = v;
        else
            store.interval = v;
    }

    function writeSnapshots(n, done) {
        var was = store.snapshots;
        var argv = ["ryoku-host", "snapshots", "keep", String(n)];
        store.snapshots = n;
        Changes.touch();
        // no time limit: the system's password prompt waits on the person
        Changes.run(argv, function (ok, out, err, code) {
            if (!ok) {
                store.snapshots = was;
                Changes.touch();
            }
            done(ok, ok ? "" : err === Changes.missingText(argv[0])
                ? I18n.tr("The setting could not be saved because a Ryoku tool is missing. Update Ryoku, then try again.")
                : /not authori|dismissed/i.test(String(err || ""))
                    ? I18n.tr("You were not allowed to change how many snapshots are kept. Press Retry and enter your password when asked.")
                    : I18n.tr("The number of snapshots could not be changed. Press Retry, or run ryoku doctor in a terminal if it keeps failing."));
            store.load("snapshots");
        });
    }

    function write(key, v, done) {
        if (key === "snapshots") {
            store.writeSnapshots(v, done);
            return;
        }
        var arg = key === "system" ? (v === true ? "on" : "off") : String(v);
        var was = store.read(key);
        if (key === "interval" || key === "notifications")
            was = was === undefined ? "" : was;
        store.assign(key, key === "system" ? v === true : arg);
        Changes.touch();
        var argv = ["ryoku-hub", "config", "set", store.configKey(key), arg];
        Changes.run(argv, function (ok, out, err, code) {
            // a refused write changed nothing, so the control and Retry start from the old value
            if (!ok) {
                store.assign(key, was);
                Changes.touch();
            }
            // code -1 is a missing program, or a write stopped after 10 s; a refusal's own words name files, so it gets plain ones
            done(ok, ok ? "" : code === -1
                ? (err === Changes.missingText(argv[0])
                    ? I18n.tr("The setting could not be saved because a Ryoku tool is missing. Update Ryoku, then try again.")
                    : I18n.tr("Saving the setting took too long, so Settings stopped waiting. Press Retry."))
                : I18n.tr("The setting could not be saved. Press Retry, or run ryoku doctor in a terminal if it keeps failing."));
            store.load(key);
        }, { timeout: 10000 });
    }

    // what hub.toml holds now, so the control shows what was really applied; a failed read keeps the last value
    function reread(key, done) {
        store.load(key, done);
    }

    function load(key, done) {
        if (key === "snapshots") {
            Changes.run(["ryoku-host", "snapshots", "keep"], function (ok, out) {
                var n = parseInt(String(out || "").trim(), 10);
                store.hasSnapshots = ok && n > 0;
                if (store.hasSnapshots)
                    store.snapshots = n;
                Changes.touch();
                if (done)
                    done(ok);
            }, { timeout: 10000 });
            return;
        }
        Changes.run(["ryoku-hub", "config", "get", store.configKey(key)], function (ok, out) {
            var v = String(out || "").trim();
            if (ok && key === "system")
                store.system = v === "on";
            else if (ok && key === "notifications" && store.scopes.indexOf(v) >= 0)
                store.notifications = v;
            else if (ok && key === "interval" && store.intervals.indexOf(v) >= 0)
                store.interval = v;
            Changes.touch();
            if (done)
                done(ok);
        }, { timeout: 10000 });
    }

    Component.onCompleted: {
        store.load("interval");
        store.load("system");
        store.load("notifications");
        store.load("snapshots");
        Changes.registerStore("updates", store);
    }
}
