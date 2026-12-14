import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Studio.js" as Studio

// a text layer's words, typed on the canvas: a double-click opens it under the layer and the
// card shows each letter as it lands. Escape or a press elsewhere ends it
CutRect {
    id: root
    property var canvas: null
    property string layerId: ""
    property string key: ""
    readonly property var corners: root.layerId !== "" && root.canvas ? (root.canvas.marks, root.canvas.cornersOf(root.layerId)) : null

    function edit(id) {
        var layer = root.canvas.project.layer(id);
        if (!layer)
            return;
        root.key = "words:" + id + ":" + Date.now();
        root.layerId = id;
        input.text = layer.text;
        input.forceActiveFocus();
        input.selectAll();
    }
    function finish() {
        if (root.layerId === "")
            return;
        var id = root.layerId;
        root.layerId = "";
        // a layer with nothing to say cannot be found again
        var layer = root.canvas.project.layer(id);
        if (layer && layer.text.trim() === "")
            root.canvas.project.remove([id]);
        root.canvas.forceActiveFocus();
    }

    visible: !!root.corners
    width: Math.max(200, Math.min(360, input.implicitWidth + 2 * LithicTokens.space.s3))
    height: input.implicitHeight + 2 * LithicTokens.space.s2
    x: root.corners ? Math.max(4, Math.min(parent.width - width - 4, (Math.min(...root.corners.map(c => c.x)) + Math.max(...root.corners.map(c => c.x)) - width) / 2)) : 0
    y: root.corners ? Math.max(4, Math.min(parent.height - height - 4, Math.max(...root.corners.map(c => c.y)) + 12)) : 0
    cut: LithicTokens.cut.small
    fill: Lithic.field
    strokeColor: Lithic.sel
    strokeWidth: 1.5

    TextEdit {
        id: input
        x: LithicTokens.space.s3
        y: LithicTokens.space.s2
        width: root.width - 2 * x
        color: Lithic.fg
        selectionColor: Lithic.sel
        selectedTextColor: Lithic.onSel
        font.family: Lithic.typeStyle("body").family
        font.pixelSize: Lithic.typeStyle("body").pixelSize
        wrapMode: TextEdit.Wrap
        textFormat: TextEdit.PlainText
        Accessible.name: I18n.tr("Words")
        Keys.onEscapePressed: root.finish()
        Keys.onPressed: event => {
            if ((event.key === Qt.Key_Return || event.key === Qt.Key_Enter) && event.modifiers & Qt.ControlModifier) {
                root.finish();
                event.accepted = true;
            }
        }
        onTextChanged: {
            if (root.layerId === "" || !root.canvas.project.layer(root.layerId))
                return;
            if (input.text.length > Studio.LIMITS.text) {
                input.remove(Studio.LIMITS.text, input.text.length);
                return;
            }
            if (input.text !== root.canvas.project.layer(root.layerId).text)
                root.canvas.project.update(root.layerId, { text: input.text }, root.key);
        }
    }
}
