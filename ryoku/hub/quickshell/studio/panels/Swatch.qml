import QtQuick
import Lithic

// one colour, chosen with a press
Item {
    id: root
    property color color: "transparent"
    property string label: ""
    property bool chosen: false
    signal picked()

    width: 28
    height: 28
    activeFocusOnTab: true
    Accessible.role: Accessible.Button
    Accessible.name: root.label
    Accessible.checked: root.chosen
    Accessible.onPressAction: root.picked()
    Keys.onSpacePressed: root.picked()
    Keys.onReturnPressed: root.picked()
    FocusRing {
        x: -outset
        y: -outset
        width: root.width + outset * 2
        height: root.height + outset * 2
        cut: LithicTokens.cut.token
        keyboardFocusVisible: root.activeFocus
    }
    CutRect {
        anchors.fill: parent
        cut: LithicTokens.cut.token
        fill: root.color
        strokeColor: root.chosen ? Lithic.fg : Lithic.edge
        strokeWidth: root.chosen ? 2 : Lithic.style.size.hairline
    }
    Glyph {
        anchors.centerIn: parent
        visible: root.chosen
        name: "check"
        size: 16
        ink: Lithic.inkOn(root.color)
    }
    HoverHandler {
        cursorShape: Qt.PointingHandCursor
    }
    TapHandler {
        onTapped: root.picked()
    }
}
