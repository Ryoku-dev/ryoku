pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Lithic
import "bots.js" as Bots

// The inbox and every bot, one under the other. The open one is marked, where
// its page shows beside the list.
Item {
    id: root

    required property var source
    required property string current
    property bool marked: true
    property real now: 0
    property real gutter: 0
    property alias header: bots.header
    signal selected(string id)

    readonly property real unit: Lithic.scaleOf(root)
    readonly property var rows: [{ id: Bots.HOME, waiting: source?.needs.length ?? 0 }].concat(source?.fleet ?? [])

    // what stands over the list arrives late and changes; the list keeps to its
    // top until the reader moves it
    property bool resting: true

    function takeFocus() {
        resting = current === Bots.HOME;
        bots.currentItem?.forceActiveFocus();
        toTop();
    }

    function toTop() {
        if (resting)
            bots.contentY = bots.originY - bots.topMargin;
    }

    // step moves the keyboard along the list; Enter opens what it rests on
    function step(delta) {
        let at = bots.currentIndex;
        for (let i = 0; i < bots.count; i++) {
            if (bots.itemAtIndex(i)?.activeFocus)
                at = i + delta;
        }
        at = Math.max(0, Math.min(bots.count - 1, at));
        resting = false;
        bots.positionViewAtIndex(at, ListView.Contain);
        bots.itemAtIndex(at)?.forceActiveFocus(Qt.TabFocusReason);
    }

    function neighbour(delta) {
        const at = rows.findIndex(row => row.id === current) + delta;
        return rows[Math.max(0, Math.min(rows.length - 1, at))].id;
    }

    ListView {
        id: bots
        anchors.fill: parent
        anchors.leftMargin: root.gutter
        anchors.rightMargin: root.gutter
        topMargin: LithicTokens.space.s3 * root.unit
        bottomMargin: topMargin
        spacing: LithicTokens.space.s1 * root.unit
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        model: ScriptModel {
            values: root.rows
            objectProp: "id"
        }
        currentIndex: root.rows.findIndex(row => row.id === root.current)
        keyNavigationEnabled: false
        highlightFollowsCurrentItem: false
        onCurrentIndexChanged: if (root.marked && currentIndex > 0) positionViewAtIndex(currentIndex, ListView.Contain)
        onMovementStarted: root.resting = false
        onOriginYChanged: Qt.callLater(root.toTop)

        highlight: LiquidMark {
            visible: root.marked
            key: bots.currentIndex
            targetX: bots.currentItem?.x ?? 0
            targetY: bots.currentItem?.y ?? 0
            targetWidth: bots.currentItem?.width ?? 0
            targetHeight: bots.currentItem?.height ?? 0
            fill: Lithic.container
            part: "row"
            z: -1
        }

        delegate: BotRow {
            required property var modelData
            required property int index

            width: bots.width
            bot: modelData
            selected: root.marked && modelData.id === root.current
            now: root.now
            onClicked: root.selected(modelData.id)
            onActiveFocusChanged: if (activeFocus && !root.resting) bots.positionViewAtIndex(index, ListView.Contain)
        }
    }
    ScrollRail {
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.right: parent.right
        width: implicitWidth
        flickable: bots
    }
}
