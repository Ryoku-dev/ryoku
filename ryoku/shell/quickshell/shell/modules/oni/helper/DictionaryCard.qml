pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"
import "dictionary.js" as Dictionary

// Translate on a single word: the word, how it sounds, its translation and
// each sense with an example, instead of a paragraph of prose. Enter copies
// the translation, Ctrl+R opens the full explanation, Esc closes.
Bubble {
    id: root
    property string word: ""
    property string source: ""            // what the word is in, when known
    property string target: "English"
    property string text: ""              // the answer so far
    property bool writing: false
    property bool copied: false
    property bool ring: false
    property string cursor: ""
    readonly property var entry: Dictionary.parse(root.text)
    signal close()
    signal speakWord()
    signal copyTranslation(string text)
    signal changeLanguage()
    signal explain()

    width: Math.round(380 * root.s)
    height: col.implicitHeight + Math.round(14 * root.s)

    readonly property var order: ["speak", "close", "copy", "lang", "explain"]
    function key(event) {
        const k = event.key;
        if (k === Qt.Key_Escape) { root.close(); return true; }
        if ((event.modifiers & Qt.ControlModifier) && k === Qt.Key_R) { root.explain(); return true; }
        if (k === Qt.Key_Tab || k === Qt.Key_Backtab) {
            let i = root.order.indexOf(root.cursor);
            const by = k === Qt.Key_Tab ? 1 : -1;
            i = i < 0 ? (by > 0 ? 0 : root.order.length - 1) : (i + by + root.order.length) % root.order.length;
            root.cursor = root.order[i];
            root.ring = true;
            return true;
        }
        if (k === Qt.Key_Return || k === Qt.Key_Enter || k === Qt.Key_Space) {
            if (root.ring && root.cursor !== "") root.activate(root.cursor);
            else if (root.entry.translation) root.copyTranslation(root.entry.translation);
            return true;
        }
        return false;
    }
    function activate(key) {
        if (key === "speak") root.speakWord();
        else if (key === "close") root.close();
        else if (key === "copy" && root.entry.translation) root.copyTranslation(root.entry.translation);
        else if (key === "lang") root.changeLanguage();
        else if (key === "explain") root.explain();
    }
    Keys.onPressed: event => event.accepted = root.key(event)

    Column {
        id: col
        x: Math.round(18 * root.s)
        width: parent.width - Math.round(36 * root.s)
        Item {
            width: parent.width
            height: Math.round(56 * root.s)
            Row {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width - Math.round(30 * root.s)
                spacing: Math.round(10 * root.s)
                Text2 {
                    id: wordText
                    anchors.baseline: ph.baseline
                    width: Math.min(implicitWidth, parent.width - ph.width - Math.round(48 * root.s))
                    text: root.word
                    px: 21
                    w: Font.DemiBold
                }
                Text {
                    id: ph
                    anchors.verticalCenter: parent.verticalCenter
                    anchors.verticalCenterOffset: Math.round(2 * root.s)
                    text: root.entry.phonetic
                    color: Lithic.fg3
                    font.family: Look.mono
                    font.pixelSize: Math.round(11 * root.s)
                    renderType: Text.NativeRendering
                }
                IconButton {
                    anchors.verticalCenter: parent.verticalCenter
                    box: 28
                    glyph: "volume_up"
                    glyphSize: 17
                    label: I18n.tr("Say the word")
                    lit: root.ring && root.cursor === "speak"
                    focusShown: root.ring && root.cursor === "speak"
                    onClicked: root.speakWord()
                }
            }
            IconButton {
                anchors.right: parent.right
                anchors.rightMargin: -Math.round(8 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                box: 28
                glyph: "close"
                glyphSize: 17
                label: I18n.tr("Close")
                lit: root.ring && root.cursor === "close"
                focusShown: root.ring && root.cursor === "close"
                onClicked: root.close()
            }
        }
        Shape {
            width: parent.width
            height: Math.max(Math.round(52 * root.s), tr.y + tr.implicitHeight + Math.round(8 * root.s))
            cutSize: Look.cutRow
            fill: Look.material ? Lithic.container : Look.inset
            strokeColor: Look.insetStroke
            strokeWidth: Qt.colorEqual(Look.insetStroke, "transparent") ? 0 : 1
            Micro { x: Math.round(12 * root.s); y: Math.round(8 * root.s); text: root.target; color: Look.material ? Lithic.alpha(Lithic.containerInk, 0.7) : Lithic.fg3 }
            Working {
                x: Math.round(12 * root.s)
                y: Math.round(26 * root.s)
                visible: root.writing && root.entry.translation === ""
                active: visible
                size: Math.round(15 * root.s)
            }
            Text2 {
                id: tr
                x: Math.round(12 * root.s)
                y: Math.round(22 * root.s)
                width: parent.width - x - Math.round(44 * root.s)
                text: root.entry.translation
                px: 16
                w: Font.DemiBold
                wrapMode: Text.Wrap
                maximumLineCount: 3
                color: Look.material ? Lithic.containerInk : Lithic.fg
            }
            IconButton {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(6 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                box: 28
                glyph: root.copied ? "check" : "content_copy"
                glyphSize: 16
                label: I18n.tr("Copy the translation")
                enabled: root.entry.translation !== ""
                lit: root.ring && root.cursor === "copy"
                focusShown: root.ring && root.cursor === "copy"
                onClicked: root.copyTranslation(root.entry.translation)
            }
        }
        Item { width: 1; height: Math.round(8 * root.s) }
        Repeater {
            model: root.entry.senses
            delegate: Column {
                id: sense
                required property var modelData
                width: col.width
                spacing: Math.round(3 * root.s)
                topPadding: Math.round(8 * root.s)
                bottomPadding: Math.round(6 * root.s)
                Micro { text: sense.modelData.pos }
                Text2 { width: parent.width; text: sense.modelData.def; textFormat: Text.PlainText; px: 14; wrapMode: Text.Wrap; elide: Text.ElideNone }
                Text {
                    visible: sense.modelData.ex !== ""
                    width: parent.width
                    text: Dictionary.mark(sense.modelData.ex, root.word, Lithic.alpha(Lithic.sel, Look.dark ? 0.28 : 0.22), Lithic.fg)
                    textFormat: Text.RichText
                    wrapMode: Text.Wrap
                    color: Lithic.fg2
                    font.family: Look.sans
                    font.pixelSize: Math.round(13 * root.s)
                    font.italic: true
                    renderType: Text.NativeRendering
                }
            }
        }
        Item { width: 1; height: Math.round(8 * root.s) }
        Rule { width: parent.width }
        Item {
            width: parent.width
            height: Math.round(46 * root.s)
            Chip {
                anchors.verticalCenter: parent.verticalCenter
                x: -Math.round(6 * root.s)
                glyph: "translate"
                text: root.source ? I18n.tr("%1 → %2").arg(root.source).arg(root.target) : I18n.tr("Into %1").arg(root.target)
                trailing: "expand_more"
                tier: "quiet"
                px: 12
                lit: root.ring && root.cursor === "lang"
                focusShown: root.ring && root.cursor === "lang"
                onClicked: root.changeLanguage()
            }
            Chip {
                anchors.right: parent.right
                anchors.rightMargin: -Math.round(6 * root.s)
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Explain")
                trailing: "arrow_forward"
                tier: "quiet"
                px: 12
                lit: root.ring && root.cursor === "explain"
                focusShown: root.ring && root.cursor === "explain"
                onClicked: root.explain()
            }
        }
    }
}
