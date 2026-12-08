import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "look"

// Regenerate | ▾ (run again on another model). While writing it is Stop;
// after an error it is Retry.
Row {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property bool streaming: false
    property bool failed: false
    property bool escHint: true
    property string cursor: ""            // "main" | "menu"
    property bool ring: false
    property bool menuOpen: false
    signal main()
    signal menu()
    spacing: 1
    readonly property color ink: Look.material ? Lithic.containerInk : Lithic.goldInk
    readonly property color rest: Look.material ? Lithic.alpha(Lithic.sel, 0.1) : "transparent"
    Shape {
        id: mainPart
        cutSize: Look.cutRow
        cutTopRight: root.streaming ? cut : 0
        cutBottomRight: root.streaming ? cut : 0
        height: Math.round(30 * root.s)
        width: lab.implicitWidth + Math.round(20 * root.s)
        readonly property bool hovered: leftArea.containsMouse || (root.ring && root.cursor === "main")
        fill: leftArea.pressed ? Look.press : mainPart.hovered ? (Look.material ? Lithic.hoverFill(root.rest) : Look.hover) : root.rest
        Accessible.role: Accessible.Button
        Accessible.name: lab.word
        Accessible.onPressAction: root.main()
        Row {
            id: lab
            readonly property string word: root.streaming ? I18n.tr("Stop") : root.failed ? I18n.tr("Retry") : I18n.tr("Regenerate")
            anchors.centerIn: parent
            spacing: Math.round(5 * root.s)
            Symbol { anchors.verticalCenter: parent.verticalCenter; name: root.streaming ? "stop_circle" : "refresh"; size: 16; ink: root.streaming ? Lithic.fg : root.ink }
            Text2 { anchors.verticalCenter: parent.verticalCenter; text: lab.word; px: 12; w: Font.Medium; color: root.streaming ? Lithic.fg : root.ink }
            KeyCap { anchors.verticalCenter: parent.verticalCenter; visible: root.streaming && root.escHint; key: "Esc" }
        }
        MouseArea { id: leftArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.main() }
        FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: root.ring && root.cursor === "main"; cut: Look.cutRow }
    }
    Shape {
        id: menuPart
        visible: !root.streaming
        cutSize: Look.cutRow
        cutTopLeft: 0
        cutBottomLeft: 0
        height: Math.round(30 * root.s)
        width: Math.round(22 * root.s)
        readonly property bool hovered: rightArea.containsMouse || root.menuOpen || (root.ring && root.cursor === "menu")
        fill: menuPart.hovered ? (Look.material ? Lithic.hoverFill(root.rest) : Look.hover) : root.rest
        Accessible.role: Accessible.ButtonMenu
        Accessible.name: I18n.tr("Regenerate with another model")
        Accessible.onPressAction: root.menu()
        Symbol { anchors.centerIn: parent; name: "expand_more"; size: 16; ink: root.ink }
        MouseArea { id: rightArea; anchors.fill: parent; hoverEnabled: true; cursorShape: Qt.PointingHandCursor; onClicked: root.menu() }
        FocusRing { anchors.fill: parent; anchors.margins: -outset; keyboardFocusVisible: root.ring && root.cursor === "menu"; cut: Look.cutRow }
    }
}
