import QtQuick
import Lithic
import "../core"

// a compact search well, 34u tall: a hairline cut well with the search glyph, the query in
// Lithic sans and a clear mark once there is text. It does not filter anything itself: the
// page reads `text` and moves its own control to the best match. Return is `accepted()`;
// Escape clears the text, or with nothing typed hands the keys back (`dismissed()`); Up and
// Down go on to the page (`stepped(-1 | 1)`) so a list under the field moves while typing
Item {
    id: root

    property alias text: input.text
    property string placeholder: ""
    property real unit: Lithic.scaleOf(root) / 0.92
    readonly property bool editing: input.activeFocus

    signal accepted()
    signal dismissed()
    signal stepped(int by)

    implicitWidth: Math.round(260 * root.unit)
    implicitHeight: Math.round(34 * root.unit)

    function focusField() {
        input.forceActiveFocus(Qt.TabFocusReason);
    }

    function clear() {
        input.text = "";
    }

    // its placeholder names it already; a label beside it would print over the control the
    // page sets next to it
    Magnet {
        label: root.placeholder
        labelSide: "none"
        cursorShape: Qt.IBeamCursor
    }

    TapHandler {
        onTapped: root.focusField()
    }

    // the well (Lithic's own field surface is internal to it): field plane, edge hairline,
    // the hairline brightening while it has the keys
    CutRect {
        anchors.fill: parent
        cut: Math.round(6 * root.unit)
        fill: Pointer.target === root ? Lithic.mix(Lithic.field, Lithic.fg, 0.06) : Lithic.field
        strokeWidth: 1
        strokeColor: input.activeFocus ? Lithic.fg2 : Lithic.edge
        Behavior on fill { ColorAnimation { duration: Lithic.duration(160) } }
    }

    Glyph {
        id: glass
        x: Math.round(10 * root.unit)
        anchors.verticalCenter: parent.verticalCenter
        name: "search"
        size: 16
        ink: input.activeFocus ? Lithic.fg2 : Lithic.fg3
    }

    TextInput {
        id: input
        x: Math.round(34 * root.unit)
        width: root.width - x - (clearMark.visible ? clearMark.width : Math.round(12 * root.unit))
        anchors.verticalCenter: parent.verticalCenter
        clip: true
        color: Lithic.fg
        selectionColor: Lithic.sel
        selectedTextColor: Lithic.onSel
        selectByMouse: true
        maximumLength: 64
        font.family: Lithic.font.sans
        font.pixelSize: Math.round(13 * root.unit)
        activeFocusOnTab: true

        Keys.onPressed: event => {
            if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter) {
                event.accepted = true;
                root.accepted();
            } else if (event.key === Qt.Key_Escape) {
                event.accepted = true;
                if (input.text.length > 0)
                    input.text = "";
                else
                    root.dismissed();
            } else if (event.key === Qt.Key_Up || event.key === Qt.Key_Down) {
                event.accepted = true;
                root.stepped(event.key === Qt.Key_Up ? -1 : 1);
            }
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

    // the clear mark, only while there is something to clear
    Item {
        id: clearMark
        visible: input.text.length > 0
        anchors.right: parent.right
        anchors.verticalCenter: parent.verticalCenter
        width: Math.round(30 * root.unit)
        height: root.height

        Glyph {
            anchors.centerIn: parent
            name: "close"
            size: 14
            ink: clearHover.hovered ? Lithic.fg : Lithic.fg3
        }

        HoverHandler {
            id: clearHover
            cursorShape: Qt.PointingHandCursor
        }
        TapHandler {
            onTapped: {
                input.text = "";
                root.focusField();
            }
        }
    }
}
