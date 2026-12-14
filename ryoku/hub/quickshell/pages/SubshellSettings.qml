import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import ".."
import "../Singletons"
import "../components"
import "../components/shells"
import "../ShellIndex.js" as ShellIndex
import "../schema/ItemSchemas.js" as ItemSchemas

// Every installed subshell that brings settings, each opening a page drawn from what it declares
// (ItemSchemas.js). A subshell with a settings window of its own keeps a way to open it while it
// is in use. Everything comes from the shells index; no item is named here.
Item {
    id: root

    required property var hub
    readonly property string pageId: "subshell-settings"
    // the item whose page is open, "" for the list
    property string openItem: ""
    // a search landing waiting for the index or the item's page
    property string pendingRow: ""
    property bool syncAsked: false

    readonly property var index: shells.index
    readonly property var itemSchemas: ItemSchemas.schemas(root.index)
    readonly property var openSchema: root.itemSchemas.find(s => s.item === root.openItem) || null

    // the subshell in use; an older setup names it only through its bar
    readonly property string selectedSubshell: {
        Settings.revision;
        var explicit = String(Settings.get("subshell") || "");
        if (explicit)
            return explicit;
        var legacy = ShellIndex.item(root.index, String(Settings.get("barStyle") || "") || root.index.fallback);
        return legacy && legacy.category === "subshells" && !legacy.subshellEntry && !legacy.componentsOnly && !legacy.standaloneBar
            ? legacy.id : "";
    }

    Component.onCompleted: Changes.ensureStore("items", Qt.resolvedUrl("../components/shells/ItemStore.qml"))

    // the places this item has settings saved in now; empty while it runs on its defaults
    function savedBinds(record) {
        return ItemSchemas.ownBinds(root.index, record).filter(bind => {
            var v = Changes.value(bind);
            return v !== undefined && v !== null && (typeof v !== "object" || Object.keys(v).length > 0);
        });
    }

    // only this item's own settings, as one change that Undo puts back
    function resetItem(item) {
        var record = ShellIndex.item(root.index, item);
        if (record)
            Changes.setMany(root.savedBinds(record).map(bind => ({ bind: bind, after: undefined })), root.pageId,
                            String(record.name || record.id), I18n.tr("Reset to defaults"));
    }

    // the item's own settings window, opened over its IPC, only while the item is in use when it asks so
    function ownWindow(record) {
        var s = record && record.settings ? record.settings : null;
        if (!s || String(s.ipc || "") === "" || String(s.call || "") === "")
            return null;
        if (s.requiresSubshell && root.selectedSubshell !== record.id)
            return null;
        var args = Array.isArray(s.args) ? s.args.map(String) : [];
        return ["ryoku-shell", "ipc", "call", String(s.ipc), String(s.call)].concat(args);
    }

    // installed by Ryostore and bringing settings, but not in the index yet: listed, and the index is asked for
    readonly property var unread: {
        var known = {};
        ShellIndex.items(root.index, ["subshells"]).forEach(r => known[r.id] = true);
        return (catalogue.subshells || []).filter(it => it && it.installed === true && !known[it.id]
            && it.provides && Array.isArray(it.provides.settings) && it.provides.settings.length > 0);
    }
    onUnreadChanged: {
        if (root.unread.length > 0 && !root.syncAsked) {
            root.syncAsked = true;
            shells.requestSync();
        }
    }

    readonly property var schema: {
        var sections = [], rows = [];
        ShellIndex.items(root.index, ["subshells"]).slice().sort((a, b) => String(a.name || a.id).localeCompare(String(b.name || b.id)))
            .forEach(record => {
                var own = root.itemSchemas.find(s => s.item === record.id);
                var window = root.ownWindow(record);
                var saved = root.savedBinds(record).length > 0;
                if (!own && !window && !saved)
                    return;
                var name = String(record.name || record.id);
                var sid = "item:" + record.id;
                sections.push({ id: sid, title: name });
                if (own)
                    rows.push({ id: sid + "/open", section: sid, label: "Settings", item: record.id, itemName: name,
                                detail: String(record.summary || ""), control: "custom", component: openControl,
                                keywords: [name] });
                if (window)
                    rows.push({ id: sid + "/window", section: sid, label: "Its own settings window",
                                detail: "Opens the settings window this subshell draws itself", control: "action",
                                command: window, actionText: "Open", keywords: [name] });
                if (saved)
                    rows.push({ id: sid + "/reset", section: sid, label: "Reset to defaults", item: record.id, itemName: name,
                                detail: "Puts back only this subshell's own settings. Your other subshells and settings stay as they are.",
                                control: "custom", component: resetControl, keywords: [name, "reset", "default", "start over"] });
            });
        root.unread.forEach(it => {
            var sid = "item:" + it.id;
            sections.push({ id: sid, title: String(it.name || it.id) });
            rows.push({ id: sid + "/open", section: sid, label: "Settings",
                        detail: "Its settings show here once Ryoku has read the subshell" });
        });
        sections.push({ id: "more", title: "More subshells" });
        rows.push({ id: "browse-store", section: "more", label: "Get more subshells",
                    detail: "Find them in Ryostore; their settings show here once you have them", control: "handoff",
                    command: ["ryostore", "open", "subshells"], actionText: "Open Ryostore", keywords: ["store", "ryostore"] });
        return { title: ItemSchemas.title, lead: ItemSchemas.lead, related: ItemSchemas.related, sections: sections, rows: rows };
    }

    function open(item) {
        root.openItem = item;
    }

    // the frame's Back closes an item's page before leaving this one
    function back() {
        if (root.openItem === "")
            return false;
        root.openItem = "";
        return true;
    }

    // choosing the page again returns to the list
    function reset() {
        root.pendingRow = "";
        root.openItem = "";
    }

    // a row of an item's page opens that page and lands there; "item:<id>" alone (Super+. for a
    // subshell without a window of its own) opens that item's page, or lands on its section when
    // it brings no page; anything else lands on the list
    function focusRow(rowId) {
        if (!rowId)
            return;
        var named = /^item:([^/]+)$/.exec(rowId);
        if (named) {
            var wanted = named[1];
            if (root.itemSchemas.some(s => s.item === wanted)) {
                root.pendingRow = "";
                landWait.stop();
                root.openItem = wanted;
                return;
            }
            if (!ShellIndex.item(root.index, wanted)) {
                // not read yet: it opens once the index lists it, or the list shows after a moment
                root.pendingRow = rowId;
                landWait.restart();
                return;
            }
        }
        var owner = ItemSchemas.owner(root.index, rowId);
        if (owner === "" && rowId.indexOf("item:") !== 0 && rowId !== "browse-store" && rowId !== "more") {
            // the index has not loaded yet; it lands once it has, or on the list after a moment
            root.pendingRow = rowId;
            landWait.restart();
            return;
        }
        root.pendingRow = "";
        landWait.stop();
        if (owner === "") {
            root.openItem = "";
            list.focusRow(rowId);
            return;
        }
        if (root.openItem === owner && detail.item && detail.item.layout.length > 0) {
            detail.item.focusRow(rowId);
            return;
        }
        root.openItem = owner;
        root.pendingRow = rowId;
    }

    Connections {
        target: shells
        function onIndexChanged() {
            if (root.pendingRow !== "" && !detail.item)
                Qt.callLater(root.focusRow, root.pendingRow);
            // an item that left the index closes its page
            if (root.openItem !== "" && !root.openSchema)
                root.openItem = "";
        }
    }
    Timer {
        id: landWait
        interval: 2500
        onTriggered: {
            var id = root.pendingRow;
            root.pendingRow = "";
            if (id !== "" && !detail.item)
                list.focusRow(id);
        }
    }
    Connections {
        target: detail.item
        function onLayoutChanged() {
            if (root.pendingRow !== "" && detail.item.layout.length > 0) {
                var id = root.pendingRow;
                root.pendingRow = "";
                Qt.callLater(detail.item.focusRow, id);
            }
        }
    }

    ShellIndexFile { id: shells }
    ShellPreviews { id: catalogue }

    SettingsPage {
        id: list
        anchors.fill: parent
        visible: root.openItem === ""
        hub: root.hub
        pageId: root.pageId
        schema: root.schema
    }

    Item {
        anchors.fill: parent
        visible: root.openItem !== ""
        opacity: visible ? 1 : 0
        ChiselNumberBehavior on opacity { duration: Lithic.style.motion.select }

        Plaque {
            id: backPlaque
            x: detail.item ? detail.item.columnX : 0
            kind: "quiet"
            small: true
            glyph: "arrow_back"
            text: I18n.tr("Subshell settings")
            onClicked: root.back()
        }

        Loader {
            id: detail
            anchors.top: backPlaque.bottom
            anchors.topMargin: LithicTokens.space.s3
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.bottom: parent.bottom
            active: root.openSchema !== null
            sourceComponent: ItemSettingsPage {
                hub: root.hub
                pageId: root.pageId
                schema: root.openSchema
                shellRoot: shells.shellRoot
            }
        }
    }

    Component {
        id: resetControl
        Plaque {
            property var row: null
            kind: "quiet"
            small: true
            glyph: "restart_alt"
            text: I18n.tr("Reset")
            accessibleName: row ? I18n.tr("Reset the settings of %1").arg(row.itemName) : ""
            function activate() {
                if (row)
                    root.resetItem(row.item);
            }
            onClicked: activate()
        }
    }

    Component {
        id: openControl
        Plaque {
            property var row: null
            kind: "quiet"
            small: true
            glyph: "arrow_forward"
            text: I18n.tr("Open")
            accessibleName: row ? I18n.tr("Open the settings of %1").arg(row.itemName) : ""
            function activate() {
                if (row)
                    root.open(row.item);
            }
            onClicked: activate()
        }
    }
}
