pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// Every action, unfolded from the pill's ⋮ (or under the composer). Pinned rows
// sit on the pill too. Its foot names who answers (the model chip) and opens
// Settings › Oni Helper. ↑/↓ move with wrap, → opens a row's list, ← closes
// it, Enter runs the row, P pins or unpins it.
Bubble {
    id: root
    // [{ key, glyph, text, value, sub, pinnable, pinned }], "-" keys are dividers
    property var rows: []
    property string cursor: ""
    property bool ring: false
    property string expanded: ""
    property int pinCount: 0
    property string modelName: ""
    property bool modelOni: true
    property string modelLetter: ""
    property bool chipOpen: false
    property bool foot: true
    property real maxHeight: 100000
    signal run(string key)
    signal openList(string key)
    signal closeList()
    signal pin(string key)
    signal chip()
    signal settings()

    readonly property real rowH: Math.round(34 * root.s)
    readonly property real divH: Math.round(9 * root.s)
    readonly property real pad: Math.round(6 * root.s)
    readonly property real footH: root.foot ? Math.round(48 * root.s) : 0
    readonly property real listH: {
        let h = 0;
        for (let i = 0; i < root.rows.length; ++i)
            h += root.rows[i].key === "-" ? root.divH : root.rowH;
        return h;
    }
    readonly property real fullHeight: root.listH + root.pad * 2 + root.footH
    width: Math.round(292 * root.s)
    height: Math.min(root.fullHeight, root.maxHeight)

    readonly property var keys: {
        const out = [];
        for (let i = 0; i < root.rows.length; ++i)
            if (root.rows[i].key !== "-") out.push(root.rows[i].key);
        if (root.foot) out.push("@chip", "@settings");
        return out;
    }
    function rowOf(key) {
        for (let i = 0; i < root.rows.length; ++i)
            if (root.rows[i].key === key) return root.rows[i];
        return null;
    }
    // a row's place in the menu, for the list that opens beside it
    function rowRect(key) {
        let y = root.pad - flick.contentY;
        for (let i = 0; i < root.rows.length; ++i) {
            if (root.rows[i].key === key)
                return Qt.rect(root.pad, y, root.width - root.pad * 2, root.rowH);
            y += root.rows[i].key === "-" ? root.divH : root.rowH;
        }
        return Qt.rect(0, 0, root.width, root.rowH);
    }
    function chipRect() {
        const p = modelChip.mapToItem(root, 0, 0);
        return Qt.rect(p.x, p.y, modelChip.width, modelChip.height);
    }
    function move(by, withFoot) {
        const list = withFoot ? root.keys : root.keys.filter(k => k[0] !== "@");
        if (!list.length) return;
        let i = list.indexOf(root.cursor);
        i = i < 0 ? (by > 0 ? 0 : list.length - 1) : (i + by + list.length) % list.length;
        root.cursor = list[i];
        root.ring = true;
        const r = root.rowRect(root.cursor);
        if (r.y < root.pad) flick.contentY = Math.max(0, flick.contentY + r.y - root.pad);
        else if (r.y + r.height > flick.height + root.pad) flick.contentY += r.y + r.height - flick.height - root.pad;
    }
    function activate(key) {
        if (key === "@chip") { root.chip(); return; }
        if (key === "@settings") { root.settings(); return; }
        if (root.rowOf(key)) root.run(key);
    }
    // resting on a row that holds a list opens it; another row closes it
    Timer {
        id: hoverOpen
        interval: 260
        onTriggered: {
            const r = root.rowOf(root.cursor);
            if (r && r.sub && root.expanded !== root.cursor) root.openList(root.cursor);
        }
    }
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Down) { root.move(1, false); return true; }
        if (k === Qt.Key_Up) { root.move(-1, false); return true; }
        if (k === Qt.Key_Tab) { root.move(1, true); return true; }
        if (k === Qt.Key_Backtab) { root.move(-1, true); return true; }
        if (k === Qt.Key_Right) {
            const r = root.rowOf(root.cursor);
            if (r && r.sub) root.openList(root.cursor);
            return true;
        }
        if (k === Qt.Key_Left) { root.closeList(); return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) { root.activate(root.cursor); return true; }
        if (k === Qt.Key_P) {
            const r = root.rowOf(root.cursor);
            if (r && r.pinnable && !(r.pinned && root.pinCount <= 1)) root.pin(root.cursor);
            return true;
        }
        return false;
    }

    Flickable {
        id: flick
        x: root.pad
        y: root.pad
        width: root.width - root.pad * 2
        height: root.height - root.pad * 2 - root.footH
        contentWidth: width
        contentHeight: list.height
        clip: root.fullHeight > root.maxHeight
        interactive: root.fullHeight > root.maxHeight
        boundsBehavior: Flickable.StopAtBounds
        Column {
            id: list
            width: flick.width
            Repeater {
                model: root.rows
                delegate: Loader {
                    id: d
                    required property var modelData
                    width: list.width
                    sourceComponent: d.modelData.key === "-" ? divider : row
                    Component {
                        id: divider
                        Item {
                            height: root.divH
                            Rule { anchors.centerIn: parent; width: d.width - Math.round(16 * root.s) }
                        }
                    }
                    Component {
                        id: row
                        ActionRow {
                            width: d.width
                            glyph: d.modelData.glyph || ""
                            text: d.modelData.text || ""
                            value: d.modelData.value || ""
                            sub: !!d.modelData.sub
                            pinnable: d.modelData.pinnable !== false
                            pinned: !!d.modelData.pinned
                            lastPin: !!d.modelData.pinned && root.pinCount <= 1
                            lit: root.cursor === d.modelData.key
                            expanded: root.expanded === d.modelData.key
                            onEntered: {
                                root.cursor = d.modelData.key;
                                root.ring = false;
                                if (root.expanded !== "" && root.expanded !== d.modelData.key) root.closeList();
                                if (d.modelData.sub) hoverOpen.restart(); else hoverOpen.stop();
                            }
                            onListOpened: root.openList(d.modelData.key)
                            onActivated: root.activate(d.modelData.key)
                            onPinToggled: root.pin(d.modelData.key)
                        }
                    }
                }
            }
        }
    }
    // the rail shows when the menu is capped to the room it has
    Rectangle {
        visible: flick.interactive
        x: root.width - Math.round(4 * root.s)
        y: flick.y + flick.visibleArea.yPosition * flick.height
        width: Math.round(2 * root.s)
        height: flick.visibleArea.heightRatio * flick.height
        color: Lithic.alpha(Lithic.fg, 0.25)
    }
    Item {
        visible: root.foot
        anchors.bottom: parent.bottom
        width: parent.width
        height: root.footH
        Rule { anchors.top: parent.top; width: parent.width }
        ModelChip {
            id: modelChip
            x: Math.round(8 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            name: root.modelName
            oni: root.modelOni
            letter: root.modelLetter
            open: root.chipOpen
            lit: root.ring && root.cursor === "@chip"
            focusShown: root.ring && root.cursor === "@chip"
            onClicked: root.chip()
        }
        IconButton {
            anchors.right: parent.right
            anchors.rightMargin: Math.round(8 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            glyph: "tune"
            glyphSize: 17
            label: I18n.tr("Oni Helper settings")
            lit: root.ring && root.cursor === "@settings"
            focusShown: root.ring && root.cursor === "@settings"
            onClicked: root.settings()
        }
    }
}
