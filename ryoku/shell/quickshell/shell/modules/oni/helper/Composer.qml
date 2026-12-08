pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// Ask Oni: what it is about (the quoted selection, or chips for the screen, a
// region, the copied text), the question, who answers, and send. It unfolds
// from the pill, or opens at the pointer from the Right Alt gesture.
// Enter sends, Shift+Enter is a new line; with the input empty ↓ or / opens
// the actions and ↑ recalls the last question; Alt+↓ opens the model list;
// Backspace on an empty input turns off the last chip that is on.
Bubble {
    id: root
    property string quote: ""
    property string sourceGlyph: "public"
    // [{ key, glyph, text, on }]
    property var context: []
    property bool hints: false
    property string modelName: ""
    property bool modelOni: true
    property string modelLetter: ""
    property bool chipOpen: false
    property bool listening: false
    property bool ring: false
    property string cursor: "@input"      // a chip key, @chip, @input, @mic, @send
    property alias text: input.text
    readonly property bool hasText: input.text.trim().length > 0
    signal send(string text)
    signal chip()
    signal mic()
    signal toggleContext(string key)
    signal openActions()
    signal recall()
    signal close()

    width: Math.round((root.quote.length > 0 ? 440 : 520) * root.s)
    height: col.implicitHeight

    readonly property var order: {
        const out = [];
        if (root.hints)
            for (let i = 0; i < root.context.length; ++i) out.push(root.context[i].key);
        out.push("@chip", "@input", "@mic", "@send");
        if (!root.hints)
            for (let j = 0; j < root.context.length; ++j) out.push(root.context[j].key);
        return out;
    }
    function focusInput() {
        root.cursor = "@input";
        input.forceActiveFocus();
    }
    function chipRect() {
        const p = modelChip.mapToItem(root, 0, 0);
        return Qt.rect(p.x, p.y, modelChip.width, modelChip.height);
    }
    function step(by) {
        const list = root.order.filter(k => k !== "@send" || root.hasText);
        let i = list.indexOf(root.cursor);
        i = i < 0 ? 0 : (i + by + list.length) % list.length;
        root.cursor = list[i];
        root.ring = true;
        if (root.cursor === "@input") input.forceActiveFocus();
        else keys.forceActiveFocus();
    }
    function activate(key) {
        if (key === "@chip") root.chip();
        else if (key === "@mic") root.mic();
        else if (key === "@send") root.submit();
        else if (key === "@input") input.forceActiveFocus();
        else root.toggleContext(key);
    }
    function submit() {
        if (root.hasText) root.send(input.text.trim());
    }
    // keys that reach the composer while the input does not hold them
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Tab) { root.step(1); return true; }
        if (k === Qt.Key_Backtab) { root.step(-1); return true; }
        if (k === Qt.Key_Down && (event.modifiers & Qt.AltModifier)) { root.chip(); return true; }
        if (k === Qt.Key_Escape) { root.close(); return true; }
        if (root.cursor !== "@input" && (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space)) {
            root.activate(root.cursor);
            return true;
        }
        if (root.cursor !== "@input" && (k === Qt.Key_Left || k === Qt.Key_Right)) { root.step(k === Qt.Key_Left ? -1 : 1); return true; }
        return false;
    }

    // the keys when a chip or a button has the cursor
    // holds the keyboard when a chip or a button has the cursor; its keys rise here
    Item { id: keys }
    Keys.onPressed: event => event.accepted = root.key(event)

    Column {
        id: col
        width: parent.width
        Item {
            visible: root.quote.length > 0
            width: parent.width
            height: Math.round(38 * root.s)
            Symbol { x: Math.round(16 * root.s); y: Math.round(13 * root.s); name: root.sourceGlyph; size: 15; ink: Lithic.fg3 }
            Text2 {
                x: Math.round(38 * root.s)
                y: Math.round(12 * root.s)
                width: parent.width - x - Math.round(16 * root.s)
                text: root.quote.replace(/\s+/g, " ")
                px: 13
                color: Lithic.fg2
            }
        }
        Item {
            visible: root.context.length > 0
            width: parent.width
            height: ctx.y + ctx.height + Math.round(4 * root.s)
            Micro { x: Math.round(16 * root.s); y: Math.round(14 * root.s); text: I18n.tr("Add to the question") }
            Flow {
                id: ctx
                x: Math.round(12 * root.s)
                y: Math.round(34 * root.s)
                width: parent.width - Math.round(24 * root.s)
                spacing: Math.round(6 * root.s)
                Repeater {
                    model: root.context
                    delegate: Chip {
                        required property var modelData
                        h: 30
                        px: 12
                        glyph: modelData.on ? "check" : modelData.glyph
                        text: modelData.text
                        tier: modelData.on ? "tonal" : "line"
                        lit: root.ring && root.cursor === modelData.key
                        focusShown: root.ring && root.cursor === modelData.key
                        onClicked: root.toggleContext(modelData.key)
                    }
                }
            }
        }
        Item {
            width: parent.width
            height: Math.max(Math.round(56 * root.s), input.height + Math.round(28 * root.s))
            ModelChip {
                id: modelChip
                x: Math.round(12 * root.s)
                y: Math.round(12 * root.s)
                compact: true
                name: root.modelName
                oni: root.modelOni
                letter: root.modelLetter
                open: root.chipOpen
                lit: root.ring && root.cursor === "@chip"
                focusShown: root.ring && root.cursor === "@chip"
                onClicked: root.chip()
            }
            TextEdit {
                id: input
                x: modelChip.x + modelChip.width + Math.round(12 * root.s)
                y: Math.round(28 * root.s) - Math.round(lineHeight / 2)
                readonly property real lineHeight: Math.round(21 * root.s)
                width: buttons.x - x - Math.round(8 * root.s)
                height: Math.min(contentHeight, lineHeight * 5)
                wrapMode: TextEdit.Wrap
                color: Lithic.fg
                selectionColor: Lithic.alpha(Lithic.sel, 0.35)
                selectedTextColor: Lithic.fg
                font.family: Look.sans
                font.pixelSize: Math.round(14 * root.s)
                renderType: Text.NativeRendering
                // the caret below is steady: nothing draws at rest. Focus turns the
                // built-in caret's blink back on after this sees the change, so it
                // is switched off again once the focus event is through
                cursorVisible: false
                onCursorVisibleChanged: if (cursorVisible) cursorVisible = false
                clip: true
                Accessible.role: Accessible.EditableText
                Accessible.name: placeholder.text
                onActiveFocusChanged: if (activeFocus) {
                    root.cursor = "@input";
                    Qt.callLater(() => { input.cursorVisible = true; });
                }
                Keys.onPressed: event => {
                    const k = event.key;
                    if ((k === Qt.Key_Return || k === Qt.Key_Enter) && !(event.modifiers & Qt.ShiftModifier)) {
                        root.submit();
                        event.accepted = true;
                    } else if (input.text.length === 0 && (k === Qt.Key_Down && !(event.modifiers & Qt.AltModifier) || k === Qt.Key_Slash)) {
                        root.openActions();
                        event.accepted = true;
                    } else if (input.text.length === 0 && k === Qt.Key_Up) {
                        root.recall();
                        event.accepted = true;
                    } else if (input.text.length === 0 && k === Qt.Key_Backspace) {
                        for (let i = root.context.length - 1; i >= 0; --i) {
                            if (root.context[i].on) { root.toggleContext(root.context[i].key); break; }
                        }
                        event.accepted = true;
                    } else {
                        event.accepted = root.key(event);
                    }
                }
                Text2 {
                    id: placeholder
                    visible: input.text.length === 0
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.quote.length ? I18n.tr("Ask about the selection") : I18n.tr("Ask Oni anything")
                    px: 14
                    color: Lithic.fg3
                }
                Rectangle {
                    visible: input.activeFocus
                    x: input.cursorRectangle.x
                    y: input.cursorRectangle.y + (input.cursorRectangle.height - height) / 2
                    width: Math.max(1, Math.round(2 * root.s))
                    height: Math.round(18 * root.s)
                    color: Lithic.sel
                }
            }
            Row {
                id: buttons
                anchors.right: parent.right
                anchors.rightMargin: Math.round(12 * root.s)
                y: Math.round(12 * root.s)
                spacing: Math.round(4 * root.s)
                IconButton {
                    glyph: root.listening ? "stop" : "mic"
                    glyphSize: 18
                    label: root.listening ? I18n.tr("Stop listening") : I18n.tr("Speak the question")
                    chosen: root.listening
                    lit: root.ring && root.cursor === "@mic"
                    focusShown: root.ring && root.cursor === "@mic"
                    onClicked: root.mic()
                }
                IconButton {
                    glyph: "arrow_upward"
                    glyphSize: 18
                    label: I18n.tr("Send")
                    tier: root.hasText ? "accent" : "quiet"
                    enabled: root.hasText
                    cutSize: Look.cutRound
                    lit: root.ring && root.cursor === "@send"
                    focusShown: root.ring && root.cursor === "@send"
                    onClicked: root.submit()
                }
            }
        }
        Item {
            visible: root.hints
            width: parent.width
            height: Math.round(34 * root.s)
            Rule { width: parent.width }
            Row {
                x: Math.round(16 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                anchors.verticalCenterOffset: 1
                spacing: Math.round(6 * root.s)
                KeyCap { key: "Tab"; anchors.verticalCenter: parent.verticalCenter }
                Text2 { text: I18n.tr("add context"); px: 11; color: Lithic.fg3; anchors.verticalCenter: parent.verticalCenter }
                Item { width: Math.round(8 * root.s); height: 1 }
                KeyCap { key: "Enter"; anchors.verticalCenter: parent.verticalCenter }
                Text2 { text: I18n.tr("send"); px: 11; color: Lithic.fg3; anchors.verticalCenter: parent.verticalCenter }
                Item { width: Math.round(8 * root.s); height: 1 }
                KeyCap { key: "Esc"; anchors.verticalCenter: parent.verticalCenter }
                Text2 { text: I18n.tr("close"); px: 11; color: Lithic.fg3; anchors.verticalCenter: parent.verticalCenter }
            }
        }
    }
}
