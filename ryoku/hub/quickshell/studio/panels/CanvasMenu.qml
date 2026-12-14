import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// the right-click menu on the card: what can be done with the chosen layers, or with the card
// when nothing is under the pointer
Item {
    id: root
    property var project: null
    property var clipboard: null

    readonly property var chosen: root.project && root.project.data ? root.project.selected.map(id => root.project.layer(id)).filter(l => !!l) : []
    readonly property var ids: root.chosen.map(l => l.id)
    readonly property bool grouped: root.chosen.some(l => l.group !== "")
    readonly property var entries: root.chosen.length === 0 ? [
        { label: I18n.tr("Paste"), glyph: "content_paste", shortcut: "Ctrl V", run: () => root.clipboard.paste() },
        { label: I18n.tr("Choose everything"), glyph: "select_all", shortcut: "Ctrl A", run: () => root.project.select(root.project.data.layers.filter(l => l.visible && !l.locked).map(l => l.id)) }
    ] : [
        { label: I18n.tr("Copy"), glyph: "content_copy", shortcut: "Ctrl C", run: () => root.clipboard.copy() },
        { label: I18n.tr("Paste"), glyph: "content_paste", shortcut: "Ctrl V", run: () => root.clipboard.paste() },
        { label: I18n.tr("Duplicate"), glyph: "control_point_duplicate", shortcut: "Ctrl D", run: () => root.project.duplicate(root.ids) },
        { divider: true },
        { label: I18n.tr("Bring to the front"), glyph: "flip_to_front", shortcut: "Ctrl ]", run: () => root.project.order(root.ids, "front") },
        { label: I18n.tr("Forward"), glyph: "arrow_upward", shortcut: "]", run: () => root.project.order(root.ids, "forward") },
        { label: I18n.tr("Backward"), glyph: "arrow_downward", shortcut: "[", run: () => root.project.order(root.ids, "backward") },
        { label: I18n.tr("Send to the back"), glyph: "flip_to_back", shortcut: "Ctrl [", run: () => root.project.order(root.ids, "back") },
        { divider: true },
        root.grouped ? { label: I18n.tr("Ungroup"), glyph: "call_split", shortcut: "Ctrl Shift G", run: () => root.project.ungroup(root.ids) }
                     : { label: I18n.tr("Group"), glyph: "join", shortcut: "Ctrl G", disabled: root.chosen.length < 2, run: () => root.project.group(root.ids) },
        { label: I18n.tr("Lock in place"), glyph: "lock", run: () => root.project.updateMany(root.ids, { locked: true }) },
        { label: I18n.tr("Hide"), glyph: "visibility_off", run: () => root.project.updateMany(root.ids, { visible: false }) },
        { divider: true },
        { label: I18n.tr("Delete"), glyph: "delete", shortcut: "Del", danger: true, run: () => root.project.remove(root.ids) }
    ]

    function popup(x, y) {
        spot.x = x;
        spot.y = y;
        menu.focusedIndex = -1;
        pop.open();
    }

    anchors.fill: parent
    Item {
        id: spot
        width: 1
        height: 1
    }
    Popover {
        id: pop
        parent: root
        anchorItem: spot
        Menu {
            id: menu
            focus: true
            menuWidth: 290
            items: root.entries
            onTriggered: index => {
                var entry = root.entries[index];
                pop.close();
                entry.run();
            }
        }
    }
}
