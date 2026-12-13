pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import "../../../ask/look"
Flickable {
    id: root
    required property real s
    required property var engine
    required property var store
    readonly property real rowHeight: Math.max(1, words.cursorRectangle.height)
    implicitHeight: rowHeight * Math.max(2, store.visibleLines)
    contentWidth: width; contentHeight: words.height
    clip: true; interactive: false
    function htmlEscape(text) { return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;"); }
    readonly property var rendered: {
        const typed = engine.inputText.split(" ");
        const parts = [];
        let caretPosition = 0;
        let position = 0;
        for (let word = 0; word < engine.targetWords.length; word++) {
            const target = Array.from(engine.targetWords[word]);
            const input = Array.from(typed[word] || "");
            const active = word === engine.currentWordIndex;
            if (active)
                caretPosition = position + (typed[word] || "").length;
            const length = Math.max(target.length, input.length);
            for (let i = 0; i <= length; i++) {
                const end = i === length;
                if (end && word + 1 === engine.targetWords.length)
                    break;
                const character = end ? " " : target[i] ?? input[i];
                const entered = i < input.length || word < engine.currentWordIndex;
                let color = !entered ? Lithic.fg3 : (store.blindMode || input[i] === target[i] ? Lithic.fg : Lithic.jasper);
                if (store.highlightCurrentWord && !active)
                    color = Lithic.fg3;
                const caret = active && i === input.length && store.caretStyle !== "off";
                const decoration = caret && store.caretStyle !== "line" ? (store.caretStyle === "block" ? 'background-color:' + Lithic.sel + ';' : 'text-decoration:underline;') : '';
                parts.push('<span style="color:' + color + ';' + decoration + '">' + htmlEscape(character) + '</span>');
                position += character.length;
            }
        }
        return { text: parts.join(""), caret: caretPosition };
    }
    TextEdit {
        id: words
        width: root.width
        height: Math.max(root.height, contentHeight)
        text: root.rendered.text
        textFormat: TextEdit.RichText; readOnly: true; selectByMouse: false
        activeFocusOnPress: false
        color: Lithic.fg3
        font.family: root.engine.languagePack?.preferredFont || Look.mono
        font.pixelSize: root.store.fontSize * root.s
        wrapMode: TextEdit.Wrap
        cursorVisible: false
        cursorPosition: Math.min(length, root.rendered.caret)
        onCursorRectangleChanged: {
            root.contentY = Math.max(0, Math.min(root.contentHeight - root.height, cursorRectangle.y - root.rowHeight));
        }
    }
    Rectangle {
        x: words.cursorRectangle.x
        y: words.cursorRectangle.y
        width: 2 * root.s
        height: words.cursorRectangle.height
        visible: root.store.caretStyle === "line"
        color: Lithic.sel
        Behavior on x { enabled: root.store.smoothCaret; NumberAnimation { duration: Look.dur(90); easing.type: Easing.OutCubic } }
    }
    Behavior on contentY { enabled: root.store.smoothCaret; NumberAnimation { duration: Look.dur(90); easing.type: Easing.OutCubic } }
}
