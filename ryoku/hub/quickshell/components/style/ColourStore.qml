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

    function read(key) {
        if (key === "policy")
            return store.policy;
        if (key === "staticTheme")
            return store.staticTheme;
        if (key === "schemes")
            return store.schemes;
        return undefined;
    }

    function write(key, value, done) {
        var v = String(value === undefined || value === null ? "" : value);
        if (key === "policy") {
            if (v !== "ryoku" && v !== "wallpaper" && v !== "fixed") {
                done(false, I18n.tr("Unknown colour source."));
                return;
            }
            var before = store.policy;
            if (v === before || (before === "off" && v === "ryoku")) {
                done(true, "");
                return;
            }
            var generation = ++store.policyGeneration;
            store.policy = v;
            Changes.touch();
            Changes.run(["ryogami", "settings", "set", "theme.policy", v], function (ok) {
                if (generation !== store.policyGeneration) {
                    done(true, "");
                    return;
                }
                if (!ok) {
                    store.policy = before;
                    Changes.touch();
                }
                done(ok, ok ? "" : I18n.tr("The colour source did not change. Check that Ryogami is running."));
            });
            return;
        }
        if (key === "staticTheme") {
            if (v === "") {
                done(false, I18n.tr("Choose a colour scheme."));
                return;
            }
            var previous = store.staticTheme;
            if (v === previous) {
                done(true, "");
                return;
            }
            var themeGeneration = ++store.themeGeneration;
            store.staticTheme = v;
            Changes.touch();
            Changes.run(["ryogami", "settings", "set", "theme.staticTheme", v], function (ok) {
                if (themeGeneration !== store.themeGeneration) {
                    done(true, "");
                    return;
                }
                if (!ok) {
                    store.staticTheme = previous;
                    Changes.touch();
                }
                done(ok, ok ? "" : I18n.tr("The fixed palette did not change. Check that Ryogami is running."));
            });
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

    property var config: Live.config("ryogami.json")
    onConfigChanged: {
        var p = store.config && store.config.theme ? store.config.theme.policy : undefined;
        if (typeof p === "string")
            store.policy = p === "off" ? "ryoku" : p;
        var name = store.config && store.config.theme ? store.config.theme.staticTheme : undefined;
        if (typeof name === "string")
            store.staticTheme = name;
        Changes.touch();
    }

    Component.onCompleted: {
        Changes.registerStore("colours", store);
        store.readSchemes();
    }
}
