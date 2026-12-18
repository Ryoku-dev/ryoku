import QtQuick
import Lithic
import "../core"

// a field written straight onto a surface (the identity card): its name above in 10u fg3
// with what is wrong beside it in jasper, then the text on a hairline 34u row that turns
// sel while written and jasper while wrong. A secret field carries a reveal toggle at its
// right end. The text follows `text` until the reader types; every keystroke is edited()
Item {
    id: root

    property string label: ""
    property string text: ""
    property string placeholder: ""
    // the error to show now (the page decides when one is due)
    property string error: ""
    property bool mono: false
    property bool secret: false
    property bool revealed: false
    property real unit: 1
    property real pixelSize: Math.round(13 * root.unit)
    property int maximumLength: 32767
    property bool readOnly: false

    readonly property bool editing: input.activeFocus
    readonly property real rowHeight: Math.round(34 * root.unit)
    readonly property real labelHeight: Math.round(14 * root.unit)

    signal edited(string text)
    signal accepted()

    implicitWidth: Math.round(240 * root.unit)
    implicitHeight: root.labelHeight + root.rowHeight

    function focusField() {
        input.forceActiveFocus(Qt.TabFocusReason);
        input.selectAll();
    }

    Text {
        id: name
        y: 0
        height: root.labelHeight
        verticalAlignment: Text.AlignTop
        text: root.label
        color: Lithic.fg3
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(10 * root.unit)
        renderType: Text.NativeRendering
    }

    Text {
        anchors.left: name.right
        anchors.leftMargin: Math.round(10 * root.unit)
        anchors.right: parent.right
        y: 0
        height: root.labelHeight
        verticalAlignment: Text.AlignTop
        horizontalAlignment: Text.AlignRight
        text: root.error
        color: Lithic.jasper
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(10 * root.unit)
        elide: Text.ElideRight
        renderType: Text.NativeRendering
        opacity: root.error.length > 0 ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Lithic.duration(180) } }
    }

    // the writing area: a control of its own, so the reticle brackets it
    Item {
        id: area
        y: root.labelHeight
        width: root.width - (root.secret ? eye.width : 0)
        height: root.rowHeight

        Magnet {
            id: magnet
            // the field names itself right above: the reticle brackets it without a second label
            label: ""
            cursorShape: Qt.IBeamCursor
        }

        TextInput {
            id: input
            anchors.fill: parent
            verticalAlignment: TextInput.AlignVCenter
            text: root.text
            maximumLength: root.maximumLength
            readOnly: root.readOnly
            echoMode: root.secret && !root.revealed ? TextInput.Password : TextInput.Normal
            passwordCharacter: "\u2022"
            color: Lithic.fg
            selectionColor: Lithic.sel
            selectedTextColor: Lithic.onSel
            selectByMouse: true
            clip: true
            activeFocusOnTab: true
            font.family: root.mono ? Lithic.font.mono : Lithic.font.sans
            font.pixelSize: root.pixelSize
            font.weight: root.pixelSize > 18 * root.unit ? Font.Medium : Font.Normal
            renderType: Text.NativeRendering
            onTextEdited: root.edited(input.text)
            // Return belongs to the field: TextInput's own accepted() lets the key travel on
            // to the frame, which would take it as Continue
            Keys.onReturnPressed: event => {
                event.accepted = true;
                root.accepted();
            }
            Keys.onEnterPressed: event => {
                event.accepted = true;
                root.accepted();
            }
        }

        Text {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            visible: input.text.length === 0 && input.preeditText.length === 0
            text: root.placeholder
            color: Lithic.fg3
            font: input.font
            elide: Text.ElideRight
            renderType: Text.NativeRendering
        }
    }

    // reveal the secret
    Item {
        id: eye
        visible: root.secret
        x: root.width - eye.width
        y: root.labelHeight
        width: root.secret ? Math.round(30 * root.unit) : 0
        height: root.rowHeight

        Magnet {
            id: eyeMagnet
            label: root.revealed ? T.tr("Hide") : T.tr("Show")
        }
        TapHandler {
            onTapped: root.revealed = !root.revealed
        }

        Text {
            anchors.right: parent.right
            anchors.verticalCenter: parent.verticalCenter
            text: root.revealed ? "visibility_off" : "visibility"
            color: eyeMagnet.hovered || root.revealed ? Lithic.sel : Lithic.fg3
            font.family: Lithic.font.icons
            font.pixelSize: Math.round(16 * root.unit)
            renderType: Text.NativeRendering
            Behavior on color { ColorAnimation { duration: Lithic.duration(160) } }
        }
    }

    // the line the text stands on
    Rectangle {
        y: root.labelHeight + root.rowHeight - 1
        width: root.width
        height: 1
        color: root.error.length > 0 ? Lithic.jasper
            : input.activeFocus ? Lithic.sel
            : magnet.hovered ? Lithic.fg3 : Lithic.vein
        Behavior on color { ColorAnimation { duration: Lithic.duration(180) } }
    }
}
