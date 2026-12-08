import QtQuick
import Lithic

// one key cap; known keys draw their mark, others their word
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string key: ""
    property color ink: Lithic.fg3
    property bool onAccent: false
    readonly property var marks: ({ "Enter": "keyboard_return", "Up": "arrow_upward", "Down": "arrow_downward",
        "Left": "arrow_back", "Right": "arrow_forward", "Tab": "keyboard_tab", "Shift": "shift" })
    readonly property string mark: root.marks[root.key] || ""
    cutSize: Look.cutToken
    height: Math.round(18 * root.s)
    width: Math.max(height, Math.ceil((root.mark.length ? g.implicitWidth : t.implicitWidth) + 8 * root.s))
    fill: root.onAccent ? Lithic.alpha(Lithic.onSel, 0.12) : Look.cap
    strokeColor: root.onAccent ? "transparent" : Look.capStroke
    strokeWidth: Qt.colorEqual(strokeColor, "transparent") ? 0 : 1
    Symbol { id: g; anchors.centerIn: parent; visible: root.mark.length > 0; name: root.mark; size: 12; ink: root.ink }
    Text {
        id: t
        anchors.centerIn: parent
        visible: root.mark.length === 0
        text: root.key
        color: root.ink
        font.family: Look.monoMicro ? Look.mono : Look.sans
        font.pixelSize: Math.round((Look.monoMicro ? 8 : 10) * root.s)
        font.weight: Look.monoMicro ? Font.Normal : Font.Medium
        font.capitalization: Look.monoMicro ? Font.AllUppercase : Font.MixedCase
        renderType: Text.NativeRendering
    }
}
