import QtQuick
import "../../Singletons"

// One colour family shared by Ryoku Settings and the wallpaper picker.
// Ryogami's theme.policy is the only user choice; theme.colours in shell.json
// is a one-way mirror the shell writes for file readers. Nothing here reads
// that mirror as authority, so the two controls cannot write each other.
QtObject {
    id: store

    property string policy: ""
    property string staticTheme: ""
    property var schemes: []
    property int policyGeneration: 0
    property int themeGeneration: 0
    property var config: Live.config("ryogami.json")

    onConfigChanged: {
        var theme = store.config && store.config.theme;
        if (theme && typeof theme.policy === "string")
            store.policy = theme.policy === "off" ? "ryoku" : theme.policy;
        if (theme && typeof theme.staticTheme === "string")
            store.staticTheme = theme.staticTheme;
        Changes.touch();
    }

    function read(key) {
        if (key === "policy")
            return store.policy;
        if (key === "staticTheme")
            return store.staticTheme;
        if (key === "schemes")
            return store.schemes;
        return undefined;
    }

    function commitSetting(localKey, genKey, settingKey, nextValue, errMsg, done) {
        var before = store[localKey];
        var generation = store[genKey] + 1;
        store[genKey] = generation;
        store[localKey] = nextValue;
        Changes.touch();
        Changes.run(["ryogami", "settings", "set", settingKey, nextValue], function (ok) {
            if (generation !== store[genKey]) {
                done(true, "");
                return;
            }
            if (!ok) {
                store[localKey] = before;
                Changes.touch();
            }
            done(ok, ok ? "" : errMsg);
        });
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
            store.commitSetting("policy", "policyGeneration", "theme.policy", v,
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
            store.commitSetting("staticTheme", "themeGeneration", "theme.staticTheme", v,
                I18n.tr("The fixed palette did not change. Check that Ryogami is running."), done);
            return;
        }
        done(false, "");
    }

    function readSchemes() {
        Changes.run(["ryoku-shell", "theme", "catalog"], function (ok, out) {
            if (!ok) {
                console.warn("hub: could not read the colour scheme catalog");
                return;
            }
            var cards = [];
            try { cards = JSON.parse(out || "[]"); } catch (e) { cards = []; }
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

    Component.onCompleted: {
        Changes.registerStore("colours", store);
        store.readSchemes();
    }
}
