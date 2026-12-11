pragma ComponentBehavior: Bound

import QtQuick
import Ryoku.Ui.Singletons
import "../../lib/search.js" as Search
import "model.js" as Model

Item {
    id: root

    property var memory: null
    property var downloads: null
    property bool current: false
    property bool searching: false
    property int selectedIndex: 0
    property int revision: 0
    property alias contexts: contexts
    readonly property var figure: ({ text: I18n.tr("Demo · no execution"), value: -1, tone: "" })
    readonly property var lit: null

    // Source outlives the section, so changing Kit tabs never discards a draft.
    ListModel {
        id: contexts
    }

    Component.onCompleted: contexts.append(Model.initialContexts(Date.now()))

    function seen() {}

    function indexOf(id) {
        for (let i = 0; i < contexts.count; ++i) {
            if (contexts.get(i).contextId === id)
                return i;
        }
        return 0;
    }

    function addContext(name, purpose) {
        if (name.trim() === "")
            return "";
        const id = "draft:" + contexts.count;
        contexts.append(Model.createContext(id, name, purpose));
        root.revision++;
        return id;
    }

    function updateContext(index, patch) {
        if (index < 0 || index >= contexts.count)
            return I18n.tr("Choose a bot to edit.");
        const error = Model.updateContext(contexts.get(index), patch, Date.now());
        if (error === "")
            root.revision++;
        return error;
    }

    function setDraft(index, text) {
        if (index >= 0 && index < contexts.count)
            contexts.setProperty(index, "draft", text);
    }

    function tasksFor(index) {
        return index >= 0 && index < contexts.count ? Model.tasksFor(contexts.get(index)) : [];
    }

    function searchAll(query) {
        const entries = [];
        for (let i = 0; i < contexts.count; ++i) {
            const context = contexts.get(i);
            entries.push({ id: context.contextId, title: context.name, glyph: context.glyph,
                subtitle: (context.demo ? I18n.tr("Demo") : I18n.tr("Local draft")) + " · "
                    + (context.purpose || I18n.tr("Local bot draft")) });
        }
        return Search.listRows(entries, query, function(context) {
            return { id: context.id, glyph: context.glyph, title: context.title, subtitle: context.subtitle,
                texts: [I18n.tr("Bots"), I18n.tr("Chat")], open: { page: context.id } };
        });
    }
}
