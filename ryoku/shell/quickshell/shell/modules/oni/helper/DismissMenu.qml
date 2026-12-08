pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// What × offers: hide this once, turn the helper off where you are, or
// everywhere. Each is final on Enter or a click; Settings › Oni Helper lists
// the off sites and apps, with Undo there.
Bubble {
    id: root
    property string site: ""
    property string app: ""
    property string cursor: "here"
    property bool ring: false
    signal pick(string scope)
    readonly property var rows: {
        const out = [{ key: "here", glyph: "visibility_off", text: I18n.tr("Hide for now"), note: I18n.tr("Shows again on your next selection") }];
        if (root.site !== "")
            out.push({ key: "site", glyph: "public_off", text: I18n.tr("Off on %1").arg(root.site), note: I18n.tr("This site only") });
        if (root.app !== "")
            out.push({ key: "app", glyph: "web_asset_off", text: I18n.tr("Off in %1").arg(root.app), note: I18n.tr("Every page and window of this app") });
        out.push({ key: "everywhere", glyph: "block", text: I18n.tr("Off everywhere"), note: I18n.tr("Turn on again in Settings › Oni Helper") });
        return out;
    }
    width: Math.round(300 * root.s)
    height: col.implicitHeight + Math.round(12 * root.s)
    function key(event) {
        const k = event.key;
        const keys = root.rows.map(r => r.key);
        let i = keys.indexOf(root.cursor);
        if (k === Qt.Key_Down || k === Qt.Key_Tab) { root.cursor = keys[(i + 1) % keys.length]; root.ring = true; return true; }
        if (k === Qt.Key_Up || k === Qt.Key_Backtab) { root.cursor = keys[(i - 1 + keys.length) % keys.length]; root.ring = true; return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) { if (i >= 0) root.pick(root.cursor); return true; }
        return false;
    }
    Column {
        id: col
        x: Math.round(6 * root.s)
        y: Math.round(6 * root.s)
        width: parent.width - Math.round(12 * root.s)
        Repeater {
            model: root.rows
            delegate: Shape {
                id: r
                required property var modelData
                readonly property bool cur: r.modelData.key === root.cursor
                width: col.width
                height: Math.round(50 * root.s)
                cutSize: Look.cutRow
                fill: r.cur ? Look.cursorRow : "transparent"
                Behavior on fill { ColorAnimation { duration: Look.dur(r.cur ? Look.hoverInMs : Look.hoverOutMs) } }
                Accessible.role: Accessible.MenuItem
                Accessible.name: r.modelData.text
                Accessible.description: r.modelData.note
                Accessible.onPressAction: root.pick(r.modelData.key)
                MouseArea {
                    anchors.fill: parent
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onContainsMouseChanged: if (containsMouse) { root.cursor = r.modelData.key; root.ring = false; }
                    onClicked: root.pick(r.modelData.key)
                }
                Symbol { x: Math.round(11 * root.s); anchors.verticalCenter: parent.verticalCenter; name: r.modelData.glyph; size: 18; ink: r.cur ? Look.cursorInk : Lithic.fg2 }
                Column {
                    x: Math.round(42 * root.s)
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - x - Math.round(10 * root.s)
                    Text2 { width: parent.width; text: r.modelData.text; px: 14; color: r.cur ? Look.cursorInk : Lithic.fg }
                    Text2 { width: parent.width; text: r.modelData.note; px: 12; color: Lithic.fg3 }
                }
            }
        }
    }
}
