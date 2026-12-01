import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../ShellIndex.js" as ShellIndex
import "../../registry/registry.js" as Registry
import "components.js" as Parts

// the parts of one kind every subshell offers; the kind's row in the shells
// index says what it is called and which setting chooses it
Item {
    id: root
    required property string kind
    // a page showing several kinds shares one catalogue read; alone, a catalog reads its own
    property var shared: null
    readonly property var packages: root.shared || own.item
    readonly property string mode: kind
    readonly property var index: root.packages ? root.packages.index : ShellIndex.empty()
    readonly property var row: ShellIndex.kind(index, kind)
    readonly property string title: row ? String(row.title || row.id) : ""
    readonly property string galleryName: I18n.tr("%1 from subshells").arg(I18n.tr(root.title))
    // null for a kind never chosen (a data kind): its parts are installed, never worn
    readonly property var bind: ShellIndex.bindOf(row)
    readonly property string builtin: row ? String(row.builtin || "") : ""
    readonly property string pageId: row ? Registry.kindPage(row) : ""
    readonly property var local: ShellIndex.contributions(index, kind)
    readonly property var cards: Parts.cards(root.packages ? root.packages.allCards : [], local, kind)
    readonly property string selected: bind ? String(Changes.value(bind) || "") : ""
    readonly property string active: {
        var current = cards.find(c => c.componentId === selected && c.componentInstalled);
        return current ? current.id : "";
    }
    readonly property var activeCard: root.card(root.active)
    readonly property string busyId: root.packages ? componentForOwner(root.packages.busyId, root.packages.busyPart) : ""
    readonly property string busyVerb: root.packages ? root.packages.busyVerb : ""
    readonly property bool slow: !!root.packages && root.packages.slow
    readonly property var failed: root.packages ? mappedRun(root.packages.failed) : null
    readonly property var stopped: root.packages ? mappedRun(root.packages.stopped) : null
    readonly property string applyError: bind ? Changes.error(bind) : ""
    readonly property string catalogError: root.packages ? root.packages.catalogError : ""
    readonly property bool loading: !!root.packages && root.packages.loading
    readonly property var tiles: cards.map(c => {
        var action = root.actionOf(c);
        return {id:c.id, title:c.name, status:root.statusOf(c), source:c.art, resource:c.resourceTier || "",
            current:root.isCurrent(c), unavailable:root.blockedReason(c), busy:root.isBusy(c),
            action:action, actionText:root.actionText(action), actionKind:action === "use" ? "tonal" : "line"};
    })

    function card(id) { return cards.find(c => c.id === id) || null; }
    // the card a run stands for: its own part when it named one, else the owner's first
    function componentForOwner(id, part) {
        var c = cards.find(c => c.ownerId === id && !!part && c.partKey === part) || cards.find(c => c.ownerId === id);
        return c ? c.id : "";
    }
    function mappedRun(run) {
        return run ? Object.assign({}, run, {id:componentForOwner(run.id, run.part)}) : null;
    }
    // a run that names a part keeps the owner's other parts idle
    function isBusy(c) {
        var p = root.packages;
        return !!p && !!c && c.ownerId === p.busyId && (!p.busyPart || p.busyPart === c.partKey);
    }
    function wearable(c) { return !!c && c.componentInstalled && !c.unavailable; }
    function updatable(c) { return !!root.packages && root.packages.updatable(c); }
    function isCurrent(c) { return !!bind && wearable(c) && c.componentId === selected; }
    function blockedReason(c) {
        return c && root.packages ? root.packages.blockedReason(Object.assign({}, c, {installed:c.componentInstalled})) : "";
    }
    function removable(c) { return Parts.partRemovable(c) && !isCurrent(c); }
    function stateOf(c) {
        return {busy:!root.packages || !!root.packages.busyId, blocked:blockedReason(c) !== "", updatable:updatable(c),
            wearable:wearable(c), bound:!!bind, current:isCurrent(c)};
    }
    function actionOf(c) { return c ? Parts.partAction(c, stateOf(c)) : ""; }
    function extraActionOf(c) { return c ? Parts.extraPartAction(c, stateOf(c)) : ""; }
    function statusOf(c) {
        if (isBusy(c)) return root.packages.busyText(root.packages.busyVerb);
        if (isCurrent(c)) return I18n.tr("In use");
        if (updatable(c)) return I18n.tr("Update available");
        return wearable(c) ? I18n.tr("Installed") : I18n.tr("Available in RyoStore");
    }
    // what this part alone would download, from the catalogue's parts summary
    function sizeOf(c) { return c && !c.componentInstalled && root.packages ? root.packages.sizeText(c.partBytes) : ""; }
    function actionText(action) { return root.packages ? root.packages.actionText(action) : ""; }
    function applyNote(error) {
        return I18n.tr("%1 did not change: %2. Your choice is saved.").arg(I18n.tr(root.title)).arg(String(error).replace(/[.\s]+$/, ""));
    }
    function screenshots(c) { return c ? c.screenshots || [] : []; }
    function install(id, verb) {
        var c = card(id);
        if (!c || !root.packages || blockedReason(c)) return;
        // an update refetches what the item has installed; an install adds this part alone
        root.packages.install(c.ownerId, verb, verb === "update" ? [] : [c.partKey]);
    }
    function remove(id) {
        var c = card(id);
        if (root.packages && removable(c)) root.packages.remove(c.ownerId, [c.partKey]);
    }
    function retry() { if (root.packages) root.packages.retry(); }
    function use(id) {
        var c = card(id);
        if (bind && wearable(c))
            Changes.set(bind, c.componentId, root.title, root.pageId, I18n.tr("Now using %1").arg(c.name));
    }
    // back to Ryoku's own part, the kind's builtin
    function useBuiltin() {
        if (bind)
            Changes.set(bind, root.builtin, root.title, root.pageId, I18n.tr("%1: back to Ryoku's own").arg(I18n.tr(root.title)));
    }
    function cancel() { if (root.packages) root.packages.cancel(); }
    function refresh() { if (root.packages) root.packages.refresh(); }

    Loader {
        id: own
        active: !root.shared
        sourceComponent: ShellCatalog {}
    }
}
