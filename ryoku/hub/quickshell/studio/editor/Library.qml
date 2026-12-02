import QtQuick
import Ryoku.Ui.Singletons

// the shapes and icons that ship with Card Studio, read from ../library/manifest.json
QtObject {
    id: root

    readonly property url manifest: Qt.resolvedUrl("../library/manifest.json")
    property var items: []
    property var sets: []
    property var categories: []
    // ready-made moving pieces: {id, name, item, kind, src, motion}, added as a layer with their motion
    property var animated: []
    property bool ready: false
    property string error: ""

    property var byId: ({})
    property var setsById: ({})

    function load() {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function () {
            if (xhr.readyState !== XMLHttpRequest.DONE)
                return;
            try {
                root.take(JSON.parse(xhr.responseText));
                root.error = "";
            } catch (e) {
                root.error = I18n.tr("The shapes and icons could not be loaded. Reinstall Ryoku, then open Card Studio again.");
            }
            root.ready = true;
        };
        xhr.open("GET", root.manifest);
        xhr.send();
    }

    function take(m) {
        var sets = Array.isArray(m.sets) ? m.sets : [];
        var setsById = {};
        for (var i = 0; i < sets.length; i++)
            setsById[sets[i].id] = sets[i];
        var byId = {};
        var items = (Array.isArray(m.items) ? m.items : []).map(function (it) {
            var set = setsById[it.set] || {};
            var item = {
                id: it.id,
                kind: it.set === "shape" ? "shape" : "icon",
                name: it.name || it.id,
                category: it.category || "",
                tags: Array.isArray(it.tags) ? it.tags : [],
                set: it.set || "",
                author: it.author || set.author || "",
                license: set.license || "",
                file: it.file || "",
                // the text a search looks through, made once
                haystack: [it.name || "", it.id].concat(Array.isArray(it.tags) ? it.tags : []).join(" ").toLowerCase()
            };
            byId[item.id] = item;
            return item;
        });
        var categories = (Array.isArray(m.categories) ? m.categories : []).map(c => ({
            id: c.id,
            name: c.name || c.id,
            label: c.name || c.id
        }));
        var animated = (Array.isArray(m.animated) ? m.animated : []).filter(a => !!byId[a.item]).map(a => ({
            id: a.id,
            name: a.name || byId[a.item].name,
            item: a.item,
            kind: byId[a.item].kind,
            src: a.item,
            motion: Array.isArray(a.motion) ? a.motion : []
        }));
        root.setsById = setsById;
        root.byId = byId;
        root.sets = sets;
        root.categories = categories;
        root.items = items;
        root.animated = animated;
    }

    function item(id) {
        return root.byId[id] || null;
    }

    function url(id) {
        var it = root.byId[id];
        return it && it.file ? Qt.resolvedUrl("../library/" + it.file) : "";
    }

    // every word of text must appear in the item's name, id or tags; names that start with
    // the first word come first. category "" is every category
    function search(text, category) {
        var words = String(text || "").toLowerCase().split(/\s+/).filter(w => w !== "");
        var hits = root.items.filter(function (it) {
            if (category && it.category !== category)
                return false;
            for (var i = 0; i < words.length; i++)
                if (it.haystack.indexOf(words[i]) < 0)
                    return false;
            return true;
        });
        if (words.length === 0)
            return hits;
        var first = words[0];
        var lead = hits.filter(it => it.name.toLowerCase().indexOf(first) === 0);
        return lead.concat(hits.filter(it => it.name.toLowerCase().indexOf(first) !== 0));
    }

    function credit(id) {
        var it = root.byId[id];
        if (!it)
            return "";
        if (it.author === "")
            return I18n.tr("%1, %2").replace("%1", it.name).replace("%2", it.license);
        return I18n.tr("%1 by %2, %3").replace("%1", it.name).replace("%2", it.author).replace("%3", it.license);
    }

    Component.onCompleted: root.load()
}
