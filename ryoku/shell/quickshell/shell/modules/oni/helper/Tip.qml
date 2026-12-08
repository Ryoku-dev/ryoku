pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "look"

// A tooltip: a name, and the keys that do the same, under its control
Bubble {
    id: root
    property string text: ""
    property var keys: []
    cutSize: Look.cutTip
    fill: Look.material ? Lithic.mix(Lithic.fg, Lithic.ground, 0.12) : Look.bubble
    stroke: Look.material ? "transparent" : Look.bubbleStroke
    width: row.implicitWidth + Math.round(20 * root.s)
    height: Math.round(28 * root.s)
    Row {
        id: row
        anchors.centerIn: parent
        spacing: Math.round(6 * root.s)
        Text2 {
            anchors.verticalCenter: parent.verticalCenter
            text: root.text; px: 12; w: Font.Medium
            color: Look.material ? Lithic.ground : Lithic.fg
        }
        Repeater {
            model: root.keys
            KeyCap {
                required property string modelData
                y: (row.height - height) / 2
                key: modelData
                onAccent: Look.material
                ink: Look.material ? Lithic.alpha(Lithic.ground, 0.75) : Lithic.fg3
            }
        }
    }
}
