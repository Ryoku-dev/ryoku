pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// Whether windows may be blurred from the compositor's kept copy of the desktop
// (the cachedWindowBlur capability). Unless the compositor blurs every window as
// shipped, only the user's own settings decide that: tiles are opaque and
// floating windows blur live until one of these changes.
Singleton {
    id: root

    property var _appearance: ({})
    property var _overrides: []
    // Window and layer rules alike: only their action matters here.
    property var _rules: []

    function _value(key, fallback) {
        const v = root._appearance[key];
        return v === undefined || v === null ? fallback : v;
    }
    readonly property bool _translucentTiles: Number(root._value("activeOpacity", 1)) < 1
        || Number(root._value("inactiveOpacity", 0.94)) < 0.94
        || root._overrides.some(o => o && o.blur !== "off" && o.opacity >= 0 && o.opacity < 1)
    readonly property bool _xray: root._value("blurXray", false) === true
        || root._rules.some(r => r && r.action === "xray")
    readonly property bool cached: Wm.caps.cachedWindowBlur === true
        && root._value("blurEnabled", true) === true
        && (root._xray || (root._value("blurNewOptimizations", true) === true
            && (root._translucentTiles || Wm.caps.blursEveryWindow === true)))

    FileView {
        path: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config"))
            + "/ryoku/desktop.json"
        watchChanges: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            let store;
            try {
                store = JSON.parse(text());
            } catch (e) {
                // Half-written: the change that completes it loads again.
                return;
            }
            const desktop = store.desktop || {};
            const lists = Object.values(store.wm || {}).map(own => own ? own.layerRules : null)
                .concat([desktop.windowRules]);
            root._appearance = desktop.appearance || {};
            root._overrides = Array.isArray(desktop.appOverrides) ? desktop.appOverrides : [];
            root._rules = lists.reduce((all, list) => Array.isArray(list) ? all.concat(list) : all, []);
        }
        onLoadFailed: {
            root._appearance = {};
            root._overrides = [];
            root._rules = [];
        }
    }
}
