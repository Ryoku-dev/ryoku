import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../Singletons"

// the designs one surface can wear: Ryoku's own first, then those installed from a Ryostore
// category; use and update, with Undo and a stoppable slow update
Item {
    id: root

    // Ryostore category ("notifications", "osds", "sidebars", ...) and the shell.json key that wears it
    required property string category
    required property string settingKey
    required property string changeLabel
    property string pageId: ""
    // the Undo notice after a switch; %1 is the design's name
    property string useNotice: I18n.tr("Now using %1")
    // a moving picture of Ryoku's own design at work, played on its tile, when the page has one
    property url shippedArt: ""

    property var catalogue: []
    property string busyId: ""
    property string busyVerb: ""
    property var failed: null
    // the update Cancel stopped: { id, verb }
    property var stopped: null
    property bool cancelling: false
    // a slow update shows its progress and a way to stop it
    property bool slow: false

    readonly property var bind: ({ store: "settings", key: root.settingKey, fallback: "ryoku" })
    readonly property string active: String(Changes.value(root.bind) || "ryoku")
    readonly property var shipped: ({
        id: "ryoku", name: "Ryoku", summary: I18n.tr("The look that comes with Ryoku"),
        art: root.shippedArt.toString(), animated: root.shippedArt.toString() !== "",
        installed: true, source: "shipped", version: "", installedVersion: "", updateAvailable: false,
        unavailable: false, unavailableEdition: false, unavailableReason: "", requiredWindowManager: "",
        downloadPaused: false, downloadPauseReason: ""
    })
    readonly property var cards: root.cardModel()
    readonly property var activeCard: root.card(root.active) || root.shipped

    function tierOf(v) {
        v = String(v || "").toLowerCase();
        return v === "light" || v === "standard" || v === "heavy" ? v : "";
    }

    function catalogueCards(text) {
        try {
            var catalog = JSON.parse(text || "{}");
            return (catalog.items || []).filter(item => item.category === root.category && item.installed === true).map(item => ({
                id: item.id,
                name: item.name || item.id,
                summary: item.summary || item.description || "",
                art: item.art || "",
                resourceTier: root.tierOf(item.metadata && item.metadata.resourceTier),
                installed: true,
                source: item.metadata && item.metadata.shipped === true ? "shipped" : "store",
                version: item.version || "",
                installedVersion: item.installedVersion || "",
                updateAvailable: item.updateAvailable === true,
                unavailable: item.unavailable === true,
                unavailableEdition: item.unavailableEdition === true,
                unavailableReason: item.unavailableReason || "",
                requiredWindowManager: item.requiredWindowManager || "",
                downloadPaused: item.downloadPaused === true,
                downloadPauseReason: item.downloadPauseReason || "",
                official: item.official,
                upstreamTracked: item.upstreamTracked === true
            }));
        } catch (e) {
            return [];
        }
    }

    // fixed order, never by use: Ryoku's own, then the installed ones A to Z
    function cardModel() {
        return [root.shipped].concat(root.catalogue.filter(c => c.id !== "ryoku").sort((a, b) => a.name.localeCompare(b.name)));
    }

    function card(id) {
        for (var i = 0; i < root.cards.length; i++)
            if (root.cards[i].id === id)
                return root.cards[i];
        return null;
    }

    function wearable(c) {
        return !!c && c.installed && !c.unavailable;
    }

    function updatable(c) {
        return !!c && c.installed && c.updateAvailable && c.version.length > 0 && !c.unavailable && !c.downloadPaused;
    }

    function blockedReason(c) {
        if (!c || !c.unavailable)
            return "";
        if (c.unavailableEdition)
            return I18n.tr("Not available on this system");
        var wm = String(c.requiredWindowManager || "");
        return wm.length > 0 ? I18n.tr("Needs %1").arg(wm.charAt(0).toUpperCase() + wm.slice(1)) : I18n.tr("Cannot run here");
    }

    function statusOf(c) {
        if (root.busyId === c.id)
            return I18n.tr("Updating");
        if (c.id === root.active && root.wearable(c))
            return I18n.tr("In use");
        if (root.updatable(c))
            return I18n.tr("Update available");
        if (c.source === "shipped")
            return I18n.tr("Comes with Ryoku");
        return I18n.tr("Installed");
    }

    function actionOf(c) {
        if (root.busyId !== "" || root.blockedReason(c) !== "")
            return "";
        if (c.id === root.active && root.wearable(c))
            return root.updatable(c) ? "update" : "";
        if (root.updatable(c))
            return "update";
        return "use";
    }

    function actionText(action) {
        switch (action) {
        case "use": return I18n.tr("Use");
        case "update": return I18n.tr("Update");
        }
        return "";
    }

    readonly property var tiles: root.cards.map(c => {
        var action = root.actionOf(c);
        return {
            id: c.id,
            title: c.name,
            status: root.statusOf(c),
            resource: c.resourceTier || "",
            source: c.art,
            animated: c.animated === true,
            current: c.id === root.active && root.wearable(c),
            unavailable: root.blockedReason(c),
            busy: root.busyId === c.id,
            action: action,
            actionText: root.actionText(action),
            actionKind: action === "use" ? "tonal" : "line"
        };
    })

    function describe(c) {
        if (!c)
            return "";
        var parts = [];
        if (c.summary)
            parts.push(c.summary);
        var blocked = root.blockedReason(c);
        if (c.unavailable && c.unavailableReason)
            parts.push(I18n.tr(c.unavailableReason));
        else if (blocked !== "")
            parts.push(blocked);
        if (root.updatable(c))
            parts.push(I18n.tr("Version %1 is installed and %2 is ready").arg(c.installedVersion).arg(c.version));
        else if (c.source !== "shipped" && c.installedVersion)
            parts.push(I18n.tr("Version %1 from Ryostore").arg(c.installedVersion));
        // two sentences, so a summary that starts with a capital ("The look…") reads right
        return I18n.tr("%1. %2.").arg(c.name).arg(parts.filter(p => p.length > 0).map(p => p.replace(/[.\s]+$/, "")).join(". "));
    }

    function act(id, action) {
        if (action === "use")
            root.use(id);
        else if (action === "update")
            root.update(id);
    }

    function use(id) {
        var c = root.card(id);
        if (!root.wearable(c) || id === root.active)
            return;
        Changes.set(root.bind, id, root.changeLabel, root.pageId, root.useNotice.arg(c.name));
    }

    // the update runs through Changes, so a missing ryostore is reported (code -1) and the
    // update carries on when the page closes
    property var updateProc: null
    function update(id) {
        var c = root.card(id);
        if (!c || root.busyId !== "")
            return;
        root.failed = null;
        root.stopped = null;
        root.cancelling = false;
        root.busyId = id;
        root.busyVerb = "update";
        slowTimer.restart();
        var shelf = root;
        root.updateProc = Changes.run(["ryostore", "install", root.category, id], function (ok, out, err, code) {
            // the page may have closed while it ran
            if (!shelf)
                return;
            shelf.updateProc = null;
            if (shelf.cancelling)
                shelf.stopped = { id: shelf.busyId, verb: shelf.busyVerb };
            else if (!ok)
                shelf.failed = { id: shelf.busyId, verb: shelf.busyVerb, message: err.trim(), missing: code === -1 };
            slowTimer.stop();
            shelf.slow = false;
            shelf.cancelling = false;
            shelf.busyId = "";
            shelf.busyVerb = "";
            shelf.refresh();
        });
    }

    function cancel() {
        if (!root.updateProc || !root.updateProc.running)
            return;
        root.cancelling = true;
        root.updateProc.signal(15);
    }

    function refresh() {
        catalogueRead.running = true;
    }

    Process {
        id: catalogueRead
        command: ["ryostore", "catalog", "--category", root.category, "--installed"]
        running: true
        stdout: StdioCollector {
            onStreamFinished: root.catalogue = root.catalogueCards(this.text)
        }
    }

    Timer {
        id: slowTimer
        interval: 10000
        onTriggered: root.slow = !!root.updateProc && root.updateProc.running
    }
}
