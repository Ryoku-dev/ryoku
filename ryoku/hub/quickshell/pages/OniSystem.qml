pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"
import "../components"
import "../components/oni"
import "../schema/oni-system.js" as Schema

Item {
    id: root
    required property var hub

    readonly property var schema: ({ title: Schema.title, lead: Schema.lead, sections: Schema.sections, rows: Schema.rows, related: Schema.related })

    OniStore { id: oniStore; active: root.visible }
    function refresh() {
        if (root.visible && !CardAccount.busy)
            CardAccount.refresh();
        if (root.visible)
            oniStore.refresh();
    }
    signal refreshHarnesses()
    function revisited() { root.refresh(); root.refreshHarnesses(); }
    function focusRow(rowId) { page.focusRow(rowId); }

    onVisibleChanged: {
        CardAccount.active = root.visible;
        if (root.visible)
            root.refresh();
    }
    readonly property bool windowActive: root.Window.active
    onWindowActiveChanged: if (root.windowActive) root.refresh()
    Component.onCompleted: {
        CardAccount.active = root.visible;
        if (root.visible)
            root.refresh();
    }
    Component.onDestruction: CardAccount.active = false
    Connections {
        target: CardAccount
        function onStatusChanged() { if (root.visible) oniStore.refresh(); }
    }
    Timer {
        interval: 15000
        repeat: true
        running: root.visible && CardAccount.signedIn
        onTriggered: oniStore.refresh()
    }

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "oni-system"
        schema: root.schema
        slabBodies: ({ harnesses: harnesses, connection: connection, privacy: privacy })
    }
    Component { id: harnesses; OniHarnesses { host: root } }
    Component { id: connection; OniConnection { store: oniStore } }
    Component {
        id: privacy
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3
            Label {
                width: parent.width
                text: I18n.tr("When a connected harness requests context, Oni sends the relevant text through your Ryoku Account for classification and, when available, semantic search. Your harness continues to use its own model and credentials.")
                typeRole: "body"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                text: I18n.tr("Context requests require eligible Ryoku Ember access and count toward its usage limit.")
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
