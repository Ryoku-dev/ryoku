pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// a key chord as cut keycaps; `lit` hardens their edges, pulse() presses them left to right.
// The page passes the key names already translated
Row {
    id: root

    property var keys: []
    property bool lit: false

    spacing: 4

    function pulse() {
        for (let i = 0; i < capRepeater.count; i++) {
            const cap = capRepeater.itemAt(i);
            if (cap)
                cap.flash();
        }
    }

    Repeater {
        id: capRepeater
        model: root.keys

        CutRect {
            id: cap
            required property int index
            required property string modelData

            // 0 at rest, 1 at the bottom of the press
            property real _press: 0
            property real _lit: root.lit ? 1 : 0

            ChiselNumberBehavior on _lit {
                duration: LithicTokens.motion.hoverIn
            }

            function flash() {
                press.stop();
                cap._press = 0;
                if (!Lithic.reduceMotion)
                    press.start();
            }

            height: 28
            width: Math.max(28, keyLabel.implicitWidth + 16)
            cut: LithicTokens.cut.small
            fill: Lithic.mix(Lithic.planes().card, Lithic.sel, cap._press)
            strokeWidth: 1
            strokeColor: Lithic.mix(Lithic.mix(Lithic.vein, Lithic.fg2, cap._lit), Lithic.sel, cap._press)
            transform: Translate { y: cap._press }

            Label {
                id: keyLabel
                anchors.centerIn: parent
                text: cap.modelData
                typeRole: "mono"
                font.pixelSize: 12
                lineHeight: 16
                ink: Lithic.mix(Lithic.fg, Lithic.onSel, cap._press)
            }

            SequentialAnimation {
                id: press
                PauseAnimation {
                    duration: cap.index * 30
                }
                NumberAnimation {
                    target: cap
                    property: "_press"
                    to: 1
                    duration: Lithic.duration(LithicTokens.motion.press)
                    easing.type: Easing.OutCubic
                }
                NumberAnimation {
                    target: cap
                    property: "_press"
                    to: 0
                    duration: Lithic.duration(150)
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: Lithic.curve
                }
            }
        }
    }
}
