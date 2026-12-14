import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/shells"
import "../schema/parts.js" as Schema
import "../ShellIndex.js" as ShellIndex

// Desktop parts: every component kind no other page draws, one shelf each,
// from the kinds table in the shells index
Item {
    id: root

    required property var hub
    property string pendingRow: ""

    // one catalogue read for every shelf on the page
    ShellCatalog { id: catalogue }

    readonly property var full: Schema.schema(catalogue.index)
    readonly property var schema: ({
        title: root.full.title,
        lead: root.full.lead,
        sections: root.full.sections,
        related: root.full.related,
        rows: root.full.rows.filter(r => r.template !== true)
    })
    readonly property var bodies: {
        var out = {};
        root.full.sections.filter(s => s.id !== "more").forEach(s => out[s.id] = shelfBody);
        return out;
    }

    readonly property string stateLine: {
        var kinds = Schema.kinds(catalogue.index);
        if (kinds.length === 0)
            return I18n.tr("The list of parts comes with your installed subshells. It shows once Ryostore has read them.");
        var chosen = kinds.filter(k => {
            var bind = ShellIndex.bindOf(k);
            var value = bind ? String(Changes.value(bind) || "") : "";
            return value !== "" && value !== String(k.builtin || "");
        }).length;
        return chosen === 0 ? I18n.tr("Every part is Ryoku's own.")
            : I18n.tr("%1 of %2 parts come from subshells.").arg(chosen).arg(kinds.length);
    }

    function sectionIndex(id) {
        for (var i = 0; i < page.layout.length; i++)
            if (page.layout[i].id === id)
                return i;
        return -1;
    }

    // the page draws each kind's shelf, so a search lands on the kind's section;
    // a kind the index has not listed yet waits for it
    function focusRow(rowId) {
        if (!rowId)
            return;
        var row = root.full.rows.find(r => r.id === rowId);
        var at = root.sectionIndex(row ? row.section : rowId);
        if (at < 0) {
            root.pendingRow = rowId;
            return;
        }
        root.pendingRow = "";
        page.chooseSection(at);
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "parts"
        schema: root.schema
        stateLine: root.stateLine
        bodies: root.bodies
        onLayoutChanged: {
            if (root.pendingRow !== "")
                Qt.callLater(root.focusRow, root.pendingRow);
        }
    }

    Component {
        id: shelfBody
        ComponentDesignShelf {
            // the section this shelf sits in names its kind
            kind: {
                for (var p = parent; p; p = p.parent)
                    if (p.sid !== undefined)
                        return String(p.sid);
                return "";
            }
            headed: false
            packages: catalogue
            overlayParent: root.hub.overlayItem
        }
    }
}
