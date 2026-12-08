import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// The answer window, shrunk by a click elsewhere while it writes: it keeps
// writing, and a click opens it again
Bubble {
    id: root
    property bool done: false
    property bool waiting: false          // an approval waits
    signal reopen()
    cutSize: Look.cutPill
    height: Math.round(36 * root.s)
    width: row.implicitWidth + Math.round(24 * root.s)
    Accessible.role: Accessible.Button
    Accessible.name: lab.text
    Accessible.onPressAction: root.reopen()
    Row {
        id: row
        anchors.centerIn: parent
        spacing: Math.round(8 * root.s)
        Working {
            anchors.verticalCenter: parent.verticalCenter
            visible: !root.done
            active: !root.done && !root.waiting
            size: Math.round(14 * root.s)
        }
        OniMark { anchors.verticalCenter: parent.verticalCenter; visible: root.done; size: Math.round(16 * root.s) }
        Text2 {
            id: lab
            anchors.verticalCenter: parent.verticalCenter
            text: root.waiting ? I18n.tr("Waiting for you…") : root.done ? I18n.tr("Answer ready") : I18n.tr("Writing…")
            px: 13
            w: Font.Medium
        }
    }
    MouseArea {
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: root.reopen()
    }
}
