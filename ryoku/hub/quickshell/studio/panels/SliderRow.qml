import QtQuick
import Lithic

// a slider under its name, its value at the line's end. Each drag hands out a key of its own,
// so it is one Undo step
Column {
    id: root
    property string title: ""
    property string shown: ""
    property real value: 0
    property alias from: slider.from
    property alias to: slider.to
    property alias stepSize: slider.stepSize
    property string key: ""
    signal moved(real value, string key)

    spacing: LithicTokens.space.s1
    Item {
        width: parent.width
        height: name.implicitHeight
        Label {
            id: name
            width: parent.width - said.width - LithicTokens.space.s2
            text: root.title
            typeRole: "label"
            inkRole: "fg2"
        }
        Label {
            id: said
            anchors.right: parent.right
            text: root.shown
            typeRole: "monoSm"
            inkRole: "fg3"
            numeric: true
        }
    }
    Slider {
        id: slider
        width: parent.width
        accessibleName: root.title
        Binding on value {
            value: root.value
        }
        onPressedChanged: if (pressed) root.key = root.title + ":" + Date.now()
        onMoved: root.moved(Math.round(value * 1000) / 1000, root.key)
    }
}
