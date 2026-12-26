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
    property bool ryoni: false
    property bool helper: false

    function focusRow(id) {
        page.focusRow(id);
    }

    function look() {
        Changes.run(["sh", "-c", "command -v ryoku-ryoni; command -v oni-helper"], function(ok, out) {
            root.ryoni = out.indexOf("/ryoku-ryoni") >= 0;
            root.helper = out.indexOf("/oni-helper") >= 0;
            root.loaded = true;
        }, { timeout: 3000 });
    }
    Component.onCompleted: root.look()
    // back from Ryoni, where the button that installs it is
    readonly property bool windowActive: Window.active
    onWindowActiveChanged: if (root.windowActive) root.look()

    readonly property var schema: ({
        title: Schema.title, lead: Schema.lead, sections: Schema.sections, related: Schema.related,
        rows: !root.loaded ? [] : Schema.rows.map(r => Object.assign({}, r, Schema.state(root.ryoni, root.helper)))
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
