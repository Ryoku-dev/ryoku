pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Lithic
import Ryoku.Ui.Singletons

ColumnLayout {
    id: root

    required property real s
    required property var source
    required property real now
    required property bool workspaceAvailable
    signal selected(int index)
    signal workspaceRequested()

    spacing: LithicTokens.space.s2 * s

    function takeFocus() {
        (bots.currentItem || workspace).forceActiveFocus();
    }

    RowLayout {
        Layout.fillWidth: true
        spacing: LithicTokens.space.s2 * root.s

        Label {
            Layout.fillWidth: true
            text: I18n.tr("Fleet")
            typeRole: "group"
        }

        Plaque {
            id: workspace
            kind: "quiet"
            small: true
            glyph: "open_in_new"
            text: root.workspaceAvailable ? I18n.tr("Open Ryoni") : I18n.tr("Installed apps")
            onClicked: root.workspaceRequested()
        }
    }

    Label {
        visible: bots.count === 0 && !root.source?.failure
        Layout.fillWidth: true
        inkRole: "fg2"
        wrapMode: Text.Wrap
        text: root.workspaceAvailable ? I18n.tr("Create a bot in Ryoni to start chatting.") : I18n.tr("Install Ryoni from Installed apps to chat with your bots.")
    }

    Item {
        Layout.fillWidth: true
        Layout.fillHeight: true
        Layout.minimumHeight: 0
        Layout.preferredHeight: bots.contentHeight
        Layout.maximumHeight: bots.contentHeight

        ListView {
            id: bots
            anchors.fill: parent
            spacing: LithicTokens.space.s1 * root.s
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: root.source?.contexts ?? null
            currentIndex: root.source?.selectedIndex ?? -1
            keyNavigationEnabled: false
            highlightFollowsCurrentItem: false

            onCurrentIndexChanged: {
                if (currentIndex >= 0)
                    positionViewAtIndex(currentIndex, ListView.Contain);
            }

            highlight: LiquidMark {
                key: bots.currentIndex
                targetX: bots.currentItem?.x ?? 0
                targetY: bots.currentItem?.y ?? 0
                targetWidth: bots.currentItem?.width ?? 0
                targetHeight: bots.currentItem?.height ?? 0
                fill: Lithic.container
                z: -1
            }

            delegate: BotRow {
                id: row
                required property int index
                required property string purpose
                required property bool scheduleEnabled
                required property double nextCheckAt
                readonly property int remaining: Math.max(0, Math.ceil((nextCheckAt - root.now) / 1000))
                width: bots.width - (bots.contentHeight > bots.height ? LithicTokens.space.s2 * root.s : 0)
                selected: index === root.source?.selectedIndex
                description: purpose
                detail: !scheduleEnabled ? "" : remaining === 0 ? I18n.tr("Due")
                    : I18n.tr("%1 min").arg(Math.ceil(remaining / 60))
                onClicked: root.selected(index)
                onActiveFocusChanged: if (activeFocus) bots.positionViewAtIndex(index, ListView.Contain)
            }
        }

        ScrollRail {
            anchors.top: bots.top
            anchors.bottom: bots.bottom
            anchors.right: bots.right
            width: implicitWidth
            flickable: bots
        }
    }

    Item { Layout.fillHeight: true }
}
