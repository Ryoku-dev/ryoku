pragma ComponentBehavior: Bound
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

Plaque {
    id: chip

    property string label: ""
    property bool selected: false
    property real minWidth: 0
    readonly property color contentColor: chip.ink
    default property alias content: hold.data

    part: chip.selected ? "chipOn" : "chip"
    small: true
    kind: chip.selected ? "on" : "tonal"
    text: I18n.tr(chip.label)
    implicitWidth: Math.max(chip.minWidth, lbl.implicitWidth + chip.leftPadding + chip.rightPadding)
    leftPadding: Lithic.sp.s2
    rightPadding: Lithic.sp.s2

    readonly property bool engraved: Lithic.style.look.engraved
    tint: chip.engraved ? "transparent" : Lithic.paint(chip.selected ? "chipOnInk" : "chipInk")
    background: CutRect {
        part: chip.part
        partTo: "chipPress"
        morph: chip._held
        fill: chip.engraved ? chip._recipe.fill(chip._hoverActive, chip._pressActive)
            : Lithic.stateFill(Lithic.paint(chip.part), chip.ink, chip._hoverActive, chip._pressActive)
        strokeColor: chip.engraved || chip.selected ? "transparent" : Lithic.paint("chipStroke")
        strokeWidth: LithicTokens.size.hairline
        pressSource: chip
        pressInk: chip.ink
        ChiselColorBehavior on fill { duration: chip._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }

        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: chip._focusActive
            part: chip.part
        }
    }

    contentItem: Item {
        id: hold

        Label {
            id: lbl
            anchors.fill: parent
            verticalAlignment: Text.AlignVCenter
            horizontalAlignment: Text.AlignHCenter
            text: chip.text
            typeRole: "group"
            ink: chip.ink
            maximumLineCount: 1
        }
    }
}
