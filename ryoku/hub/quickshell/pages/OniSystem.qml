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

    function refresh() {
        if (root.visible && !CardAccount.busy)
            CardAccount.refresh();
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

    SettingsPage {
        id: page
        anchors.fill: parent
        hub: root.hub
        pageId: "oni-system"
        schema: root.schema
        slabBodies: ({ harnesses: harnesses, intelligence: intelligence, connection: connection, privacy: privacy })
    }
    Component { id: harnesses; OniHarnesses { host: root } }
    Component { id: intelligence; OniProwl {} }
    Component { id: connection; OniConnection {} }
    Component {
        id: privacy
        Column {
            width: parent.width
            spacing: LithicTokens.space.s3
            Label {
                width: parent.width
                text: I18n.tr("Oni gathers context locally. The selected harness sends your requests and any context it receives to its configured model or provider.")
                typeRole: "body"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                text: I18n.tr("Desktop control can capture the visible screen and send its contents to your harness. It can also type, click and operate other applications as your user.")
                typeRole: "detail"
                inkRole: "fg2"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
}
