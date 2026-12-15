import QtQuick
import Lithic
import Ryoku.Ui
import Ryoku.Ui.Singletons
import "../../shared/Singletons"

// A mode of the search. The printed look draws a key on the art; a style draws
// its filter chip, set on the launcher's pane so the art cannot drown its words.
Rectangle {
    id: root

    property real s: 1
    property string label: ""
    property bool active: false

    signal activated()

    readonly property color chipFill: Qt.tint(Theme.drawer, Lithic.paint(active ? "chipOn" : "chip"))
    readonly property color chipInk: Lithic.paint(active ? "chipOnInk" : "chipInk")
    readonly property var type: Lithic.typeStyle("label")

    implicitWidth: Theme.authored ? Math.max(48 * s, caption.implicitWidth + 20 * s)
        : caption.implicitWidth + 2 * Lithic.style.size.filterInset * s
    implicitHeight: (Theme.authored ? 24 : Lithic.style.size.filterHeight) * s
    radius: Theme.corner(active ? "chipOn" : tap.pressed ? "chipPress" : "chip", width, height,
        Math.max(2, LauncherConfig.radius * 0.18) * s)
    color: Theme.authored
        ? (active ? Theme.modeActive
            : (pointer.hovered ? (Tokens.light ? Qt.rgba(1, 1, 1, 0.88) : Qt.rgba(0, 0, 0, 0.88)) : Theme.modeIdle))
        : Lithic.stateFill(chipFill, chipInk, pointer.hovered, tap.pressed)
    border.width: Theme.authored ? 1 : active ? 0 : Lithic.style.size.filterStroke
    border.color: Theme.authored
        ? (active ? Theme.modeActive : (Tokens.light ? Qt.rgba(0, 0, 0, 0.24) : Qt.rgba(1, 1, 1, 0.24)))
        : Lithic.paint("chipStroke")

    Accessible.role: Accessible.Button
    Accessible.name: label
    Accessible.description: active ? I18n.tr("Active launcher mode") : I18n.tr("Launcher mode")
    Accessible.focusable: false
    Accessible.checkable: true
    Accessible.checked: active
    Accessible.selectable: true
    Accessible.selected: active
    Accessible.onPressAction: root.activated()

    Behavior on color {
        ColorAnimation { duration: Motion.selection; easing.type: Motion.ease; easing.bezierCurve: Motion.curveTint }
    }

    Text {
        id: caption
        anchors.centerIn: parent
        text: root.label
        color: Theme.authored ? (root.active ? Theme.modeActiveInk : Theme.bright) : root.chipInk
        font.family: Theme.mono
        font.pixelSize: (Theme.authored ? 9 : root.type.pixelSize) * root.s
        font.weight: Theme.authored ? Font.DemiBold : root.type.weight
        font.letterSpacing: 1.4 * root.s * Theme.tracking
    }

    HoverHandler {
        id: pointer
        cursorShape: Qt.PointingHandCursor
    }

    TapHandler {
        id: tap
        onTapped: root.activated()
    }
}
