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

    OniStore { id: oniStore }
    function refresh() {
        if (root.visible && !CardAccount.busy)
            CardAccount.refresh();
        if (root.visible)
            oniStore.refresh();
    }
    function revisited() { root.refresh(); }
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
        slabBodies: ({ how: example, connection: connection, privacy: privacy })
    }
    Component { id: example; OniExample {} }
    Component { id: connection; OniConnection { store: oniStore } }
    Component {
        id: privacy
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3
            Label {
                width: parent.width
                text: I18n.tr("When you choose an action, Oni sends the selected text or image to Ryoku's AI service. Machine questions also send command output, which can include file names and other private information.")
                typeRole: "body"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                text: I18n.tr("Oni is included with Ryoku Ember. Usage is limited each billing period; there are no extra usage charges.")
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
