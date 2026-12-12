pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls

ComboBox {
    id: root
    property Item glassSample: null
    implicitHeight: 34
    leftPadding: 12
    rightPadding: 28
    contentItem: LabelText {
        text: root.displayText
        font.pixelSize: 12
        verticalAlignment: Text.AlignVCenter
        elide: Text.ElideRight
    }
    indicator: LabelText {
        x: root.width - width - 10
        y: (root.height - height) / 2
        text: "⌄"
        font.pixelSize: 16
    }
    background: GlassPanel {
        sample: root.glassSample
        radius: 12
        tint: root.down ? .39 : .25
    }
    delegate: ItemDelegate {
        required property int index
        required property var modelData
        width: root.width - 10
        height: 33
        highlighted: root.highlightedIndex === index
        contentItem: LabelText {
            text: parent.modelData
            font.pixelSize: 12
            verticalAlignment: Text.AlignVCenter
        }
        background: Rectangle {
            radius: 8
            color: parent.highlighted ? "#35ffffff" : "transparent"
        }
    }
    popup: Popup {
        y: root.height + 4
        width: root.width
        height: Math.min(280, list.contentHeight + 10)
        padding: 5
        popupType: Popup.Item
        contentItem: ListView {
            id: list
            clip: true
            model: root.delegateModel
            currentIndex: root.highlightedIndex
            ScrollBar.vertical: ScrollBar {}
        }
        background: GlassPanel {
            sample: root.glassSample
            tint: .60
            radius: 14
        }
    }
}
