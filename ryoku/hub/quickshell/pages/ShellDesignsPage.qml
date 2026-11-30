import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/shells"
import "../schema/bar.js" as Schema
import "../schema/subshells.js" as SubshellSchema
import "../ShellIndex.js" as ShellIndex

// bar styles and complete desktops, where the bar shows, and the options of the one in use
Item {
    id: root

    required property var hub
    property string pageId: "bar"
    property string mode: "bar"
    readonly property var pageSchema: mode === "subshells" ? SubshellSchema : Schema
    property string pendingRow: ""
    // a search landing owns the scroll position, so the gallery leaves it alone
    property bool landed: false

    readonly property var active: choices.activeCard
    readonly property string activeName: root.active ? root.active.name : choices.active
    readonly property string editor: choices.editorOf(root.active)
    readonly property bool ownWindow: root.editor === "" && choices.hasOwnWindow(root.active)

    function screenRow(screen) {
        var name = String(screen.name || "");
        var model = String(screen.model || "");
        var label = model.length > 0 ? model : name;
        return {
            id: "show-bar-" + name, section: "displays", label: label,
            changeLabel: I18n.tr("Bar on %1").arg(label),
            detail: I18n.tr("%1, %2 × %3").arg(name).arg(screen.width).arg(screen.height),
            control: "toggle", bind: { store: "settings", key: "displays.bar." + name, fallback: true }, "default": true
        };
    }

    readonly property var displayRows: Quickshell.screens.filter(s => String(s.name || "") !== "").map(s => root.screenRow(s))

    readonly property var ownWindowRows: root.ownWindow ? [{
        id: "own-settings-open", section: "options", label: "Open its settings",
        detail: I18n.tr("%1 keeps its options in a window of its own").arg(root.activeName),
        control: "handoff", command: choices.ownWindowCommand(root.active), actionText: "Open"
    }] : []

    readonly property var schema: ({
        title: root.pageSchema.title,
        lead: root.pageSchema.lead,
        sections: root.pageSchema.sections,
        related: root.pageSchema.related,
        rows: root.pageSchema.rows.filter(r => r.template !== true && (!r.editor || r.editor === root.editor))
            .concat(root.displayRows)
            .concat(root.ownWindowRows)
    })

    readonly property var stateLine: !root.active ? ""
        : root.mode === "subshells" && root.active.category === "subshells" ? I18n.tr("Selected subshell: %1").arg(root.activeName)
        : I18n.tr("In use: %1").arg(root.activeName)

    function sectionIndex(id) {
        for (var i = 0; i < page.layout.length; i++)
            if (page.layout[i].id === id)
                return i;
        return -1;
    }

    // search lands on drawn rows; a row the page draws itself, or a section named in a deep link, lands on its section
    function focusRow(rowId) {
        if (!rowId)
            return;
        root.landed = true;
        if (page.layout.length === 0) {
            root.pendingRow = rowId;
            return;
        }
        var target = rowId === "show-bar" && root.displayRows.length > 0 ? root.displayRows[0].id : rowId;
        if (page.sectionOfRow(target)) {
            page.focusRow(target);
            return;
        }
        var row = root.pageSchema.rows.find(r => r.id === rowId);
        // a row of the style in use's own options waits a moment for the style's editor to be
        // known (the shells index arrives after the page opens), then lands on its section
        if (row && row.editor && row.editor !== root.editor && !editorWait.over) {
            editorWait.rowId = rowId;
            editorWait.restart();
            return;
        }
        editorWait.over = false;
        var at = root.sectionIndex(row ? row.section : rowId);
        if (at >= 0)
            page.chooseSection(at);
    }
    Timer {
        id: editorWait
        property string rowId: ""
        property bool over: false
        interval: 3000
        onTriggered: {
            editorWait.over = true;
            root.focusRow(editorWait.rowId);
        }
    }
    onEditorChanged: {
        if (editorWait.running) {
            editorWait.stop();
            Qt.callLater(root.focusRow, editorWait.rowId);
        }
    }

    // a card's detail modal: opened by a click or Enter, it shows the style large
    property string detailId: ""
    readonly property var detailCard: choices.card(detailId)
    function openDetail(id) {
        root.detailId = id;
        detailDialog.open();
    }

    ShellDetailDialog {
        id: detailDialog
        parent: root.hub.overlayItem
        card: root.detailCard
        catalog: choices
        onAct: (itemId, action) => root.act(itemId, action)
    }

    function act(id, action) {
        var c = choices.card(id);
        if (!c)
            return;
        if (action === "use")
            choices.use(id);
        else if (action === "install" || action === "update")
            choices.install(id, action);
        else if (action === "settings")
            choices.openOwnWindow(c);
        else if (action === "options")
            page.chooseSection(root.sectionIndex("options"));
    }

    function contributed(kind) {
        var list = ShellIndex.contributions(choices.index, kind);
        return list.map(p => p.name === p.itemName ? p.name : I18n.tr("%1 from %2").arg(p.name).arg(p.itemName)).join(", ");
    }

    function partDetail(lead, kind) {
        var extra = root.contributed(kind);
        return extra.length > 0 ? lead + ". " + I18n.tr("Your styles add: %1").arg(extra) : lead;
    }

    ShellCatalog { id: choices; mode: root.mode }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: root.pageId
        schema: root.schema
        stateLine: root.stateLine
        bodies: ({ style: galleryBody, parts: partsBody })
        footers: ({ options: !root.ownWindow ? noOptionsBody : null })
        onLayoutChanged: {
            if (root.pendingRow !== "") {
                var id = root.pendingRow;
                root.pendingRow = "";
                Qt.callLater(root.focusRow, id);
            }
        }
    }

    Component {
        id: galleryBody
        ShellGallery {
            catalog: choices
            onAct: (itemId, action) => root.act(itemId, action)
            onDetailRequested: itemId => root.openDetail(itemId)
            onRevealActive: (top, bottom) => {
                if (root.landed)
                    return;
                var y0 = mapToItem(page, 0, top).y, y1 = mapToItem(page, 0, bottom).y;
                if (y1 > page.height)
                    page.scrollTo(y0 - (page.height - (y1 - y0)) / 2);
            }
        }
    }

    Component {
        id: noOptionsBody
        Label {
            text: I18n.tr("%1 has no options of its own. Its look follows your colours and the settings on the other pages.").arg(root.activeName)
            typeRole: "detail"
            inkRole: "fg3"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    Component {
        id: partsBody
        Slab {
            Column {
                width: parent.width

                HandoffRow {
                    width: parent.width
                    first: true
                    glyph: "arrow_forward"
                    text: I18n.tr("Dock")
                    detail: root.partDetail(I18n.tr("Choose a dock design in Appearance"), "dock")
                    onTriggered: root.hub.navigate("dock", "dock-design")
                }
                HandoffRow {
                    width: parent.width
                    first: false
                    glyph: "arrow_forward"
                    text: I18n.tr("Desktop widgets")
                    detail: root.partDetail(I18n.tr("Place and arrange widgets on Desktop"), "desktopWidgets")
                    onTriggered: root.hub.navigate("desktop-dock", "edit-widgets")
                }
                HandoffRow {
                    width: parent.width
                    first: false
                    glyph: "arrow_forward"
                    text: I18n.tr("App launcher")
                    detail: root.partDetail(I18n.tr("Choose the launcher and how it looks"), "launcher")
                    onTriggered: root.hub.navigate("launcher", "")
                }
            }
        }
    }
}
