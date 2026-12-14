import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../../Singletons"

// Every subshell's own settings, as the Changes store "items": key "<item>/<dotted key>" ("<item>/"
// is the whole file, and writing nothing there empties it) reads
// and writes ~/.config/ryoku/subshells/<item>/settings.json, the file the item watches. Each
// item's file opens the first time one of its keys is read, and saves atomically like the
// launcher's (LauncherStore): writes made in one tick go out as one save of the whole file
QtObject {
    id: store

    readonly property string root: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryoku/subshells"
    // item -> its parsed file
    property var data: ({})
    // item -> { view, jobs, queued, saving, changed }; bookkeeping only, never bound
    property var files: ({})
    // saves queued or in flight, over every item; the quit waits for them (Changes.unsettled)
    property int pending: 0
    readonly property bool unsettled: store.pending > 0

    function valid(item) {
        return /^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(item) && item.indexOf("..") < 0;
    }

    function split(key) {
        var text = String(key || "");
        var at = text.indexOf("/");
        return at > 0 ? { item: text.slice(0, at), key: text.slice(at + 1) } : { item: "", key: "" };
    }

    function open(item) {
        if (store.files[item] || !store.valid(item))
            return store.files[item] || null;
        var file = { view: null, jobs: [], queued: false, saving: 0, changed: false };
        store.files[item] = file;
        file.view = fileComponent.createObject(store, { item: item, path: store.root + "/" + item + "/settings.json" });
        return file;
    }

    // a binding reads before the file is open: it opens after the binding, which reads again once it loads
    property var opening: []
    function read(key) {
        var k = store.split(key);
        if (!store.files[k.item]) {
            if (store.valid(k.item) && store.opening.indexOf(k.item) < 0) {
                store.opening.push(k.item);
                Qt.callLater(store.openQueued);
            }
            return undefined;
        }
        return k.key === "" ? store.data[k.item] : Changes.pathGet(store.data[k.item] || {}, k.key);
    }
    function openQueued() {
        var items = store.opening;
        store.opening = [];
        items.forEach(store.open);
    }

    function values(item) {
        return store.data[item] || ({});
    }

    function unset(obj, path) {
        var parts = path.split("."), cur = obj;
        for (var i = 0; i < parts.length - 1; i++) {
            if (typeof cur[parts[i]] !== "object" || cur[parts[i]] === null)
                return;
            cur = cur[parts[i]];
        }
        delete cur[parts[parts.length - 1]];
    }

    function write(key, v, done) {
        var k = store.split(key);
        var file = store.open(k.item);
        if (!file) {
            done(false, I18n.tr("This setting has no place to be saved."));
            return;
        }
        var next = Changes.clone(store.data[k.item] || {});
        if (k.key === "")
            next = Changes.clone(v) || {};
        else if (v === undefined)
            store.unset(next, k.key);
        else
            Changes.pathSet(next, k.key, Changes.clone(v));
        var all = Object.assign({}, store.data);
        all[k.item] = next;
        store.data = all;
        Changes.touch();
        file.jobs.push(done);
        if (!file.queued) {
            file.queued = true;
            store.pending++;
            // one call for every item written this tick: Qt.callLater keeps only the
            // last arguments of a function queued twice, so it carries none
            Qt.callLater(store.flush);
        }
    }

    // sends every item with writes waiting; the quit path (Changes.flush) calls it too
    function flush() {
        for (var item in store.files) {
            if (store.files[item].queued)
                store.save(item);
        }
    }

    function save(item) {
        var file = store.files[item];
        file.queued = false;
        var jobs = file.jobs;
        file.jobs = [];
        if (jobs.length === 0) {
            store.pending--;
            return;
        }
        file.saving++;
        Changes.writeText(file.view, JSON.stringify(store.data[item] || {}, null, 2) + "\n", function (ok, error) {
            file.saving--;
            store.pending--;
            var why = ok ? "" : I18n.tr("Could not save this subshell's settings. Check that your settings folder can be written, then try again.");
            jobs.forEach(done => done(ok, why));
            store.reloadIfChanged(item);
        });
    }

    // an edit from outside (the item itself, a restore) is read once the Hub's own saves have landed
    function reloadIfChanged(item) {
        var file = store.files[item];
        if (!file.changed || file.saving > 0 || file.queued)
            return;
        file.changed = false;
        file.view.reload();
    }

    function parse(item, text) {
        var parsed = {};
        try {
            var o = JSON.parse(text || "{}");
            parsed = o && typeof o === "object" && !Array.isArray(o) ? o : {};
        } catch (e) {
            parsed = {};
        }
        var all = Object.assign({}, store.data);
        all[item] = parsed;
        store.data = all;
        Changes.touch();
    }

    property Component fileComponent: Component {
        FileView {
            id: file
            required property string item
            blockLoading: true
            watchChanges: true
            printErrors: false
            atomicWrites: true
            onFileChanged: {
                store.files[file.item].changed = true;
                store.reloadIfChanged(file.item);
            }
            onLoaded: store.parse(file.item, file.text())
            onLoadFailed: store.parse(file.item, "")
        }
    }

    Component.onCompleted: Changes.registerStore("items", store)
}
