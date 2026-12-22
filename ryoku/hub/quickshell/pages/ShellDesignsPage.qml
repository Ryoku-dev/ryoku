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
import "../registry/registry.js" as Registry
import "../schema/parts.js" as PartsSchema
import "../schema/ItemSchemas.js" as ItemSchemas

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

    // the settings the one in use declares are drawn here, in place of the options section
    readonly property var ownSchema: root.editor === "" && root.active
        ? ItemSchemas.schemas(choices.index).find(s => s.item === root.active.id && s.embedded.length === 0) || null : null
    readonly property string optionsSection: root.ownSchema ? root.ownSchema.sections[0].id : "options"

    readonly property var ownWindowRows: root.ownWindow ? [{
        id: "own-settings-open", section: root.ownSchema ? root.ownSchema.sections[root.ownSchema.sections.length - 1].id : "options",
        label: root.ownSchema ? "More settings" : "Open its settings",
        detail: root.ownSchema ? I18n.tr("Opens the settings window %1 draws itself").arg(root.activeName)
            : I18n.tr("%1 keeps its options in a window of its own").arg(root.activeName),
        control: "handoff", command: choices.ownWindowCommand(root.active), actionText: "Open"
    }] : []

    readonly property var schema: ({
        title: root.pageSchema.title,
        lead: root.pageSchema.lead,
        sections: root.ownSchema ? root.pageSchema.sections.reduce((all, s) =>
            all.concat(s.id === "options" ? root.ownSchema.sections : [s]), []) : root.pageSchema.sections,
        related: root.pageSchema.related,
        rows: root.pageSchema.rows.filter(r => r.template !== true && (!r.editor || r.editor === root.editor))
            .concat(root.displayRows)
            .concat(root.ownSchema ? root.ownSchema.rows : [])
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
        var section = row ? row.section : rowId;
        var at = root.sectionIndex(section === "options" ? root.optionsSection : section);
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
        else if (action === "update")
            choices.update(id);
        else if (action === "options" || (action === "settings" && root.ownSchema && c.id === root.active.id))
            page.chooseSection(root.sectionIndex(root.optionsSection));
        else if (action === "settings")
            choices.openOwnWindow(c);
    }

    // the parts the style in use brings, by kind, each with the page that chooses it
    readonly property var parts: {
        if (!root.active)
            return [];
        var record = ShellIndex.item(choices.index, root.active.id);
        var provides = record && record.provides ? record.provides : root.active.provides || {};
        // its settings are drawn above, so they are not a part to choose
        return Object.keys(provides).filter(id => id !== "settings" || !root.ownSchema).map(id => {
            var kind = ShellIndex.kind(choices.index, id);
            var rows = Array.isArray(provides[id]) ? provides[id] : [];
            return !kind || rows.length === 0 ? null : {
                kind: kind,
                names: rows.map(r => typeof r === "string" ? r : String(r.name || r.id)).join(", ")
            };
        }).filter(p => p !== null).sort((a, b) => String(a.kind.title).localeCompare(String(b.kind.title)));
    }

    function openPart(kind) {
        var target = Registry.kindPage(kind);
        root.hub.navigate(target, target === "parts" ? PartsSchema.rowId(kind) : "");
    }

    // installed items that bring presets
    readonly property var presetItems: ShellIndex.items(choices.index, ["subshells"])
        .filter(item => item.provides && Array.isArray(item.provides.preset) && item.provides.preset.length > 0)

    ShellCatalog { id: choices; mode: root.mode }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: root.pageId
        schema: root.schema
        stateLine: root.stateLine
        bodies: ({ style: galleryBody, parts: partsBody, presets: presetsBody })
        footers: ({ options: !root.ownWindow && !root.ownSchema ? noOptionsBody : null })
        onLayoutChanged: {
            if (root.pendingRow !== "") {
                var id = root.pendingRow;
                root.pendingRow = "";
                Qt.callLater(root.focusRow, id);
            }
        }
    }

    // the user's own look a theme apply kept, read while the presets can show it
    Loader {
        id: lookLoader
        active: root.mode === "subshells"
        sourceComponent: LookSnapshot {}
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
        Column {
            spacing: LithicTokens.space.s3

            Label {
                width: parent.width
                visible: root.parts.length === 0
                text: I18n.tr("%1 brings no parts of its own. Every part of your desktop stays as you chose it.").arg(root.activeName)
                typeRole: "detail"
                inkRole: "fg3"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            Slab {
                width: parent.width
                visible: root.parts.length > 0
                Column {
                    width: parent.width

                    Repeater {
                        model: root.parts
                        delegate: HandoffRow {
                            required property var modelData
                            required property int index
                            width: parent.width
                            first: index === 0
                            glyph: "arrow_forward"
                            text: I18n.tr(String(modelData.kind.title || modelData.kind.id))
                            detail: I18n.tr("Brings %1").arg(modelData.names)
                            onTriggered: root.openPart(modelData.kind)
                        }
                    }
                }
            }
        }
    }

    Component {
        id: presetsBody
        Column {
            spacing: LithicTokens.space.s4

            LookRestore {
                width: parent.width
                look: lookLoader.item
                index: choices.index
            }

            Label {
                width: parent.width
                visible: root.presetItems.length === 0
                text: I18n.tr("None of your subshells brings presets.")
                typeRole: "detail"
                inkRole: "fg3"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }

            Repeater {
                model: root.presetItems
                delegate: PresetGroup {
                    required property var modelData
                    width: parent.width
                    item: modelData
                    overlayParent: root.hub.overlayItem
                    look: lookLoader.item
                    viewport: page.flickable
                    givenIndex: choices.index
                }
            }
        }
    }
}
