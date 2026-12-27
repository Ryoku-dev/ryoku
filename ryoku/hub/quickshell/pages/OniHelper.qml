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
    property bool known: false
    property bool ryoni: false
    property bool helper: false
    // the system's name where Ryoni has no package
    property string system: ""

    function focusRow(id) {
        page.focusRow(id);
    }

    // a look that failed says nothing about what is installed: what an earlier one
    // found stays, and it looks again
    function look() {
        Changes.run(["sh", "-c", "for name in ryoku-ryoni oni-helper pacman xbps-install rpm dnf dnf5; do command -v $name; done; true"], function(ok, out) {
            if (ok) {
                root.ryoni = out.indexOf("/ryoku-ryoni") >= 0;
                root.helper = out.indexOf("/oni-helper") >= 0;
                root.system = Schema.without(out);
                root.known = true;
            } else {
                again.restart();
            }
            root.loaded = true;
        }, { timeout: 3000 });
    }
    Timer { id: again; interval: 5000; onTriggered: root.look() }
    Component.onCompleted: root.look()
    // back from Ryoni, where the button that installs it is
    readonly property bool windowActive: Window.active
    onWindowActiveChanged: if (root.windowActive) root.look()

    readonly property var schema: ({
        title: Schema.title, lead: Schema.lead, sections: Schema.sections, related: Schema.related,
        rows: !root.loaded ? [] : Schema.rows.map(r => Object.assign({}, r, root.known ? Schema.state(root.ryoni, root.helper, root.system) : Schema.unknown))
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
