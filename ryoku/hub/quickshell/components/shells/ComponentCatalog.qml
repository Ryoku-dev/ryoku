import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"
import "../../ShellIndex.js" as ShellIndex
import "components.js" as Parts

Item {
    id: root
    required property string kind
    readonly property string mode: kind
    readonly property var index: packages.index
    readonly property var local: ShellIndex.contributions(index, kind)
    readonly property var cards: Parts.cards(packages.allCards, local, kind)
    readonly property var bind: kind === "dock"
        ? ({store: "settings", key: "dock.design", fallback: "ryoku"})
        : ({store: "launcher", key: "variant"})
    readonly property string selected: String(Changes.value(bind) || "")
    readonly property string active: {
        var current = cards.find(c => c.componentId === selected && c.componentInstalled);
        return current ? current.id : "";
    }
    readonly property string busyId: componentForOwner(packages.busyId)
    readonly property string busyVerb: packages.busyVerb
    readonly property bool slow: packages.slow
    readonly property var failed: mappedRun(packages.failed)
    readonly property var stopped: mappedRun(packages.stopped)
    readonly property string applyError: Changes.error(bind)
    readonly property string catalogError: packages.catalogError
    readonly property bool loading: packages.loading
    readonly property var tiles: cards.map(c => {
        var action = root.actionOf(c);
        return {id:c.id, title:c.name, status:root.statusOf(c), source:c.art, resource:c.resourceTier || "",
            current:root.isCurrent(c), unavailable:root.blockedReason(c), busy:c.ownerId === packages.busyId,
            action:action, actionText:root.actionText(action), actionKind:action === "use" ? "tonal" : "line"};
    })

    function card(id) { return cards.find(c => c.id === id) || null; }
    function componentForOwner(id) {
        var c = cards.find(c => c.ownerId === id);
        return c ? c.id : "";
    }
    function mappedRun(run) {
        return run ? Object.assign({}, run, {id:componentForOwner(run.id)}) : null;
    }
    function wearable(c) { return !!c && c.componentInstalled && !c.unavailable; }
    function updatable(c) { return packages.updatable(c); }
    function isCurrent(c) { return wearable(c) && c.componentId === selected; }
    function blockedReason(c) {
        return c ? packages.blockedReason(Object.assign({}, c, {installed:c.componentInstalled})) : "";
    }
    function actionOf(c) {
        if (!c || packages.busyId || blockedReason(c)) return "";
        if (updatable(c)) return "update";
        if (wearable(c)) return isCurrent(c) ? "" : "use";
        return c.installed ? "" : "install";
    }
    function statusOf(c) {
        if (packages.busyId === c.ownerId) return packages.busyVerb === "update" ? I18n.tr("Updating") : I18n.tr("Installing");
        if (isCurrent(c)) return I18n.tr("In use");
        if (updatable(c)) return I18n.tr("Update available");
        return wearable(c) ? I18n.tr("Installed") : I18n.tr("Available in RyoStore");
    }
    function actionText(action) { return packages.actionText(action); }
    function screenshots(c) { return c ? c.screenshots || [] : []; }
    function install(id, verb) {
        var c = card(id);
        if (c && !blockedReason(c)) packages.install(c.ownerId, verb);
    }
    function use(id) {
        var c = card(id);
        if (wearable(c)) Changes.set(bind, c.componentId,
            kind === "dock" ? "Dock design" : "App launcher", kind === "dock" ? "dock" : "launcher",
            I18n.tr("Now using %1").arg(c.name));
    }
    function cancel() { packages.cancel(); }
    function refresh() { packages.refresh(); }

    ShellCatalog { id: packages }
}
