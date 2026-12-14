import QtQuick
import Lithic

// A bot's state as a mark and a word, in the desktop's own state colours.
Row {
    id: root

    property string status: "ready"
    property color plain: Lithic.fg2
    property bool tinted: true
    readonly property real unit: Lithic.scaleOf(root)
    readonly property color ink: !tinted ? plain : status === "needs" ? Lithic.amber : status === "working" ? Lithic.lapis : plain

    spacing: Math.round(5 * unit)

    Item {
        anchors.verticalCenter: parent.verticalCenter
        visible: root.status !== "ready"
        width: Math.round(12 * root.unit)
        height: width

        Working {
            anchors.centerIn: parent
            visible: root.status === "working"
            active: visible
            size: parent.width
            ink: root.ink
            body: Lithic.alpha(root.ink, 0.3)
        }
        Glyph {
            anchors.centerIn: parent
            visible: root.status !== "working"
            size: 14
            filled: true
            ink: root.ink
            name: ({ needs: "front_hand", paused: "pause", scheduled: "schedule" })[root.status] ?? ""
        }
    }
    Label {
        anchors.verticalCenter: parent.verticalCenter
        text: Words.states[root.status] ?? ""
        typeRole: "caption"
        ink: root.ink
    }
}
