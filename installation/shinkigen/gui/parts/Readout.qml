import QtQuick
import Lithic

// one line of an instrument readout: a hairline above, the tag in mono 9u at the left, and
// its value (the children) from a fixed tag column on, vertically centred in a 34u row.
// The last row of a block sets `closed` to draw the hairline under it too
Item {
    id: root

    property real unit: 1
    property string tag: ""
    property bool closed: false
    property real tagWidth: Math.round(96 * root.unit)
    default property alias content: slot.data

    width: parent ? parent.width : 0
    height: Math.round(34 * root.unit)

    Rectangle {
        width: root.width
        height: 1
        color: Lithic.vein
    }

    Rectangle {
        visible: root.closed
        y: root.height - 1
        width: root.width
        height: 1
        color: Lithic.vein
    }

    Label {
        anchors.verticalCenter: parent.verticalCenter
        text: root.tag
        typeRole: "mono"
        inkRole: "fg3"
        font.pixelSize: Math.max(7, Math.round(9 * root.unit))
        font.letterSpacing: Math.round(12 * root.unit) / 10
    }

    Item {
        id: slot
        x: root.tagWidth
        width: root.width - slot.x
        height: root.height
    }
}
