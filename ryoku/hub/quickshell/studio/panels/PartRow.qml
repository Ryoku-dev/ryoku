import QtQuick
import Lithic

// a part a layer may wear, as a switch; its own settings show only while it is on
Column {
    id: root
    property string title: ""
    property bool on: false
    default property alias settings: inner.data
    signal switched(bool on)

    spacing: LithicTokens.space.s2
    Item {
        width: parent.width
        height: toggle.height
        Label {
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - toggle.width - LithicTokens.space.s2
            text: root.title
            typeRole: "label"
        }
        TapHandler {
            onTapped: root.switched(!root.on)
        }
        Toggle {
            id: toggle
            anchors.right: parent.right
            Accessible.name: root.title
            Binding on checked {
                value: root.on
            }
            onToggled: root.switched(checked)
        }
    }
    Column {
        id: inner
        visible: root.on
        x: LithicTokens.space.s2
        width: parent.width - x
        spacing: LithicTokens.space.s2
        bottomPadding: LithicTokens.space.s2
    }
}
