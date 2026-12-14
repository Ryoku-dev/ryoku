pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Layouts
import Quickshell
import Lithic

// A titled list of rows, on the plane each style gives a list. Rows keep their
// delegates by id, so a fresh snapshot never takes the keyboard or the pointer away.
ColumnLayout {
    id: root

    property string title: ""
    property string note: ""
    property color noteInk: Lithic.fg3
    property var rows: []
    property alias delegate: list.delegate
    property alias tools: side.data
    default property alias extra: foot.data

    readonly property real unit: Lithic.scaleOf(root)
    readonly property bool ruled: Lithic.style.look.rows === "ruled"

    Layout.fillWidth: true
    spacing: LithicTokens.space.s2 * unit

    RowLayout {
        Layout.fillWidth: true
        Layout.minimumHeight: side.implicitHeight
        spacing: LithicTokens.space.s2 * root.unit

        Label {
            text: root.title
            typeRole: "title"
            Accessible.role: Accessible.Heading
        }
        Label {
            Layout.fillWidth: true
            text: root.note
            typeRole: "label"
            numeric: true
            ink: root.noteInk
        }
        Row {
            id: side
            spacing: LithicTokens.space.s1 * root.unit
        }
    }

    Column {
        id: foot
        Layout.fillWidth: true
    }

    Item {
        Layout.fillWidth: true
        Layout.topMargin: foot.implicitHeight > 0 ? 0 : -root.spacing
        visible: root.rows.length > 0
        implicitHeight: column.implicitHeight

        CutRect {
            anchors.fill: parent
            visible: root.ruled
            part: "card"
            strokeColor: Lithic.paint("cardStroke")
            strokeWidth: LithicTokens.size.hairline
        }
        ColumnLayout {
            id: column
            width: parent.width
            spacing: root.ruled ? 0 : Lithic.style.size.settingsRowGap * root.unit

            Repeater {
                id: list
                model: ScriptModel {
                    values: root.rows
                    objectProp: "id"
                }
            }
        }
    }
}
