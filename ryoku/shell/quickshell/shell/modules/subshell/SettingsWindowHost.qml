import QtQuick
import Quickshell
import shell.services
import Ryoku.Ui.Singletons

// The subshell settings route (Super+., `ryoku-shell subshell-settings`): the
// settings window of the subshell in use (Shells.settingsWindowEntry), a
// controller with `shown`, show(mon), hide() and toggle(mon). Nothing loads
// until the first open, and the window is unloaded a moment after it hides.
// Without a window, or when it fails to load, Settings opens on the subshell's
// page instead (Shells.settingsHubPage).
Scope {
    id: root

    readonly property string entry: String(Shells.settingsWindowEntry)
    // an entry that failed to load opens Settings until the entry moves
    property string failedUrl: ""
    readonly property string loadedUrl: String(loader.source)
    readonly property bool shown: loader.item !== null && loader.item.shown === true

    onEntryChanged: {
        root.failedUrl = "";
        // the subshell changed under an open window: close it, never run a stale one
        if (root.loadedUrl !== "" && root.loadedUrl !== root.entry)
            root.unload();
    }

    function openSettings() {
        Bus.run("hub open " + Shells.settingsHubPage);
    }

    function show(mon) {
        if (root.entry === "" || root.entry === root.failedUrl) {
            root.openSettings();
            return;
        }
        release.stop();
        if (root.loadedUrl !== root.entry)
            loader.setSource(root.entry, {});
        const target = loader.item;
        if (loader.status !== Loader.Ready || target === null || typeof target.show !== "function") {
            if (loader.status === Loader.Ready)
                console.warn("subshell settings: " + root.entry + " has no show(mon); opening Settings");
            root.failedUrl = root.entry;
            root.unload();
            root.openSettings();
            return;
        }
        target.show(String(mon ?? ""));
    }

    function hide() {
        const target = loader.item;
        if (target !== null && typeof target.hide === "function")
            target.hide();
    }

    function toggle(mon) {
        // the window may already be open from the subshell's own button: ask it first
        if (root.entry !== "" && root.entry !== root.failedUrl && root.loadedUrl !== root.entry)
            loader.setSource(root.entry, {});
        if (root.shown)
            root.hide();
        else
            root.show(mon);
    }

    function unload() {
        release.stop();
        if (root.shown)
            root.hide();
        loader.source = "";
    }

    Loader {
        id: loader
        asynchronous: false
        onStatusChanged: if (loader.status === Loader.Error)
            console.warn("subshell settings: " + root.entry + " did not load; opening Settings");
    }

    Connections {
        target: loader.item
        ignoreUnknownSignals: true
        function onShownChanged() {
            if (loader.item && loader.item.shown === false)
                release.restart();
        }
    }

    // the grace lets the window finish its closing motion before it goes
    Timer {
        id: release
        interval: 5000
        onTriggered: if (!root.shown) loader.source = ""
    }
}
