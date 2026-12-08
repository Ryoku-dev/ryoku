import QtQuick
import Lithic
import "../core"

// a compact one-line field, 34u tall: a hairline cut well with the hint inside it, the
// text in Lithic sans (or mono), and for a secret an eye that shows it. The page owns the
// value: bind `text`, write it back in onEdited. `invalid` turns the hairline jasper; the
// sentence that says why is the page's to place
Item {
    id: root

    property string text: ""
    property string placeholder: ""
    property bool secret: false
    property bool mono: false
    property bool readOnly: false
    property bool invalid: false
    property real unit: Lithic.scaleOf(root) / 0.92
    property int maximumLength: 256
    // what the Reticle calls this field
    property string label: root.placeholder
    readonly property bool editing: input.activeFocus
    readonly property alias input: input

    property bool _revealed: false

    signal edited(string text)
    signal accepted()

    implicitWidth: Math.round(240 * root.unit)
    implicitHeight: Math.round(34 * root.unit)

    function focusField() {
        input.forceActiveFocus(Qt.TabFocusReason);
    }

    onTextChanged: {
        if (input.text !== root.text)
            input.text = root.text;
    }
    Component.onCompleted: input.text = root.text

    Magnet {
        label: root.label
        cursorShape: Qt.IBeamCursor
    }

    TapHandler {
        onTapped: root.focusField()
    }

    CutRect {
        anchors.fill: parent
        cut: Math.round(6 * root.unit)
        fill: !root.readOnly && Pointer.target === root ? Lithic.mix(Lithic.field, Lithic.fg, 0.04) : Lithic.field
        strokeWidth: 1
        strokeColor: root.invalid ? Lithic.jasper : input.activeFocus ? Lithic.fg2 : Lithic.edge
        Behavior on strokeColor { ColorAnimation { duration: Lithic.duration(160) } }
    }

    TextInput {
        id: input
        x: Math.round(12 * root.unit)
        width: root.width - x - (eye.visible ? eye.width + Math.round(4 * root.unit) : Math.round(12 * root.unit))
        anchors.verticalCenter: parent.verticalCenter
        clip: true
        readOnly: root.readOnly
        maximumLength: root.maximumLength
        color: Lithic.fg
        selectionColor: Lithic.sel
        selectedTextColor: Lithic.onSel
        selectByMouse: true
        font.family: root.mono ? Lithic.font.mono : Lithic.font.sans
        font.pixelSize: Math.round((root.mono ? 12 : 13) * root.unit)
        echoMode: root.secret && !root._revealed ? TextInput.Password : TextInput.Normal
        passwordCharacter: "\u2022"
        activeFocusOnTab: true
        onTextEdited: root.edited(input.text)
        onAccepted: root.accepted()
        Keys.onReturnPressed: event => {
            event.accepted = true;
            root.accepted();
        }
        Keys.onEnterPressed: event => {
            event.accepted = true;
            root.accepted();
        }

        Text {
            anchors.fill: parent
            verticalAlignment: Text.AlignVCenter
            visible: input.text.length === 0 && input.preeditText.length === 0
            text: root.placeholder
            color: Lithic.fg3
            elide: Text.ElideRight
            font.family: Lithic.font.sans
            font.pixelSize: Math.round(13 * root.unit)
        }
    }

    // the eye: shows a secret while it is on
    Item {
        id: eye
        visible: root.secret
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(32 * root.unit)
        height: root.height

        Glyph {
            anchors.centerIn: parent
            name: root._revealed ? "visibility_off" : "visibility"
            size: 16
            ink: eyeHover.hovered ? Lithic.fg : Lithic.fg3
        }

        HoverHandler {
            id: eyeHover
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            onTapped: root._revealed = !root._revealed
        }
    }
}
