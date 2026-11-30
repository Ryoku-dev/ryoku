import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"

// One colour family shared by Ryoku Settings and the wallpaper picker.
// Ryogami's theme.policy is the only user choice; theme.colours in shell.json
// is a one-way mirror the shell writes for file readers. Nothing here reads
// that mirror as authority, so the two controls cannot write each other.
QtObject {
    id: store

    property string policy: "ryoku"
    property string staticTheme: "Nord Dark"
    property var schemes: []
    property var config: Live.config("ryogami.json")
    // Keyed by settingKey -> { running: bool, pending: object|null } so rapid edits coalesce cleanly.
    property var _writes: ({})
    property int _inFlightCount: 0
    readonly property bool unsettled: store._inFlightCount > 0

    function _configValue(localKey) {
        var theme = store.config && store.config.theme;
        if (localKey === "policy") {
            var p = theme && typeof theme.policy === "string" ? theme.policy : "";
            return p === "off" || p === "" ? "ryoku" : p;
        }
        if (localKey === "staticTheme") {
            var s = theme && typeof theme.staticTheme === "string" ? theme.staticTheme : "";
            return s === "" ? "Nord Dark" : s;
        }
        return "";
    }

    function _writeBusy(settingKey) {
        var st = store._writes[settingKey];
        return !!(st && (st.running || st.pending));
    }

    function syncFromConfig() {
        var changed = false;
        if (!store._writeBusy("theme.policy")) {
            var nextPolicy = store._configValue("policy");
            if (store.policy !== nextPolicy) {
                store.policy = nextPolicy;
                changed = true;
            }
        }
        if (!store._writeBusy("theme.staticTheme")) {
            var nextTheme = store._configValue("staticTheme");
            if (store.staticTheme !== nextTheme) {
                store.staticTheme = nextTheme;
                changed = true;
            }
        }
        if (changed)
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
                store[job.localKey] = store._configValue(job.localKey) || job.before;
                store.syncFromConfig();
                Changes.touch();
            } else {
                // Re-sync after the last queued write for this key settles so
                // that any picker change that arrived while the write was
                // in-flight is not silently dropped.
                store.syncFromConfig();
            }
            job.done(ok, ok ? "" : job.errMsg);
        });
    }

    function commitSetting(localKey, settingKey, nextValue, errMsg, done) {
        var before = store[localKey];
        store[localKey] = nextValue;
        Changes.touch();
        var st = store._writes[settingKey];
        if (!st) {
            st = { running: false, pending: null };
            store._writes[settingKey] = st;
        }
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
            if (v === store.policy || (store.policy === "off" && v === "ryoku")) {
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
            if (v === store.staticTheme) {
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
        if (Bus.connected)
            store.readSchemes();
    }
}
