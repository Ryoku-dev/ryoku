import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/desktop-dock"
import "../components/shells"
import "../schema/desktop-dock.js" as Schema
import ".."

// Desktop editor hand-offs, widgets per display and the reload cover.
Item {
    id: root

    required property var hub
    property string pendingRow: ""
    property Item reloadBody: null

    function screenRow(screen) {
        var name = String(screen.name || "");
        var model = String(screen.model || "");
        var label = model.length > 0 ? model : name;
        return {
            id: "show-widgets-" + name, section: "widgets", label: label,
            changeLabel: I18n.tr("Widgets on %1").arg(label),
            detail: I18n.tr("%1, %2 × %3").arg(name).arg(screen.width).arg(screen.height),
            control: "toggle", bind: { store: "settings", key: "displays.widgets." + name, fallback: true }, "default": true
        };
    }

    readonly property var displayRows: Quickshell.screens.filter(s => String(s.name || "") !== "").map(s => root.screenRow(s))

    readonly property var schema: ({
        title: Schema.title,
        lead: Schema.lead,
        sections: Schema.sections,
        related: Schema.related,
        rows: Schema.rows.filter(r => r.template !== true)
            .concat(root.displayRows)
    })

    readonly property string stateLine: {
        var off = root.displayRows.filter(r => Changes.value(r.bind) === false).length;
        var widgets = off === 0 ? I18n.tr("Widgets show on every display.")
            : off === root.displayRows.length ? I18n.tr("Widgets are off on every display.")
            : off === 1 ? I18n.tr("Widgets are off on 1 display.") : I18n.tr("Widgets are off on %1 displays.").arg(off);
        return widgets;
    }

    function own(id) {
        var r = Schema.row(id);
        // the reload rows wait under More options; the sets shelf lands as its section
        return !!r && r.template === true && r.section === "reload";
    }

    function focusRow(rowId) {
        if (String(rowId).indexOf("dock-") === 0) {
            root.hub.navigate("dock", rowId);
            return;
        }
        if (!rowId)
            return;
        if (rowId === "show-widgets") {
            if (root.displayRows.length > 0)
                page.focusRow(root.displayRows[0].id);
            return;
        }
        if (!root.own(rowId)) {
            // a row the page draws itself lands on its section
            var row = Schema.row(rowId);
            page.focusRow(row && row.template === true ? row.section : rowId);
            return;
        }
        root.pendingRow = rowId;
        landRetry.tries = 0;
        landRetry.restart();
    }

    // the reload rows sit under More options; open it, wait for it to unfold, then land
    Timer {
        id: landRetry
        property int tries: 0
        interval: 60
        repeat: true
        onTriggered: {
            var id = root.pendingRow;
            if (root.reloadBody && !root.reloadBody.unfolded) {
                root.reloadBody.openMore();
                interval = Lithic.style.motion.unfold + 40;
                return;
            }
            interval = 60;
            if (page.rowItems[id]) {
                stop();
                root.pendingRow = "";
                page.land(id);
            } else if (++tries > 30) {
                stop();
            }
        }
    }

    Component.onCompleted: {
        Changes.ensureStore("reloadcover", Qt.resolvedUrl("../components/desktop-dock/ReloadCoverStore.qml"));
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "desktop-dock"
        schema: root.schema
        stateLine: root.stateLine
        bodies: ({ sets: setsSection, reload: reloadSection })
    }

    Component {
        id: setsSection
        WidgetSetShelf {
            editorCommand: Schema.editor("widgets")
        }
    }

    Component {
        id: reloadSection
        ReloadCover {
            id: cover
            readonly property bool unfolded: cover.opened
            host: page
            Component.onCompleted: root.reloadBody = cover
            Component.onDestruction: if (root.reloadBody === cover) root.reloadBody = null
        }
    }
}
