import QtQuick
import "../../Singletons"
import "anim.js" as Anim

// one window-manager animation as a Changes value, so each has its own undo,
// changed mark and reset; the writes land in the desktop store's list of them
QtObject {
    id: store

    // the desktop store key of the list, set by the page
    property string itemsKey: ""
    readonly property var itemsBind: ({ store: "desktop", key: store.itemsKey })

    function listed(list, leaf) {
        for (var i = 0; i < (list || []).length; i++)
            if (list[i] && list[i].leaf === leaf)
                return list[i];
        return null;
    }

    function defaultsOf(leaf) {
        if (store.itemsKey === "" || !Changes.desktopDefaultsReady)
            return null;
        return store.listed(Changes.pathGet(Changes.desktopDefaults, Changes.storePath(store.itemsKey)), leaf);
    }

    function shape(leaf, it) {
        return Anim.leafShape(leaf, it);
    }

    function read(leaf) {
        if (store.itemsKey === "")
            return undefined;
        var it = store.listed(Changes.value(store.itemsBind), leaf) || store.defaultsOf(leaf);
        return it ? store.shape(leaf, it) : undefined;
    }

    // an animation with no entry of its own follows the preset; null is that
    // state, so undoing a first edit or a reset drops the entry instead of
    // pinning what the preset happened to run
    function changeValue(leaf, v, before) {
        return before && !store.listed(Changes.value(store.itemsBind), leaf) ? null : v;
    }

    function write(leaf, v, done) {
        const arr = (Changes.value(store.itemsBind) || []).filter(it => !it || it.leaf !== leaf);
        if (v !== null && v !== undefined) {
            const next = store.shape(leaf, v);
            const at = (Changes.value(store.itemsBind) || []).findIndex(it => it && it.leaf === leaf);
            arr.splice(at >= 0 ? at : arr.length, 0, next);
        }
        Changes.desktopEdit(store.itemsBind, arr, "", "animations");
        // the failure belongs to this row, not to the list's desktop row
        Changes.afterDesktopSave(function (ok, error) {
            if (!ok && Changes.error(store.itemsBind) !== "")
                Changes.setError(store.itemsBind, "");
            done(ok, error);
        });
    }

    // the defaults are what the window manager ran when read, so take them again
    // after a reload changed it: a preset switch, or a save of these animations
    function refresh() {
        if (store.itemsKey !== "")
            Changes.refreshDesktopDefaults(store.itemsKey.replace(/\.items$/, ""));
    }
    readonly property string committed: store.itemsKey === "" || !Changes.desktopReady ? ""
        : JSON.stringify(Changes.pathGet(Changes.desktopCommitted, Changes.storePath(store.itemsKey)) || [])
    property string seen: ""
    onCommittedChanged: {
        if (store.seen !== "" && store.committed !== "")
            store.refresh();
        store.seen = store.committed;
    }

    Component.onCompleted: Changes.registerStore("anim-leaves", store)
}
