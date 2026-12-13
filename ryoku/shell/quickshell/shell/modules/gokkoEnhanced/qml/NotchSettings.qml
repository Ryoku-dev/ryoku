pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls

Column {
    id: root
    required property var desk
    spacing: 9
    LabelText {
        text: root.desk.output
        font.bold: true
    }
    Repeater {
        model: [["shape", "Shape", ["Island", "Notch"]], ["hide", "Compact view", ["Visible", "Hidden"]], ["idle", "Idle activity", ["None", "Music", "Weather", "Duo"]], ["material", "Expanded view", ["Black", "Glass", "Photo"]], ["position", "Alignment", ["Left", "Centre", "Right"]], ["shared", "Widget layout", ["Per Space", "Shared"]], ["width", "Width", null, 160, 420], ["inset", "Top margin", null, 0, 48]]
        delegate: Rectangle {
            id: row
            required property var modelData
            readonly property string key: modelData[0]
            width: root.width
            height: 54
            color: "#13ffffff"
            radius: 11
            LabelText {
                x: 14
                height: parent.height
                width: parent.width * .43
                text: row.modelData[1]
            }
            GlassComboBox {
                visible: !!row.modelData[2]
                width: parent.width * .49
                anchors.verticalCenter: parent.verticalCenter
                anchors.right: parent.right
                anchors.rightMargin: 10
                model: row.modelData[2] || []
                currentIndex: root.desk.notch[row.key]
                onActivated: i => root.desk.configure(row.key, i)
            }
            RangeControl {
                visible: !row.modelData[2]
                width: parent.width * .49
                anchors.verticalCenter: parent.verticalCenter
                anchors.right: parent.right
                anchors.rightMargin: 10
                from: row.modelData[3] ?? 0
                to: row.modelData[4] ?? 100
                value: root.desk.notch[row.key]
                onMoved: root.desk.configure(row.key, Math.round(value))
            }
        }
    }
    Field {
        visible: root.desk.notch.material === 2
        width: parent.width
        placeholderText: "Absolute image path"
        text: root.desk.notch.photo
        onEditingFinished: root.desk.configure("photo", text.trim())
    }
    Flow {
        width: parent.width
        spacing: 6
        Chip {
            text: "Edit widgets"
            onClicked: root.desk.overlay = "Island modules"
        }
        Chip {
            text: "Dock settings"
            onClicked: root.desk.overlay = "Dock settings"
        }
        Chip {
            text: "Shared controls"
            onClicked: root.desk.overlay = "Settings"
        }
    }
}
