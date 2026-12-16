import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../.."
import "../../Singletons"
import "../../ShellIndex.js" as ShellIndex
import "running.js" as Running
import "gallery.js" as Gallery
import "components.js" as Parts
import "media.js" as Media

// The subshells on this computer: full presets and their independently selectable parts.
// What could be added lives in Ryostore, never here.
Item {
    id: root

    readonly property var index: indexFile.index
    property string mode: "bar"
    property string bundleError: ""
    property var subshells: []
    property var sourceErrors: ({})
    readonly property string catalogError: Object.keys(sourceErrors).map(key => sourceErrors[key]).filter(Boolean).join("\n")
    readonly property bool loading: subshellsRead.running
    property string busyId: ""
    property string busyVerb: ""
    // the one part the running update or removal names, "" for the whole item
    property string busyPart: ""
    // { id, verb, part, message, missing }
    property var failed: null
    // the update or removal Cancel stopped: { id, verb, part }
    property var stopped: null
    property bool cancelling: false
    // a slow update shows its progress and a way to stop it
    property bool slow: false
    // the running update or removal; it lives in Changes, so leaving the page does not stop it
    property var storeProc: null
    readonly property var life: ({ alive: true })
    Component.onDestruction: root.life.alive = false
    // an update started before the page last closed is still this page's to show and to stop
    Component.onCompleted: {
        Changes.ensureStore("launcher", Qt.resolvedUrl("../launcher/LauncherStore.qml"));
        var run = Running.current;
        if (!run || run.over || !run.proc)
            return;
        root.busyId = run.id;
        root.busyVerb = run.verb;
        root.busyPart = run.part || "";
        root.storeProc = run.proc;
        var life = root.life;
        run.proc.finished.connect(function (ok, out, err, code) {
            if (life.alive)
                root.stored(ok, err, code);
        });
        slowTimer.interval = Math.max(1, 10000 - (Date.now() - run.started));
        slowTimer.restart();
    }

    readonly property string selectedBar: {
        Settings.revision;
        return String(Settings.get("barStyle") || "") || root.index.fallback;
    }
    readonly property string selectedSubshell: {
        Settings.revision;
        var explicit = String(Settings.get("subshell") || "");
        if (explicit)
            return explicit;
        var legacy = ShellIndex.item(root.index, root.selectedBar);
        return legacy && legacy.category === "subshells" && !legacy.subshellEntry
            && !legacy.componentsOnly && !legacy.standaloneBar ? legacy.id : "";
    }
    readonly property string active: root.mode === "subshells" ? root.selectedSubshell : root.selectedBar
    readonly property var styleBind: ({ store: "settings", key: "barStyle", fallback: root.index.fallback, after: "shells commit" })
    readonly property string applyError: root.bundleError || Changes.error(root.styleBind)
    readonly property var allCards: root.cardModel()
    // a bar written for another window manager reads as unavailable; its parts stay usable
    readonly property var cards: Gallery.forMode(root.allCards, root.mode).filter(c => Parts.complete(c, root.mode)).map(Parts.barGated)
    readonly property var activeCard: root.card(root.active)

    function tierOf(value) {
        var tier = String(value || "");
        return tier === "light" || tier === "standard" || tier === "heavy" ? tier : "";
    }

    function catalogueCards(text, category) {
        try {
            var catalog = JSON.parse(text || "{}");
            var state = (catalog.categories || []).find(c => c.id === category);
            var errors = Object.assign({}, root.sourceErrors);
            errors[category] = state && state.error ? String(state.error) : "";
            root.sourceErrors = errors;
            return (catalog.items || []).filter(item => item.category === category && !(item.metadata && item.metadata.retired === true)).map(item => ({
                id: item.id,
                category: category,
                name: item.name || item.id,
                summary: item.summary || item.description || "",
                tags: item.tags || [],
                art: item.art || "",
                screenshots: item.screenshots || [],
                previews: item.previews || [],
                provides: item.provides || ({}),
                partGates: item.partGates || [],
                // the parts the receipt holds (null: whole)
                installedParts: Array.isArray(item.installedParts) ? item.installedParts : null,
                widgets: item.widgets || ({}),
                installed: item.installed === true,
                version: item.version || "",
                installedVersion: item.installedVersion || "",
                updateAvailable: item.updateAvailable === true,
                unavailable: item.unavailable === true,
                unavailableEdition: item.unavailableEdition === true,
                unavailableReason: item.unavailableReason || "",
                requiredWindowManager: item.requiredWindowManager || "",
                downloadPaused: item.downloadPaused === true,
                downloadPauseReason: item.downloadPauseReason || "",
                unstable: item.unstable === true,
                resourceTier: root.tierOf(item.metadata && item.metadata.resourceTier),
                official: item.official,
                upstreamTracked: item.upstreamTracked === true,
                source: item.metadata && item.metadata.shipped === true ? "shipped" : "store",
                settings: item.settings || ({}),
                standaloneBar: !!(item.metadata && item.metadata.standaloneBar),
                componentsOnly: !!(item.metadata && item.metadata.componentsOnly)
            }));
        } catch (e) {
            var errors = Object.assign({}, root.sourceErrors);
            errors[category] = I18n.tr("The catalogue response could not be read. Retry to load it again.");
            root.sourceErrors = errors;
            return [];
        }
    }

    // fixed order, never by use: styles, then desktops, each A to Z
    function cardModel() {
        var listed = {};
        var catalogue = root.subshells;
        for (var k = 0; k < catalogue.length; k++)
            listed[catalogue[k].id] = catalogue[k];
        var styles = [], desktops = [], seen = {};
        var local = ShellIndex.items(root.index, ["subshells"]);
        for (var i = 0; i < local.length; i++) {
            var entry = local[i];
            if (seen[entry.id])
                continue;
            seen[entry.id] = true;
            var base = listed[entry.id] ? Object.assign({}, listed[entry.id]) : {
                id: entry.id, category: entry.category, name: entry.name || entry.id,
                summary: entry.summary || "", art: "", version: "", updateAvailable: false,
                unavailable: false, unavailableEdition: false, unavailableReason: "",
                requiredWindowManager: "", downloadPaused: false, downloadPauseReason: "",
                resourceTier: root.tierOf(entry.resourceTier)
            };
            base.installed = true;
            base.source = entry.source || "store";
            base.installedVersion = entry.version || base.installedVersion || "";
            if (!base.version)
                base.version = base.installedVersion;
            base.settings = entry.settings || base.settings || ({});
            base.standaloneBar = entry.standaloneBar === true;
            base.componentsOnly = entry.componentsOnly === true;
            // the index is what is on disk: the parts a split install holds, and whether its bar is among them
            base.installedParts = Array.isArray(entry.parts) ? entry.parts.slice() : null;
            base.barMissing = Parts.barMissing(entry);
            (base.componentsOnly ? styles : desktops).push(base);
        }
        for (var j = 0; j < catalogue.length; j++) {
            var item = catalogue[j];
            if (seen[item.id])
                continue;
            seen[item.id] = true;
            // installed a moment ago, so the index has not read it yet
            if (item.installed)
                (item.componentsOnly ? styles : desktops).push(Object.assign({}, item, { barMissing: Parts.barMissing({ parts: item.installedParts }) }));
        }
        var byName = (a, b) => a.name.localeCompare(b.name);
        return styles.sort(byName).concat(desktops.sort(byName));
    }

    // the gallery's own card first, which carries its bar's gate; an owner installed for its parts is in allCards
    function card(id) {
        for (var j = 0; j < root.cards.length; j++)
            if (root.cards[j].id === id)
                return root.cards[j];
        for (var i = 0; i < root.allCards.length; i++)
            if (root.allCards[i].id === id)
                return root.allCards[i];
        return null;
    }

    function screenshots(card) { return Media.screenshots(card, root.mode); }

    function isCurrent(c) {
        if (!c || c.id !== root.active || !root.wearable(c))
            return false;
        if (root.mode !== "subshells")
            return true;
        if (root.selectedBar !== c.id)
            return false;
        var record = ShellIndex.item(root.index, c.id);
        return Gallery.presetMatches(Gallery.presetOf(record), kind => root.chosen(kind));
    }

    // the part a kind is set to, its builtin when unset; null for a kind never chosen
    function chosen(kind) {
        var bind = ShellIndex.bindOf(ShellIndex.kind(root.index, kind));
        return bind ? String(Changes.value(bind) || bind.fallback) : null;
    }

    function wearable(c) {
        return !!c && c.installed && !c.unavailable;
    }

    function updatable(c) {
        return !!c && c.installed && c.updateAvailable && c.version.length > 0 && !c.unavailable && !c.downloadPaused;
    }

    function hasOwnWindow(c) {
        return !!c && !!c.settings && String(c.settings.ipc || "") !== "" && String(c.settings.call || "") !== ""
            && (!c.settings.requiresSubshell || root.selectedSubshell === c.id);
    }

    function editorOf(c) {
        return c && c.settings ? String(c.settings.hubEditor || "") : "";
    }

    function managerName(c) {
        var wm = String(c.requiredWindowManager || "");
        return wm.length > 0 ? wm.charAt(0).toUpperCase() + wm.slice(1) : "";
    }

    function blockedReason(c) {
        if (!c.unavailable)
            return "";
        if (c.unavailableEdition)
            return I18n.tr("Not available on this system");
        var wm = root.managerName(c);
        return wm.length > 0 ? I18n.tr("Needs %1").arg(wm) : I18n.tr("Cannot run here");
    }

    function busyText(verb) {
        switch (verb) {
        case "apply": return I18n.tr("Applying");
        case "remove": return I18n.tr("Removing");
        }
        return I18n.tr("Updating");
    }

    function statusOf(c) {
        var desktop = !c.componentsOnly;
        if (root.busyId === c.id)
            return root.busyText(root.busyVerb);
        if (root.isCurrent(c))
            return I18n.tr("In use");
        if (root.updatable(c))
            return I18n.tr("Update available");
        if (desktop && root.mode === "subshells")
            return I18n.tr("Complete desktop");
        return c.source === "shipped" ? I18n.tr("Comes with Ryoku") : I18n.tr("Installed");
    }

    // an update comes first; the options of the style in use stay in their own section
    function actionOf(c) {
        if (root.busyId !== "" || root.blockedReason(c) !== "")
            return "";
        if (root.updatable(c))
            return "update";
        if (root.isCurrent(c)) {
            if (root.editorOf(c) !== "")
                return "options";
            return root.hasOwnWindow(c) ? "settings" : "";
        }
        return "use";
    }

    function actionText(action) {
        switch (action) {
        case "use": return I18n.tr("Use");
        case "update": return I18n.tr("Update");
        case "options": return I18n.tr("Options");
        case "settings": return I18n.tr("Settings");
        case "remove": return I18n.tr("Remove");
        }
        return "";
    }

    readonly property string galleryName: root.mode === "subshells" ? I18n.tr("Your subshells") : I18n.tr("Your bars")
    function applyNote(error) {
        return I18n.tr("The bar did not switch: %1. Your choice is saved; the bar that was running stays until it works.")
            .arg(error.replace(/^shells commit( prune)?:\s*/, "").replace(/[.\s]+$/, ""));
    }

    readonly property var tiles: root.cards.map(c => {
        var action = root.actionOf(c);
        return {
            id: c.id,
            title: c.name,
            status: c.unstable ? I18n.tr("%1, unstable version").arg(root.statusOf(c)) : root.statusOf(c),
            resource: c.resourceTier,
            source: c.art,
            current: root.isCurrent(c),
            unavailable: root.blockedReason(c),
            busy: root.busyId === c.id,
            action: action,
            actionText: root.actionText(action),
            actionKind: action === "update" ? "line" : "tonal"
        };
    })

    // barStyle, then shells commit; a full desktop through shells apply
    function use(id) {
        var c = root.card(id);
        if (!root.wearable(c) || root.isCurrent(c) || root.busyId !== "")
            return;
        if (root.mode === "subshells" && !c.componentsOnly) {
            root.bundleError = "";
            root.busyId = c.id;
            root.busyVerb = "apply";
            var life = root.life;
            Changes.run(["ryoku-shell", "shells", "apply", c.id], function (ok, out, err, code) {
                if (life.alive) {
                    root.busyId = "";
                    root.busyVerb = "";
                    root.bundleError = ok ? "" : err.trim();
                    root.refresh();
                }
            });
            return;
        }
        Changes.set(root.styleBind, c.id, "Bar style", "bar", I18n.tr("Now using %1").arg(c.name));
    }

    // an update of an item installed in parts refetches only those. A stable computer
    // asks first when the item has only an unstable version, and never updates unasked
    function update(id) {
        var c = root.card(id);
        if (c && c.unstable) {
            if (Changes.confirm)
                Changes.confirm({
                    title: I18n.tr("Update %1 to an unstable version?").arg(c.name),
                    text: I18n.tr("%1 has no stable version yet. Its newest version has not been reviewed for the stable channel and can break your desktop.").arg(c.name),
                    actionText: I18n.tr("Update"),
                    destructive: false
                }, () => root.store(id, "update", []));
            return;
        }
        root.store(id, "update", []);
    }

    // drops the named parts of an item installed in parts, keeping what its other parts need
    function remove(id, parts) {
        if (Array.isArray(parts) && parts.length > 0)
            root.store(id, "remove", parts);
    }

    function retry() {
        var f = root.failed;
        if (!f)
            return;
        if (f.verb === "remove")
            root.remove(f.id, f.part ? [f.part] : []);
        else
            root.update(f.id);
    }

    function store(id, verb, parts) {
        var c = root.card(id);
        if (!c || root.busyId !== "")
            return;
        var named = Array.isArray(parts) ? parts : [];
        root.failed = null;
        root.stopped = null;
        root.cancelling = false;
        root.busyId = id;
        root.busyVerb = verb;
        root.busyPart = named.length === 1 ? named[0] : "";
        var life = root.life;
        var finish = Running.finish;
        var run = { id: id, verb: verb, part: root.busyPart, proc: null, started: Date.now(), over: false };
        // a missing ryostore ends in an error at once instead of a tile busy forever
        run.proc = Changes.run(Parts.storeCommand(verb, c.category, c.id, named, c.installedParts), function (ok, out, err, code) {
            run.over = true;
            finish(run);
            if (life.alive)
                root.stored(ok, err, code);
        });
        if (run.over)
            return;
        Running.start(run);
        root.storeProc = run.proc;
        slowTimer.interval = 10000;
        slowTimer.restart();
    }

    function stored(ok, err, code) {
        root.storeProc = null;
        if (root.cancelling)
            root.stopped = { id: root.busyId, verb: root.busyVerb, part: root.busyPart };
        else if (!ok)
            root.failed = { id: root.busyId, verb: root.busyVerb, part: root.busyPart, message: err.trim(), missing: code === -1 };
        slowTimer.stop();
        root.slow = false;
        root.cancelling = false;
        root.busyId = "";
        root.busyVerb = "";
        root.busyPart = "";
        root.refresh();
    }

    function cancel() {
        if (!root.storeProc || !root.storeProc.running)
            return;
        root.cancelling = true;
        root.storeProc.signal(15);
    }

    function openOwnWindow(c) {
        if (!root.hasOwnWindow(c))
            return;
        Spawn.run(root.ownWindowCommand(c));
    }

    function ownWindowCommand(c) {
        var args = Array.isArray(c.settings.args) ? c.settings.args.map(String) : [];
        return ["ryoku-shell", "ipc", "call", String(c.settings.ipc), String(c.settings.call)].concat(args);
    }

    function refresh() {
        subshellsRead.running = true;
    }

    ShellIndexFile { id: indexFile }

    Process {
        id: subshellsRead
        command: ["ryostore", "catalog", "--category", "subshells", "--installed"]
        running: true
        onExited: code => {
            if (code === 0) return;
            var errors = Object.assign({}, root.sourceErrors);
            errors.subshells = I18n.tr("Pictures and updates for your subshells could not be read. Try again.");
            root.sourceErrors = errors;
        }
        stdout: StdioCollector {
            onStreamFinished: root.subshells = root.catalogueCards(this.text, "subshells")
        }
    }

    Timer {
        id: slowTimer
        interval: 10000
        onTriggered: root.slow = root.storeProc !== null
    }
}
