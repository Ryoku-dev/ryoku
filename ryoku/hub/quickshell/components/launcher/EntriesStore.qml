import QtQuick
import Ryoku.Ui.Singletons
import "../../Singletons"

// the launcher entries a person added, as the Changes store "entries": the whole list
// [{ id, name, command, icon, terminal }], which ryoku-hub keeps as .desktop files in
// the person's own applications folder
QtObject {
    id: store

    property var entries: undefined

    function read(key) {
        return store.entries;
    }

    function write(key, v, done) {
        var was = store.entries;
        var next = (v || []).map(e => ({ id: String(e.id), name: String(e.name), command: String(e.command),
                                         icon: String(e.icon || ""), terminal: e.terminal === true }));
        store.entries = next;
        Changes.touch();
        Changes.run(["ryoku-hub", "apps", "entries", "set", JSON.stringify(next)], function (ok) {
            if (!ok) {
                store.entries = was;
                Changes.touch();
            }
            done(ok, ok ? "" : I18n.tr("The launcher entry could not be saved. Check that your applications folder can be written, then press Retry."));
        }, { timeout: 10000 });
    }

    function load() {
        Changes.run(["ryoku-hub", "apps", "entries"], function (ok, out) {
            try {
                var list = JSON.parse(out);
                store.entries = Array.isArray(list) ? list : [];
            } catch (e) {
                store.entries = [];
            }
            Changes.touch();
        }, { timeout: 10000 });
    }

    // an id no entry uses, from the name; the file is named after it
    function newId(name) {
        var base = "ryoku-entry-" + (String(name).toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 60) || "app");
        var used = (store.entries || []).map(e => e.id);
        var id = base;
        for (var n = 2; used.indexOf(id) >= 0; n++)
            id = base + "-" + n;
        return id;
    }

    Component.onCompleted: {
        store.load();
        Changes.registerStore("entries", store);
    }
}
