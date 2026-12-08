pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"
import "languages.js" as Languages

// A list beside a menu row: the languages (recent first, then all, with a
// filter typing goes to), the tones, or the voices
Bubble {
    id: root
    property string kind: "language"      // language | plain
    property var recent: []               // language names, most recent first
    property string chosen: ""
    property var items: []                // plain: [{ id, name, native }]
    property string cursor: ""
    property bool ring: false
    property real maxHeight: 100000
    signal pick(string id)

    readonly property var lists: root.kind === "language" ? Languages.lists(root.recent, filter.text, root.chosen) : ({ recent: [], all: [] })
    readonly property var flat: {
        if (root.kind !== "language")
            return root.items.map(i => Object.assign({ chosen: i.id === root.chosen }, i));
        return root.lists.recent.concat(root.lists.all);
    }
    readonly property real fullHeight: col.implicitHeight + Math.round(12 * root.s)
    width: Math.round(248 * root.s)
    height: Math.min(root.fullHeight, root.maxHeight)

    function move(by) {
        const ids = root.flat.map(i => i.id);
        if (!ids.length) return;
        let i = ids.indexOf(root.cursor);
        i = i < 0 ? (by > 0 ? 0 : ids.length - 1) : (i + by + ids.length) % ids.length;
        root.cursor = ids[i];
        root.ring = true;
        const it = rows.itemFor(root.cursor);
        if (it) {
            const p = it.mapToItem(col, 0, 0);
            if (p.y < flick.contentY) flick.contentY = p.y;
            else if (p.y + it.height > flick.contentY + flick.height) flick.contentY = p.y + it.height - flick.height;
        }
    }
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Down || k === Qt.Key_Tab) { root.move(1); return true; }
        if (k === Qt.Key_Up || k === Qt.Key_Backtab) { root.move(-1); return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter) {
            const id = root.flat.some(i => i.id === root.cursor) ? root.cursor : (root.flat.length ? root.flat[0].id : "");
            if (id) root.pick(id);
            return true;
        }
        if (root.kind === "language" && event.text.length > 0 && event.text.charCodeAt(0) >= 32) {
            filter.insert(filter.cursorPosition, event.text);
            return true;
        }
        if (root.kind === "language" && k === Qt.Key_Backspace) {
            if (filter.text.length) filter.remove(filter.text.length - 1, filter.text.length);
            return true;
        }
        return false;
    }
    onFlatChanged: if (root.flat.length && !root.flat.some(i => i.id === root.cursor)) root.cursor = root.flat[0].id

    Flickable {
        id: flick
        x: Math.round(6 * root.s)
        y: Math.round(6 * root.s)
        width: root.width - Math.round(12 * root.s)
        height: root.height - Math.round(12 * root.s)
        contentWidth: width
        contentHeight: col.implicitHeight
        clip: root.fullHeight > root.maxHeight
        interactive: root.fullHeight > root.maxHeight
        boundsBehavior: Flickable.StopAtBounds
        Column {
            id: col
            width: flick.width
            Shape {
                visible: root.kind === "language"
                width: parent.width
                height: Math.round(34 * root.s)
                cutSize: Look.cutRow
                fill: Look.well
                strokeColor: Look.wellStroke
                strokeWidth: Look.wellLined ? 1 : 0
                Symbol { x: Math.round(9 * root.s); anchors.verticalCenter: parent.verticalCenter; name: "search"; size: 17; ink: Lithic.fg3 }
                TextInput {
                    id: filter
                    x: Math.round(34 * root.s)
                    width: parent.width - x - Math.round(8 * root.s)
                    anchors.verticalCenter: parent.verticalCenter
                    color: Lithic.fg
                    selectionColor: Lithic.alpha(Lithic.sel, 0.35)
                    font.family: Look.sans
                    font.pixelSize: Math.round(13 * root.s)
                    renderType: Text.NativeRendering
                    clip: true
                    Text2 {
                        visible: filter.text.length === 0
                        anchors.verticalCenter: parent.verticalCenter
                        text: I18n.tr("Find a language")
                        px: 13
                        color: Lithic.fg3
                    }
                }
            }
            Item { visible: root.kind === "language"; width: 1; height: Math.round(6 * root.s) }
            Micro {
                visible: root.kind === "language" && root.lists.recent.length > 0
                x: Math.round(10 * root.s)
                height: Math.round(22 * root.s)
                verticalAlignment: Text.AlignVCenter
                text: I18n.tr("Recent")
            }
            Repeater { model: root.kind === "language" ? root.lists.recent : root.flat; delegate: row }
            Item {
                visible: root.kind === "language" && root.lists.recent.length > 0 && root.lists.all.length > 0
                width: parent.width
                height: Math.round(9 * root.s)
                Rule { anchors.centerIn: parent; width: parent.width - Math.round(16 * root.s) }
            }
            Micro {
                visible: root.kind === "language" && root.lists.all.length > 0
                x: Math.round(10 * root.s)
                height: Math.round(22 * root.s)
                verticalAlignment: Text.AlignVCenter
                text: I18n.tr("All languages")
            }
            Repeater { model: root.kind === "language" ? root.lists.all : []; delegate: row }
            Text2 {
                visible: root.flat.length === 0
                x: Math.round(10 * root.s)
                height: Math.round(32 * root.s)
                verticalAlignment: Text.AlignVCenter
                text: I18n.tr("No language matches")
                px: 13
                color: Lithic.fg3
            }
        }
    }
    QtObject {
        id: rows
        property var made: ({})
        function itemFor(id) { return rows.made[id] || null; }
    }
    Component {
        id: row
        Shape {
            id: r
            required property var modelData
            readonly property bool cur: r.modelData.id === root.cursor
            width: col.width
            height: Math.round(32 * root.s)
            cutSize: Look.cutRow
            fill: r.cur ? Look.cursorRow : "transparent"
            Component.onCompleted: rows.made[r.modelData.id] = r
            Accessible.role: Accessible.MenuItem
            Accessible.name: r.modelData.name
            Accessible.onPressAction: root.pick(r.modelData.id)
            MouseArea {
                anchors.fill: parent
                hoverEnabled: true
                cursorShape: Qt.PointingHandCursor
                onContainsMouseChanged: if (containsMouse) { root.cursor = r.modelData.id; root.ring = false; }
                onClicked: root.pick(r.modelData.id)
            }
            Row {
                x: Math.round(10 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                spacing: Math.round(7 * root.s)
                Text2 { anchors.baseline: nat.baseline; text: r.modelData.name; px: 13; color: r.cur ? Look.cursorInk : Lithic.fg }
                Text2 { id: nat; visible: !!r.modelData.native && r.modelData.native !== r.modelData.name; text: r.modelData.native || ""; px: 12; color: Lithic.fg3 }
            }
            Symbol {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(9 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                visible: !!r.modelData.chosen
                name: "check"
                size: 17
                ink: Look.pinInk
            }
        }
    }
}
