import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"

// One colour family shared by Ryoku Settings and the wallpaper picker.
// Ryogami's theme.policy is the only user choice; theme.colours in shell.json
// is a one-way mirror the shell writes for file readers. Nothing here reads
// that mirror as authority, so the two controls cannot write each other.
QtObject {
    id: store

    property string policy: "wallpaper"
    property string staticTheme: "Nord Dark"
    property var schemes: []
    property var config: Live.config("ryogami.json")
    // Keyed by settingKey -> { running, pending, awaitingValue, skippedConfig, reconcileSeq } so rapid edits coalesce cleanly.
    property var _writes: ({})
    property int _inFlightCount: 0
    readonly property bool unsettled: store._inFlightCount > 0

    function _normalizeValue(localKey, raw) {
        if (localKey === "policy") {
            var p = typeof raw === "string" ? raw : "";
            return p === "off" ? "ryoku" : p || "wallpaper";
        }
        if (localKey === "staticTheme") {
            var s = typeof raw === "string" ? raw : "";
            return s === "" ? "Nord Dark" : s;
        }
        return "";
    }

    function _configValue(localKey) {
        var theme = store.config && store.config.theme;
        var field = localKey === "policy" ? "policy" : "staticTheme";
        return store._normalizeValue(localKey, theme ? theme[field] : undefined);
    }

    function _writeState(settingKey) {
        var st = store._writes[settingKey];
        if (!st) {
            st = { running: false, pending: null, awaitingValue: null, skippedConfig: false, reconcileSeq: 0 };
            store._writes[settingKey] = st;
        }
        return st;
    }

    function _writeBusy(settingKey) {
        var st = store._writes[settingKey];
        return !!(st && (st.running || st.pending));
    }

    function _reconcileFromDaemon(localKey, settingKey) {
        var st = store._writeState(settingKey);
        var seq = ++st.reconcileSeq;
        Changes.run(["ryogami", "settings", "get", settingKey], function (ok, out) {
            if (store._writeBusy(settingKey) || st.reconcileSeq !== seq)
                return;
            if (!ok) {
                // A failed read means Ryogami cannot be consulted and its
                // queued save may never land, so the file is the best
                // available truth and must not stay ignored.
                console.warn("hub: could not read the colour setting from Ryogami");
                st.awaitingValue = null;
                store.syncFromConfig();
                return;
            }
            var parsed = null;
            try { parsed = JSON.parse(String(out || "").trim()); } catch (e) {
                console.warn("hub: could not parse the colour setting value:", e);
                st.awaitingValue = null;
                store.syncFromConfig();
                return;
            }
            var next = store._normalizeValue(localKey, parsed);
            // Keep guarding until disk matches the daemon's value, so a later
            // config notification cannot restore the pre-save file.
            st.awaitingValue = next;
            if (store[localKey] !== next) {
                store[localKey] = next;
                Changes.touch();
            }
        });
    }

    function _syncKey(localKey, settingKey) {
        var st = store._writes[settingKey];
        if (store._writeBusy(settingKey)) {
            if (st)
                st.skippedConfig = true;
            return false;
        }
        var nextVal = store._configValue(localKey);
        if (st && st.awaitingValue !== null) {
            if (nextVal === st.awaitingValue) {
                st.awaitingValue = null;
            } else {
                // Disk does not yet match our acknowledged write (Ryogami delays saves
                // by 300 ms, or an external writer superseded it). Query Ryogami's
                // effective value rather than reverting to stale pre-save disk.
                store._reconcileFromDaemon(localKey, settingKey);
                return false;
            }
        }
        if (st)
            st.reconcileSeq++;
        if (store[localKey] !== nextVal) {
            store[localKey] = nextVal;
            return true;
        }
        return false;
    }

    function syncFromConfig() {
        var c1 = store._syncKey("policy", "theme.policy");
        var c2 = store._syncKey("staticTheme", "theme.staticTheme");
        if (c1 || c2)
            Changes.touch();
    }

    onConfigChanged: store.syncFromConfig()

    function read(key) {
        if (key === "policy")
            return store.policy;
        if (key === "staticTheme")
            return store.staticTheme;
        if (key === "schemes")
            return store.schemes;
        return undefined;
    }

    function _pumpWrite(settingKey) {
        var st = store._writes[settingKey];
        if (!st || st.running || !st.pending)
            return;
        var job = st.pending;
        st.pending = null;
        st.running = true;
        store._inFlightCount++;
        Changes.touch();
        Changes.run(["ryogami", "settings", "set", settingKey, job.value], function (ok) {
            st.running = false;
            store._inFlightCount--;
            if (st.pending) {
                job.done(true, "");
                store._pumpWrite(settingKey);
                return;
            }
            if (!ok) {
                // Restore from config (or the before-value as fallback) and
                // re-sync so the whole store reflects what actually persisted.
                st.awaitingValue = null;
                st.skippedConfig = false;
                store[job.localKey] = store._configValue(job.localKey) || job.before;
                store.syncFromConfig();
                Changes.touch();
            } else if (st.skippedConfig) {
                // A config watcher update arrived while the write was running; reconcile
                // from Ryogami's effective value instead of stale pre-flush disk.
                st.skippedConfig = false;
                st.awaitingValue = job.value;
                store._reconcileFromDaemon(job.localKey, settingKey);
            } else if (store._configValue(job.localKey) === job.value) {
                st.awaitingValue = null;
            } else {
                // Hold the acknowledged choice until Ryogami's 300 ms save reaches disk
                // so the UI never snaps back to the older file value.
                st.awaitingValue = job.value;
            }
            job.done(ok, ok ? "" : job.errMsg);
        });
    }

    function commitSetting(localKey, settingKey, nextValue, errMsg, done) {
        var before = store[localKey];
        store[localKey] = nextValue;
        Changes.touch();
        var st = store._writeState(settingKey);
        st.reconcileSeq++;
        st.awaitingValue = null;
        if (st.pending)
            st.pending.done(true, "");
        st.pending = {
            localKey: localKey,
            value: nextValue,
            errMsg: errMsg,
            done: done,
            before: before
        };
        store._pumpWrite(settingKey);
    }

    function write(key, value, done) {
        var v = String(value === undefined || value === null ? "" : value);
        if (key === "policy") {
            if (v !== "ryoku" && v !== "wallpaper" && v !== "fixed") {
                done(false, I18n.tr("Unknown colour source."));
                return;
            }
            if (!store._writeBusy("theme.policy") && (v === store.policy || (store.policy === "off" && v === "ryoku"))) {
                done(true, "");
                return;
            }
            store.commitSetting("policy", "theme.policy", v,
                I18n.tr("The colour source did not change. Check that Ryogami is running."), done);
            return;
        }
        if (key === "staticTheme") {
            if (v === "") {
                done(false, I18n.tr("Choose a colour scheme."));
                return;
            }
            if (!store._writeBusy("theme.staticTheme") && v === store.staticTheme) {
                done(true, "");
                return;
            }
            store.commitSetting("staticTheme", "theme.staticTheme", v,
                I18n.tr("The fixed palette did not change. Check that Ryogami is running."), done);
            return;
        }
        done(false, "");
    }

    function readSchemes() {
        Changes.call("theme.catalog", {}, function (ok, err, result) {
            if (!ok) {
                console.warn("hub: could not read the colour scheme catalog:", err);
                return;
            }
            var cards = Array.isArray(result) ? result : [];
            var options = [];
            for (var i = 0; i < cards.length; i++) {
                if (cards[i].dynamic || !cards[i].id)
                    continue;
                options.push({ value: String(cards[i].id), label: String(cards[i].label || cards[i].id) });
            }
            store.schemes = options;
            Changes.touch();
        });
    }

    property Connections busWatch: Connections {
        target: Bus
        function onConnectedChanged() {
            if (Bus.connected)
                store.readSchemes();
        }
    }

    Component.onCompleted: {
        Changes.registerStore("colours", store);
        store.syncFromConfig();
        if (Bus.connected)
            store.readSchemes();
    }
}
