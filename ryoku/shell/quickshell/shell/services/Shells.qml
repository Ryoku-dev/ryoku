pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

Singleton {
    id: root

    readonly property string stateRoot: (Quickshell.env("XDG_STATE_HOME")
        || (Quickshell.env("HOME") + "/.local/state")) + "/ryoku/store"
    readonly property var builtInIndex: ({
        schema: 1,
        generatedAt: "",
        active: "orpheus",
        fallback: "orpheus",
        moduleRoot: "",
        items: [
            {
                id: "kairos",
                category: "subshells",
                source: "shipped",
                name: I18n.tr("Kairos"),
                version: "2.0.0",
                summary: I18n.tr("A clock island that opens into Android-style quick settings."),
                dir: "subshells/kairos",
                entry: "subshells/kairos/qml/Scene.qml",
                inUse: false,
                prepared: true,
                frameHost: "each",
                owns: ["osd", "notifications"],
                ownsSetting: { osd: "kairos.islandOsd", notifications: "kairos.islandNotifications" },
                modules: [],
                settings: { ipc: "kairos", call: "settings", args: [], hubEditor: "" },
                provides: {
                    dock: [],
                    launcher: [{
                        id: "kairos",
                        name: I18n.tr("Kairos"),
                        description: I18n.tr("The Kairos clock island opens into an Android-style app drawer."),
                        entry: "subshells/kairos/qml/launcher/Main.qml",
                        preview: "subshells/kairos/qml/launcher/Preview.qml"
                    }],
                    desktopWidgets: []
                },
                lifecycle: {},
                runtime: {}
            },
            {
                id: "orpheus",
                category: "subshells",
                source: "shipped",
                name: I18n.tr("Orpheus"),
                version: "1.0.0",
                summary: I18n.tr("A fluid edge shell shaped by music and motion."),
                dir: "subshells/orpheus",
                entry: "subshells/orpheus/qml/Scene.qml",
                inUse: true,
                prepared: true,
                frameHost: "each",
                owns: ["recording"],
                ownsSetting: { recording: "orpheus.recordingInBar" },
                modules: [],
                settings: { ipc: "orpheus", call: "settings", args: [""], hubEditor: "" },
                provides: {
                    dock: [],
                    launcher: [{
                        id: "orpheus",
                        name: I18n.tr("Orpheus"),
                        description: I18n.tr("The Orpheus bar pours the launcher out of its centre island: search, your apps with their actions and open windows, and the music edge."),
                        entry: "subshells/orpheus/qml/launcher/Main.qml",
                        preview: "subshells/orpheus/qml/launcher/Preview.qml"
                    }],
                    desktopWidgets: []
                },
                lifecycle: {},
                runtime: {}
            }
        ]
    })

    property var index: builtInIndex
    // indexRead: shells.json was read (or found missing). Until then, and while
    // the file was written for a different selection, the selection is pending:
    // falling back early would load the fallback item's code for nothing.
    property bool indexRead: false
    readonly property bool indexCurrent: root.indexRead && (root.index === root.builtInIndex
        || String(root.index.active || "") === root.active)
    readonly property string active: Config.barStyle
    readonly property string subshell: Config.subshell
    readonly property var subshellItem: root.runnable(root.item(root.subshell))
    property string brokenSubshellId: ""
    onSubshellChanged: brokenSubshellId = ""
    readonly property bool subshellPending: !root.indexRead
        || (root.subshell !== "" && String(root.index.subshell || "") !== root.subshell)
    readonly property url subshellEntry: !subshellPending && root.brokenSubshellId !== root.subshell
        && subshellItem && subshellItem.prepared !== false
        ? root.url(subshellItem, subshellItem.subshellEntry) : ""
    // the selected full desktop is installed in parts (the index lists `parts`),
    // without its desktop part: nothing to host, and nothing broken
    readonly property bool subshellMissing: !root.subshellPending && root.subshellItem !== null
        && root.subshellItem.prepared !== false && root.subshellItem.parts !== undefined
        && String(root.url(root.subshellItem, root.subshellItem.subshellEntry)) === ""
    onSubshellMissingChanged: if (subshellMissing)
        console.info("Shells: " + root.subshell + " is installed without its full desktop; Ryoku's desktop stays");
    readonly property string fallbackId: "orpheus"
    readonly property var fallbackItem: item(fallbackId)
    readonly property url fallbackEntry: fallbackItem === null ? "" : url(fallbackItem, fallbackItem.entry)
    // pendingExpired: the selection could not be prepared in time; a bar that is
    // already drawn stays, and a shell with none draws the fallback
    property bool pendingExpired: false
    property string brokenId: ""
    readonly property var selectedItem: root.runnable(item(active))
    readonly property bool activePending: !root.indexCurrent
        || (selectedItem !== null && selectedItem.prepared === false)
    // The selected item is prepared but has no bar to draw: installed in parts
    // without its bar part. The fallback draws, and nothing is marked broken, so
    // the bar takes over as soon as its part is installed.
    readonly property bool barMissing: !root.activePending && root.selectedItem !== null
        && String(root.url(root.selectedItem, root.selectedItem.entry)) === ""
    onBarMissingChanged: if (barMissing)
        console.info("Shells: " + root.active + " has no bar installed; drawing " + root.fallbackId);
    readonly property var activeItem: {
        if (root.activePending)
            return root.selectedItem;
        if (root.brokenId === root.active || root.selectedItem === null || root.barMissing)
            return root.item(root.fallbackId);
        return root.selectedItem;
    }
    readonly property url activeEntry: activePending || activeItem === null
        ? "" : url(activeItem, activeItem.entry)
    readonly property bool primaryHosted: activeItem !== null
        && activeItem.frameHost === "primary"
    property string activeBarEdge: "top"

    // Super+. (`ryoku-shell subshell-settings`) opens the settings of the subshell
    // in use: the one shell.json names, else the item whose bar is worn.
    readonly property string settingsSubshell: root.subshell !== "" ? root.subshell : root.active
    readonly property var settingsSubshellItem: root.item(root.settingsSubshell)
    // its own settings window (store item.toml `[shell] settingsWindow`), "" when it
    // has none, is not prepared, or neither its bar nor its desktop part is installed
    readonly property url settingsWindowEntry: root.indexRead && root.settingsSubshellItem
        && root.settingsSubshellItem.prepared !== false
        ? root.url(root.settingsSubshellItem, root.settingsSubshellItem.settingsWindow) : ""
    // the Hub page that stands in without one: a store subshell's own Subshell
    // settings page, else (Orpheus, Kairos, a store bar alone) the Subshells page
    readonly property string settingsHubPage: root.settingsSubshellItem
        && root.settingsSubshellItem.source === "store"
        && root.settingsSubshellItem.category === "subshells"
        ? "subshell-settings/item:" + root.settingsSubshell : "subshells"

    // Hand-offs the active item may set with its own Bindings while it runs;
    // they return to these defaults when it unloads.
    // desktopCanvas: an item that owns "widgets" gives the Desktop one canvas.
    property var desktopCanvas: null
    // wallpaperOverlay: the item's own wallpaper change, see modules/desktop/WallpaperOverlay.qml.
    // A destroyed Binding leaves its value behind: declare the Component inside the item, so it
    // resets when the item unloads, and clear it with the Binding's `when`, not by unloading that.
    property Component wallpaperOverlay: null
    // notificationMs: how long the active item's banners stay up (0 = Ryoku's).
    property int notificationMs: 0
    // osdScale: the active item's size for Ryoku's shipped OSD panel.
    property real osdScale: 1
    // kinds: the component-kind table shells-sync copies from components.json
    // (one row per kind: id, family, select {file, key}, builtin, owns, ...).
    readonly property var kinds: root.index && Array.isArray(root.index.kinds) ? root.index.kinds : []
    // kind+selection pairs already handed to a sync, so a selection that never
    // prepares asks once instead of on every re-read of shells.json
    property var syncAsked: ({})

    function parse(raw) {
        try {
            const value = JSON.parse(raw || "");
            if (!value || value.schema !== 1 || !Array.isArray(value.items))
                return root.builtInIndex;
            return value;
        } catch (e) {
            return root.builtInIndex;
        }
    }

    function listed(index, wanted) {
        const items = index && Array.isArray(index.items) ? index.items : [];
        for (let i = 0; i < items.length; ++i) {
            if (String(items[i]?.id || "") === wanted)
                return items[i];
        }
        return null;
    }

    // an index that does not list a shipped item (a failed or stale sync) must
    // not take the shipped bars away
    function item(id) {
        const wanted = String(id || "");
        return root.listed(root.index, wanted) || root.listed(root.builtInIndex, wanted);
    }

    // A part written for one window manager (a contribution's windowManager,
    // an item's barWindowManager) is unavailable on another. An unreported
    // provider gates nothing, as in RyoStore.
    function runsHere(windowManager) {
        const wanted = String(windowManager || "").toLowerCase();
        const running = String(Wm.provider || "").toLowerCase();
        return wanted === "" || running === "" || wanted === running;
    }

    // the item when its bar and full desktop run here, else null: the fallback draws
    function runnable(record) {
        return record && root.runsHere(record.barWindowManager) ? record : null;
    }

    function url(record, relPath) {
        if (!record)
            return "";
        const path = String(relPath || "");
        if (path.length === 0)
            return "";
        if (path.indexOf("file://") === 0)
            return path;
        if (record.source === "store")
            return path[0] === "/" ? "file://" + path : "";
        return Qt.resolvedUrl("../" + path);
    }

    function contributions(kind) {
        const result = [];
        const items = root.index && Array.isArray(root.index.items)
            ? root.index.items : [];
        for (let i = 0; i < items.length; ++i) {
            const record = items[i];
            const rows = record?.provides && Array.isArray(record.provides[kind])
                ? record.provides[kind] : [];
            for (let j = 0; j < rows.length; ++j) {
                const contribution = rows[j] || {};
                if (!root.runsHere(contribution.windowManager))
                    continue;
                const prepared = record.prepared !== false;
                result.push({
                    itemId: String(record.id || ""),
                    id: String(contribution.id || ""),
                    name: String(contribution.name || record.name || contribution.id || ""),
                    description: String(contribution.description || ""),
                    entryUrl: prepared ? root.url(record, contribution.entry) : "",
                    previewUrl: prepared ? root.url(record, contribution.preview) : "",
                    widgetUrl: prepared ? root.url(record, contribution.widget) : "",
                    optionsUrl: prepared && typeof contribution.options === "string"
                        ? root.url(record, contribution.options) : "",
                    options: contribution.options ?? null,
                    roster: Array.isArray(contribution.roster) ? contribution.roster : [],
                    prepared: prepared,
                    record: record
                });
            }
        }
        return result;
    }

    function kind(id) {
        const wanted = String(id || "");
        return root.kinds.find(row => String(row?.id || "") === wanted) ?? null;
    }

    // The contribution selected for a kind, once it is installed and prepared:
    // { item, id, name, entry, options, family }. null means Ryoku's own: no
    // selection, the builtin value, a kind read outside shell.json, or a
    // selection still pending (which asks shells-sync to prepare it).
    function selected(kindId) {
        const row = root.kind(kindId);
        if (row === null || String(row.select?.file || "") !== "shell")
            return null;
        const value = Config.value(String(row.select?.key || ""));
        const id = typeof value === "string" ? value : "";
        if (id === "" || id === String(row.builtin ?? ""))
            return null;
        const choice = root.contributions(row.id).find(c => c.id === id) ?? null;
        if (choice === null || !choice.prepared || choice.entryUrl === "") {
            const asked = row.id + "=" + id;
            if (root.indexRead && !root.syncAsked[asked]) {
                root.syncAsked[asked] = true;
                root.requestSync();
            }
            return null;
        }
        return {
            item: choice.itemId,
            id: choice.id,
            name: choice.name,
            entry: choice.entryUrl,
            options: choice.options,
            family: String(row.family || "")
        };
    }

    // Whether the active bar style is hosted on at least one display.
    readonly property bool barHosted: root.activeEntry !== "" && (root.primaryHosted
        ? ShellState.screens.length > 0
        : ShellState.screens.some(s => Tokens.barEnabledFor(s.name)))

    function subshellOwns(surface) {
        const name = String(surface || "");
        const fullOwns = String(root.subshellEntry) !== "" && root.subshellItem
            && Array.isArray(root.subshellItem.subshellOwns) ? root.subshellItem.subshellOwns : [];
        if (fullOwns.indexOf(name) < 0)
            return false;
        const key = String((root.subshellItem.ownsSetting || {})[name] || "");
        return key === "" || Config.value(key) !== false;
    }

    function barOwns(surface) {
        const name = String(surface || "");
        if (root.activePending || root.activeItem === null)
            return false;
        const values = Array.isArray(root.activeItem.owns) ? root.activeItem.owns : [];
        if (values.indexOf(name) < 0)
            return false;
        const switches = root.activeItem.ownsSetting || {};
        const key = String(switches[name] || "");
        return key === "" || Config.value(key) !== false;
    }

    // Whether the active subshell or bar style itself owns a surface (excluding
    // standalone kind contributions such as designs.notification).
    function styleOwns(surface) {
        return root.subshellOwns(surface) || root.barOwns(surface);
    }

    // Whether the active subshell or a currently hosted bar style owns
    // notification banners on screen.
    function styleBannerHosted() {
        return root.subshellOwns("notifications")
            || (root.barOwns("notifications") && root.barHosted);
    }

    // An item owns a surface while it is running, lists it in "owns", and the
    // shell.json switch it names in "ownsSetting" (if any) is not false. A
    // kind whose row names the surface in "owns" takes it too while a
    // contribution of that kind is selected and prepared.
    function owns(surface) {
        const name = String(surface || "");
        if (name !== "" && root.kinds.some(row => String(row?.owns || "") === name
                && root.selected(row.id) !== null))
            return true;
        return root.styleOwns(name);
    }

    function markBroken(id) {
        if (String(id || "") === root.active)
            root.brokenId = root.active;
    }

    // Called a turn after a subshell's extras fail: a host's Loader fails inside
    // subshellEntry's own change notification, and writing brokenSubshellId
    // there re-enters the subshellEntry binding.
    function markSubshellBroken(id) {
        if (String(id || "") === root.subshell)
            root.brokenSubshellId = root.subshell;
    }

    function requestSync() {
        syncDebounce.restart();
    }

    onActiveChanged: {
        brokenId = "";
        activeBarEdge = "top";
    }
    onIndexCurrentChanged: if (indexRead && !indexCurrent) requestSync()
    onActivePendingChanged: if (!activePending) pendingExpired = false

    FileView {
        id: indexFile
        path: root.stateRoot + "/shells.json"
        blockLoading: true
        watchChanges: true
        atomicWrites: true
        printErrors: false
        onFileChanged: reload()
        onLoaded: {
            root.index = root.parse(text());
            root.indexRead = true;
        }
        onLoadFailed: {
            root.index = root.builtInIndex;
            root.indexRead = true;
        }
    }

    Timer {
        id: syncDebounce
        interval: 150
        onTriggered: Bus.run("shells sync")
    }

    Timer {
        id: pendingGrace
        interval: 6000
        running: root.activePending
        onTriggered: root.pendingExpired = true
    }
}
