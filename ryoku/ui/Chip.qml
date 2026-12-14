pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Templates as T
import Lithic as L

// one chip of a wrapping run; its host says what it stands for and whether it is on
T.AbstractButton {
    id: chip

    property bool on: false
    property real widest: Infinity

    readonly property var _s: L.Lithic.styleOf(chip)
    readonly property string look: on ? "chipOn" : "chip"
    readonly property color ink: L.Lithic.paint(look + "Ink", _s)

    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    implicitWidth: Math.min(inside.implicitWidth + _s.size.filterInset * 2, widest)
    implicitHeight: _s.size.filterHeight

    Accessible.name: text
    Accessible.checked: on

    background: Item {
        L.FocusRing {
            anchors.fill: parent
            anchors.margins: -outset
            keyboardFocusVisible: chip.visualFocus
            part: chip.look
        }
        L.CutRect {
            anchors.fill: parent
            part: chip.look
            partTo: "chipPress"
            morph: chip.down ? 1 : 0
            fill: L.Lithic.stateFill(L.Lithic.paint(chip.look, chip._s), chip.ink, chip.hovered, chip.down)
            strokeColor: chip.on ? "transparent" : L.Lithic.paint("chipStroke", chip._s)
            strokeWidth: chip._s.size.filterStroke
            pressSource: chip
            pressInk: chip.ink
            L.ChiselColorBehavior on fill { duration: L.Lithic.style.motion.hoverIn }
            L.ChiselNumberBehavior on morph { duration: L.Lithic.style.motion.press }
        }
    }
    contentItem: Item {
        Row {
            id: inside
            anchors.centerIn: parent
            spacing: chip._s.size.plaqueGap
            L.Glyph {
                visible: chip.on && size > 0
                anchors.verticalCenter: parent.verticalCenter
                name: "check"
                size: chip._s.size.filterCheck
                width: size
                height: size
                ink: chip.ink
            }
            L.Label {
                width: Math.min(implicitWidth, chip.widest - chip._s.size.filterInset * 2)
                text: chip.text
                typeRole: "label"
                ink: chip.ink
            }
        }
    }
}
