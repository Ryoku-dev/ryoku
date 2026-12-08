import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// the follow-up field at the window's foot: the next question in the same answer
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property bool listening: false
    property string cursor: ""            // "@mic" | "@send" when a button holds the keyboard
    property bool ring: false
    property alias text: field.text
    property alias input: field
    readonly property bool hasText: field.text.trim().length > 0
    readonly property bool focused: field.activeFocus
    signal send(string text)
    signal mic()
    cutSize: Look.cutField
    height: Math.round(40 * root.s)
    fill: Look.well
    strokeColor: root.focused && Look.wellLined ? Lithic.sel : Look.wellStroke
    strokeWidth: Look.wellLined ? 1 : 0
    function submit() { if (root.hasText) root.send(field.text.trim()); }
    TextInput {
        id: field
        x: Math.round(14 * root.s)
        width: buttons.x - x - Math.round(6 * root.s)
        anchors.verticalCenter: parent.verticalCenter
        color: Lithic.fg
        selectionColor: Lithic.alpha(Lithic.sel, 0.35)
        selectedTextColor: Lithic.fg
        font.family: Look.sans
        font.pixelSize: Math.round(13 * root.s)
        renderType: Text.NativeRendering
        // the caret below is steady; focus turns the built-in blink back on after
        // this sees the change, so it goes off again once the focus event is through
        cursorVisible: false
        onCursorVisibleChanged: if (cursorVisible) cursorVisible = false
        onActiveFocusChanged: if (activeFocus) Qt.callLater(() => { field.cursorVisible = true; })
        clip: true
        Accessible.role: Accessible.EditableText
        Accessible.name: hint.text
        onAccepted: root.submit()
        Text2 { id: hint; visible: field.text.length === 0; anchors.verticalCenter: parent.verticalCenter; text: I18n.tr("Ask a follow-up"); px: 13; color: Lithic.fg3 }
        Rectangle {
            visible: field.activeFocus
            x: field.cursorRectangle.x
            y: (field.height - height) / 2
            width: Math.max(1, Math.round(2 * root.s))
            height: Math.round(17 * root.s)
            color: Lithic.sel
        }
    }
    MouseArea {
        anchors.fill: field
        cursorShape: Qt.IBeamCursor
        acceptedButtons: Qt.NoButton
    }
    Row {
        id: buttons
        anchors.right: parent.right
        anchors.rightMargin: Math.round(4 * root.s)
        anchors.verticalCenter: parent.verticalCenter
        spacing: Math.round(2 * root.s)
        IconButton {
            box: 32; glyph: root.listening ? "stop" : "mic"; glyphSize: 17
            label: root.listening ? I18n.tr("Stop listening") : I18n.tr("Speak the follow-up")
            chosen: root.listening
            lit: root.ring && root.cursor === "@mic"
            focusShown: root.ring && root.cursor === "@mic"
            onClicked: root.mic()
        }
        IconButton {
            box: 32; glyph: "arrow_upward"; glyphSize: 17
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
