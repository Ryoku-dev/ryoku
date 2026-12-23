import QtQuick
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../schema/oni-helper.js" as Schema

// Oni Helper's settings live in Ryoni; this page is the door to them.
Item {
    id: root

    required property var hub
    property bool loaded: false
    property bool ready: false

    function focusRow(id) {
        page.focusRow(id);
    }

    Component.onCompleted: Changes.run(["sh", "-c", "command -v oni-helper && command -v ryoku-ryoni"], function(ok) {
        root.ready = ok;
        root.loaded = true;
    }, { timeout: 3000 })

    readonly property var schema: ({
        title: Schema.title, lead: Schema.lead, sections: Schema.sections, related: Schema.related,
        rows: !root.loaded ? [] : root.ready ? Schema.rows : Schema.rows.map(r => Object.assign({}, r, Schema.missing))
    })

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "oni-helper"
        schema: root.schema
        stateLine: root.loaded ? "" : I18n.tr("Checking Oni Helper…")
    }
}
