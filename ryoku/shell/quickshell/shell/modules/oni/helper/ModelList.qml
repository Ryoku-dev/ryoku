pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// The grouped model list the chip (or Regenerate's ▾) opens: a search over
// it, then Auto first, the models chosen for the helper, the Gate's models by
// class. Each row: the model's full name (it wraps, never cut), its provider,
// and whether it reads pictures and uses tools. Typing filters it at once;
// Up and Down move, Enter picks.
Bubble {
    id: root
    // [{ title, rows: [{ id, name, provider, note, vision, tools, local, oni, letter, tint, chosen }] }]
    property var groups: []
    property string cursor: ""
    property bool ring: false
    property real maxHeight: 100000
    property string query: ""
    readonly property bool holdsEscape: root.query !== ""
    signal pick(string id)

    function matches(r, words) {
        const hay = (String(r.name || "") + " " + String(r.provider || "") + " " + String(r.id || "") + " " + String(r.note || "")
            + (r.vision ? " vision pictures images" : "") + (r.tools ? " tools" : "") + (r.local ? " local" : "")).toLowerCase();
        for (let i = 0; i < words.length; i++)
            if (hay.indexOf(words[i]) < 0) return false;
        return true;
    }
    readonly property var shown: {
        const words = root.query.toLowerCase().split(/\s+/).filter(w => w.length > 0);
        if (!words.length) return root.groups;
        const out = [];
        for (let g = 0; g < root.groups.length; ++g) {
            const rows = root.groups[g].rows.filter(r => !String(r.id).startsWith("@") && root.matches(r, words));
            if (rows.length) out.push({ title: root.groups[g].title, rows: rows });
        }
        return out;
    }
    readonly property var ids: {
        const out = [];
        for (let g = 0; g < root.shown.length; ++g)
            for (let r = 0; r < root.shown[g].rows.length; ++r) out.push(root.shown[g].rows[r].id);
        return out;
    }
    onIdsChanged: if (root.query !== "" && root.ids.indexOf(root.cursor) < 0) root.cursor = root.ids.length ? root.ids[0] : ""
    readonly property real searchH: Math.round(46 * root.s)
    readonly property real fullHeight: root.searchH + col.implicitHeight + Math.round(12 * root.s)
    width: Math.round(336 * root.s)
    height: Math.min(root.fullHeight, root.maxHeight)

    function move(by) {
        if (!root.ids.length) return;
        let i = root.ids.indexOf(root.cursor);
        i = i < 0 ? (by > 0 ? 0 : root.ids.length - 1) : (i + by + root.ids.length) % root.ids.length;
        root.cursor = root.ids[i];
        root.ring = true;
        Qt.callLater(root.reveal);
    }
    // keeps the cursor's row in view
    function reveal() {
        const it = col.rowOf(root.cursor);
        if (!it) return;
        const y = it.mapToItem(col, 0, 0).y;
        if (y < flick.contentY) flick.contentY = y;
        else if (y + it.height > flick.contentY + flick.height) flick.contentY = Math.min(flick.contentHeight - flick.height, y + it.height - flick.height);
    }
    function key(event) {
        const k = event.key;
        const ctrl = (event.modifiers & (Qt.ControlModifier | Qt.AltModifier | Qt.MetaModifier)) !== 0;
        if (k === Qt.Key_Down || k === Qt.Key_Tab) { root.move(1); return true; }
        if (k === Qt.Key_Up || k === Qt.Key_Backtab) { root.move(-1); return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter) {
            if (root.ids.indexOf(root.cursor) >= 0) root.pick(root.cursor);
            return true;
        }
        if (k === Qt.Key_Escape && root.query !== "") { root.query = ""; return true; }
        if (k === Qt.Key_Backspace) {
            root.query = ctrl ? root.query.replace(/\S*\s*$/, "") : root.query.slice(0, -1);
            return true;
        }
        if (k === Qt.Key_Space && root.query === "") {
            if (root.ids.indexOf(root.cursor) >= 0) root.pick(root.cursor);
            return true;
        }
        if (!ctrl && event.text.length > 0 && event.text.charCodeAt(0) >= 32 && root.query.length < 60) {
            root.query += event.text;
            root.ring = true;
            return true;
        }
        return false;
    }

    // the search: the keys type into it while the list is open, so it needs
    // no focus of its own
    Shape {
        id: search
        x: Math.round(8 * root.s)
        y: Math.round(8 * root.s)
        width: root.width - Math.round(16 * root.s)
        height: Math.round(34 * root.s)
        cutSize: Look.cutField
        fill: Look.well
        strokeColor: root.query !== "" && Look.wellLined ? Lithic.sel : Look.wellStroke
        strokeWidth: Look.wellLined ? 1 : 0
        Accessible.role: Accessible.EditableText
        Accessible.name: I18n.tr("Search models")
        Symbol { id: glass; x: Math.round(10 * root.s); anchors.verticalCenter: parent.verticalCenter; name: "search"; size: 17; ink: Lithic.fg3 }
        Text2 {
            id: typed
            x: glass.x + glass.width + Math.round(7 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            width: Math.min(implicitWidth, clear.x - x - Math.round(6 * root.s))
            text: root.query !== "" ? root.query : I18n.tr("Search models")
            elide: Text.ElideLeft
            px: 13
            color: root.query !== "" ? Lithic.fg : Lithic.fg3
        }
        // a steady caret: nothing blinks at rest
        Rectangle {
            visible: root.query !== ""
            x: typed.x + typed.width + 1
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(1, Math.round(2 * root.s))
            height: Math.round(16 * root.s)
            color: Lithic.sel
        }
        IconButton {
            id: clear
            anchors.right: parent.right
            anchors.rightMargin: Math.round(3 * root.s)
            anchors.verticalCenter: parent.verticalCenter
            visible: root.query !== ""
            box: 28; glyph: "close"; glyphSize: 16
            label: I18n.tr("Clear the search")
            onClicked: root.query = ""
        }
    }

    Flickable {
        id: flick
        x: Math.round(6 * root.s)
        y: root.searchH
        width: root.width - Math.round(12 * root.s)
        height: root.height - root.searchH - Math.round(6 * root.s)
        contentWidth: width
        contentHeight: col.implicitHeight
        clip: true
        interactive: contentHeight > height
        // Shape rows ignore a scissor clip: a list longer than its room draws
        // through a layer, on the plane's own tone
        layer.enabled: contentHeight > height
        Rectangle {
            parent: flick
            anchors.fill: parent
            z: -1
            visible: flick.layer.enabled
            // never fully opaque: an opaque rectangle alone in a layer is skipped
            color: Lithic.alpha(root.fill, 0.995)
        }
        boundsBehavior: Flickable.StopAtBounds
        Column {
            id: col
            width: flick.width
            function rowOf(id) {
                for (let g = 0; g < groupList.count; ++g) {
                    const grp = groupList.itemAt(g);
                    const it = grp ? grp.rowOf(id) : null;
                    if (it) return it;
                }
                return null;
            }
            Text2 {
                visible: root.shown.length === 0
                width: col.width
                height: Math.round(56 * root.s)
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                wrapMode: Text.Wrap
                text: I18n.tr("No model matches “%1”").arg(root.query)
                px: 13
                color: Lithic.fg3
            }
            Repeater {
                id: groupList
                model: root.shown
                delegate: Column {
                    id: grp
                    required property var modelData
                    required property int index
                    width: col.width
                    function rowOf(id) {
                        for (let r = 0; r < rowList.count; ++r) {
                            const it = rowList.itemAt(r);
                            if (it && it.modelData.id === id) return it;
                        }
                        return null;
                    }
                    Item {
                        visible: grp.index > 0
                        width: parent.width
                        height: Math.round(9 * root.s)
                        Rule { anchors.centerIn: parent; width: parent.width - Math.round(16 * root.s) }
                    }
                    Micro {
                        visible: grp.modelData.title !== ""
                        x: Math.round(10 * root.s)
                        height: Math.round(24 * root.s)
                        verticalAlignment: Text.AlignVCenter
                        text: grp.modelData.title
                    }
                    Repeater {
                        id: rowList
                        model: grp.modelData.rows
                        delegate: Shape {
                            id: r
                            required property var modelData
                            readonly property bool cur: r.modelData.id === root.cursor
                            // the row under the cursor spells out what its badges say
                            readonly property string sub: [String(r.modelData.provider || ""), String(r.modelData.note || ""),
                                r.cur && r.modelData.vision ? I18n.tr("reads pictures") : "",
                                r.cur && r.modelData.tools ? I18n.tr("uses tools") : "",
                                r.cur && r.modelData.local ? I18n.tr("on this computer") : ""].filter(t => t !== "" && t !== String(r.modelData.name)).join(" · ")
                            width: col.width
                            height: Math.max(Math.round(40 * root.s), texts.implicitHeight + Math.round(14 * root.s))
                            cutSize: Look.cutRow
                            fill: r.cur ? Look.cursorRow : "transparent"
                            Accessible.role: Accessible.MenuItem
                            Accessible.name: r.modelData.name + (r.sub ? ", " + r.sub : "") + (r.modelData.vision ? ", " + I18n.tr("reads pictures") : "") + (r.modelData.tools ? ", " + I18n.tr("uses tools") : "")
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
                                y: Math.round(10 * root.s)
                                oni: !!r.modelData.oni
                                letter: r.modelData.letter || ""
                                tint: r.modelData.tint ? Lithic[r.modelData.tint] : Lithic.lapis
                                box: 22
                            }
                            Column {
                                id: texts
                                x: Math.round(41 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                width: badges.x - x - Math.round(8 * root.s)
                                spacing: Math.round(1 * root.s)
                                Text2 {
                                    width: parent.width
                                    text: r.modelData.name
                                    px: 13
                                    w: Font.Medium
                                    wrapMode: Text.WordWrap
                                    elide: Text.ElideNone
                                    color: r.cur ? Look.cursorInk : Lithic.fg
                                }
                                Text2 {
                                    visible: r.sub !== ""
                                    width: parent.width
                                    text: r.sub
                                    px: 11
                                    wrapMode: Text.WordWrap
                                    elide: Text.ElideNone
                                    color: Lithic.fg3
                                }
                            }
                            Row {
                                id: badges
                                anchors.right: chk.left
                                anchors.rightMargin: Math.round(4 * root.s)
                                anchors.verticalCenter: parent.verticalCenter
                                spacing: Math.round(3 * root.s)
                                Repeater {
                                    model: [
                                        { on: !!r.modelData.vision, glyph: "image", tint: Lithic.lapis },
                                        { on: !!r.modelData.tools, glyph: "construction", tint: Lithic.amber },
                                        { on: !!r.modelData.local, glyph: "computer", tint: Lithic.jade }
                                    ].filter(b => b.on)
                                    delegate: Shape {
                                        id: badge
                                        required property var modelData
                                        width: Math.round(22 * root.s)
                                        height: width
                                        cutSize: Look.cutToken
                                        fill: Lithic.alpha(badge.modelData.tint, Look.dark ? 0.18 : 0.13)
                                        Symbol {
                                            anchors.centerIn: parent
                                            name: badge.modelData.glyph
                                            size: 14
                                            ink: Look.dark ? Lithic.mix(badge.modelData.tint, "#ffffff", 0.2) : Lithic.mix(badge.modelData.tint, "#000000", 0.15)
                                        }
                                    }
                                }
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
