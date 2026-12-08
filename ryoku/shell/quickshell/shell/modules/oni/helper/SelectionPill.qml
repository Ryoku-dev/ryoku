pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// The selection pill: Oni's mark (opens the composer), up to three pinned
// actions, ⋮ (the whole menu), a hairline, and × (hide / off here / off
// everywhere). It never takes the keyboard on its own: the page keeps its
// selection and focus. With the keyboard (Super+Shift+O) ←/→ move, 1–3 run
// a pin, Enter or Space act, ↓ or M open the menu, Esc hides.
Bubble {
    id: root
    // [{ id, glyph, title, list }]: list is "language" when the pin holds one
    property var pins: []
    property string language: "English"
    property string cursor: ""            // the keyboard cursor
    property bool ring: false             // drawn only for keyboard use
    property string open: ""              // "more" | "close" | pin id + ":list": its menu is unfolded
    readonly property real pad: Math.round(4 * root.s)
    readonly property bool labelled: root.pins.length <= 2
    signal mark()
    signal pin(string id)
    signal pinList(string id)
    signal more()
    signal close()
    signal hide()

    cutSize: Look.cutPill
    height: Math.round(40 * root.s)
    width: row.width + root.pad * 2

    // the keyboard walks these, in this order
    readonly property var order: {
        const out = ["mark"];
        for (let i = 0; i < root.pins.length; i++) {
            out.push(root.pins[i].id);
            if (root.pins[i].list)
                out.push(root.pins[i].id + ":list");
        }
        out.push("more", "close");
        return out;
    }
    function titleOf(p) {
        return p.list === "language" ? I18n.tr("Translate into %1").arg(root.language) : String(p.title || p.id);
    }
    function item(key) {
        const list = key.endsWith(":list");
        const base = list ? key.slice(0, -5) : key;
        for (let i = 0; i < row.children.length; ++i) {
            const c = row.children[i];
            if (c.objectName === base)
                return list ? c.chevron : c;
        }
        return null;
    }
    // where a control sits in the pill, for the menu that unfolds from it
    function rectOf(key) {
        const it = root.item(key);
        if (!it)
            return Qt.rect(0, 0, root.width, root.height);
        const p = it.mapToItem(root, 0, 0);
        return Qt.rect(p.x, p.y, it.width, it.height);
    }
    function activate(key) {
        if (key === "mark") root.mark();
        else if (key === "more") root.more();
        else if (key === "close") root.close();
        else if (key.endsWith(":list")) root.pinList(key.slice(0, -5));
        else if (key !== "") root.pin(key);
    }
    function step(by) {
        const i = root.order.indexOf(root.cursor);
        const next = i < 0 ? 0 : Math.max(0, Math.min(root.order.length - 1, i + by));
        root.cursor = root.order[next];
        root.ring = true;
    }
    // the pill's keys; true when one was taken
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Left || k === Qt.Key_Backtab) { root.step(-1); return true; }
        if (k === Qt.Key_Right || k === Qt.Key_Tab) { root.step(1); return true; }
        if (k === Qt.Key_Down || k === Qt.Key_M) { root.ring = true; root.cursor = "more"; root.more(); return true; }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) { root.activate(root.cursor || "mark"); return true; }
        if (k === Qt.Key_Escape) { root.hide(); return true; }
        if (k >= Qt.Key_1 && k <= Qt.Key_3) {
            const n = k - Qt.Key_1;
            if (n < root.pins.length)
                root.pin(root.pins[n].id);
            return true;
        }
        return false;
    }

    // a control's name shows under it after a short rest
    property string tipKey: ""
    property string tipShown: ""
    Timer {
        id: tipWait
        interval: Look.tipDelay
        onTriggered: root.tipShown = root.tipKey
    }
    function hovering(key, on) {
        if (on) {
            root.tipKey = key;
            root.tipShown = "";
            tipWait.restart();
        } else if (root.tipKey === key) {
            root.tipKey = "";
            root.tipShown = "";
            tipWait.stop();
        }
    }
    onOpenChanged: {
        root.tipShown = "";
        tipWait.stop();
    }

    Row {
        id: row
        x: root.pad
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(2 * root.s)
        IconButton {
            objectName: "mark"
            tier: "accent"
            label: I18n.tr("Ask Oni")
            lit: root.ring && root.cursor === "mark"
            focusShown: root.ring && root.cursor === "mark"
            cutSize: Look.cutRound
            onClicked: root.mark()
            onHoveredChanged: root.hovering("mark", hovered)
            OniMark { anchors.centerIn: parent; size: Math.round(21 * root.s); ink: Look.brandInk }
        }
        Item { width: Math.round(4 * root.s); height: 1 }
        Repeater {
            model: root.pins
            delegate: Row {
                id: pinRow
                required property var modelData
                required property int index
                readonly property Item chevron: lister.visible ? lister : null
                objectName: pinRow.modelData.id
                spacing: 0
                IconButton {
                    id: main
                    glyph: pinRow.modelData.glyph || "bolt"
                    label: root.titleOf(pinRow.modelData)
                    width: root.labelled ? Math.max(height, pinLabel.x + pinLabel.width + Math.round(10 * root.s)) : height
                    glyphCenter: root.labelled ? Math.round(16 * root.s) : -1
                    lit: root.ring && root.cursor === pinRow.modelData.id
                    focusShown: root.ring && root.cursor === pinRow.modelData.id
                    cutTopRight: pinRow.modelData.list ? 0 : cut
                    cutBottomRight: pinRow.modelData.list ? 0 : cut
                    onClicked: root.pin(pinRow.modelData.id)
                    onHoveredChanged: root.hovering(pinRow.modelData.id, hovered)
                    Text2 {
                        id: pinLabel
                        visible: root.labelled
                        x: Math.round(30 * root.s)
                        anchors.verticalCenter: parent.verticalCenter
                        width: Math.min(implicitWidth, Math.round(80 * root.s))
                        text: root.titleOf(pinRow.modelData)
                        px: 13
                        color: main.ink
                    }
                }
                Shape {
                    id: lister
                    visible: !!pinRow.modelData.list
                    width: Math.round(14 * root.s)
                    height: Math.round(32 * root.s)
                    cutTopLeft: 0
                    cutBottomLeft: 0
                    readonly property bool lit: chevArea.containsMouse || (root.ring && root.cursor === pinRow.modelData.id + ":list")
                        || root.open === pinRow.modelData.id + ":list"
                    fill: lister.lit ? Look.hover : "transparent"
                    Symbol { anchors.centerIn: parent; name: "expand_more"; size: 14; ink: lister.lit ? Lithic.fg : Lithic.fg3 }
                    MouseArea {
                        id: chevArea
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        onClicked: root.pinList(pinRow.modelData.id)
                        onContainsMouseChanged: root.hovering(pinRow.modelData.id, containsMouse)
                    }
                    FocusRing {
                        anchors.fill: parent
                        anchors.margins: -outset
                        keyboardFocusVisible: root.ring && root.cursor === pinRow.modelData.id + ":list"
                        cut: 0
                    }
                }
            }
        }
        IconButton {
            objectName: "more"
            glyph: "more_vert"
            label: I18n.tr("More actions")
            chosen: root.open === "more"
            lit: root.ring && root.cursor === "more"
            focusShown: root.ring && root.cursor === "more"
            onClicked: root.more()
            onHoveredChanged: root.hovering("more", hovered)
        }
        Item {
            width: Math.round(9 * root.s)
            height: Math.round(32 * root.s)
            Rule { vertical: true; anchors.centerIn: parent; height: Math.round(16 * root.s) }
        }
        IconButton {
            objectName: "close"
            glyph: "close"
            tier: "danger"
            glyphSize: 17
            label: I18n.tr("Hide")
            lit: (root.ring && root.cursor === "close") || root.open === "close"
            focusShown: root.ring && root.cursor === "close"
            onClicked: root.close()
            onHoveredChanged: root.hovering("close", hovered)
        }
    }

    Tip {
        id: tip
        visible: root.tipShown !== "" && root.open === ""
        readonly property rect at: root.tipShown !== "" ? root.rectOf(root.tipShown) : Qt.rect(0, 0, 0, 0)
        readonly property int digit: {
            for (let i = 0; i < root.pins.length; i++) {
                if (root.pins[i].id === root.tipShown)
                    return i + 1;
            }
            return 0;
        }
        x: Math.round(tip.at.x + tip.at.width / 2 - tip.width / 2)
        y: root.height + Math.round(6 * root.s)
        text: {
            const k = root.tipShown;
            if (k === "mark") return I18n.tr("Ask Oni");
            if (k === "more") return I18n.tr("More actions");
            if (k === "close") return I18n.tr("Hide");
            for (let i = 0; i < root.pins.length; i++) {
                if (root.pins[i].id === k)
                    return root.titleOf(root.pins[i]);
            }
            return "";
        }
        keys: tip.digit > 0 ? [String(tip.digit)] : []
    }
}
