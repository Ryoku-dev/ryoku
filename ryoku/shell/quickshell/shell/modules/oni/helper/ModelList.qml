pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "look"

// The grouped model list the chip opens: Auto and Oni's own first, then the
// Gate's models by class, then what runs on this computer
Bubble {
    id: root
    // [{ title, rows: [{ id, name, note, oni, letter, tint, chosen }] }]
    property var groups: []
    property string cursor: ""
    property bool ring: false
    property real maxHeight: 100000
    signal pick(string id)

    readonly property var ids: {
        const out = [];
        for (let g = 0; g < root.groups.length; ++g)
            for (let r = 0; r < root.groups[g].rows.length; ++r) out.push(root.groups[g].rows[r].id);
        return out;
    }
    readonly property real fullHeight: col.implicitHeight + Math.round(12 * root.s)
    width: Math.round(268 * root.s)
    height: Math.min(root.fullHeight, root.maxHeight)

    function move(by) {
        if (!root.ids.length) return;
        let i = root.ids.indexOf(root.cursor);
        i = i < 0 ? (by > 0 ? 0 : root.ids.length - 1) : (i + by + root.ids.length) % root.ids.length;
        root.cursor = root.ids[i];
        root.ring = true;
    }
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Down || k === Qt.Key_Tab) { root.move(1); return true; }
        if (k === Qt.Key_Up || k === Qt.Key_Backtab) { root.move(-1); return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) {
            if (root.ids.indexOf(root.cursor) >= 0) root.pick(root.cursor);
            return true;
        }
        return false;
    }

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
            Repeater {
                model: root.groups
                delegate: Column {
                    id: grp
                    required property var modelData
                    required property int index
                    width: col.width
                    Item {
                        visible: grp.index > 0
                        width: parent.width
                        height: Math.round(9 * root.s)
                        Rule { anchors.centerIn: parent; width: parent.width - Math.round(16 * root.s) }
                    }
                    Micro {
                        x: Math.round(10 * root.s)
                        height: Math.round(22 * root.s)
                        verticalAlignment: Text.AlignVCenter
                        text: grp.modelData.title
                    }
                    Repeater {
                        model: grp.modelData.rows
                        delegate: Shape {
                            id: r
                            required property var modelData
                            readonly property bool cur: r.modelData.id === root.cursor
                            width: col.width
                            height: Math.round(34 * root.s)
                            cutSize: Look.cutRow
                            fill: r.cur ? Look.cursorRow : "transparent"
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
                            Avatar {
                                x: Math.round(9 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                oni: !!r.modelData.oni
                                letter: r.modelData.letter || ""
                                tint: r.modelData.tint ? Lithic[r.modelData.tint] : Lithic.lapis
                                box: 20
                            }
                            Text2 {
                                x: Math.round(38 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.min(implicitWidth, note.x - x - Math.round(8 * root.s))
                                text: r.modelData.name
                                px: 13
                                w: Font.Medium
                                color: r.cur ? Look.cursorInk : Lithic.fg
                            }
                            Text2 {
                                id: note
                                anchors.right: chk.left
                                anchors.rightMargin: Math.round(8 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                text: r.modelData.note || ""
                                px: 11
                                color: Lithic.fg3
                            }
                            Symbol {
                                id: chk
                                anchors.right: parent.right
                                anchors.rightMargin: Math.round(8 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                width: Math.round(18 * root.s)
                                name: "check"
                                size: 17
                                opacity: r.modelData.chosen ? 1 : 0
                                ink: Look.pinInk
                            }
                            FocusRing {
                                anchors.fill: parent
                                anchors.margins: -outset
                                keyboardFocusVisible: root.ring && r.cur
                                cut: Look.cutRow
                            }
                        }
                    }
                }
            }
        }
    }
}
