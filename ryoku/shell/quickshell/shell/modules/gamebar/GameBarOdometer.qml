pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// Mechanical rolling numeric drum (inspired by LithicOsd): each digit wheel
// rolls smoothly to the new value with staggered higher-order places. Snaps
// immediately under reduced motion.
Row {
    id: root

    property int value: 0
    property int digits: 2
    property real size: 22
    property color ink: Lithic.fg
    property color quietInk: Lithic.alpha(Lithic.fg3, 0.5)
    property int duration: 300
    property bool animate: true

    readonly property real lineHeight: Math.ceil(root.size * 1.18)

    TextMetrics {
        id: digitMetrics
        font.family: Lithic.font.mono
        font.pixelSize: root.size
        font.weight: Font.DemiBold
        text: "0"
    }

    Repeater {
        model: root.digits

        delegate: Item {
            id: wheel

            required property int index
            readonly property int place: root.digits - 1 - wheel.index
            readonly property real unit: Math.pow(10, wheel.place)
            readonly property int target: Math.floor(Math.max(0, root.value) / wheel.unit)
            readonly property bool lead: wheel.place > 0 && root.value < wheel.unit
            property real turn: 0
            readonly property int low: Math.floor(wheel.turn)
            readonly property real frac: wheel.turn - wheel.low

            width: Math.ceil(digitMetrics.advanceWidth)
            height: root.lineHeight
            clip: true

            Component.onCompleted: {
                if (Lithic.reduceMotion || !root.animate)
                    wheel.turn = wheel.target;
                else
                    wheel.roll(Math.max(0, wheel.target - 6));
            }
            onTargetChanged: wheel.roll(wheel.turn)

            Connections {
                target: root
                function onAnimateChanged() {
                    if (!root.animate) {
                        spin.stop();
                        wheel.turn = wheel.target;
                    }
                }
            }

            function roll(from) {
                spin.stop();
                if (Lithic.reduceMotion || !root.animate) {
                    wheel.turn = wheel.target;
                    return;
                }
                const gap = wheel.target - from;
                spin.from = Math.abs(gap) > 10 ? wheel.target - (gap > 0 ? 10 : -10) : from;
                spin.to = wheel.target;
                spin.start();
            }

            NumberAnimation {
                id: spin
                target: wheel
                property: "turn"
                duration: Lithic.duration(root.duration + wheel.place * 70)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Lithic.curve
            }

            Text {
                y: -wheel.frac * wheel.height
                opacity: Math.max(0, 1 - wheel.frac * 1.7)
                width: wheel.width
                height: wheel.height
                text: String(((wheel.low % 10) + 10) % 10)
                color: wheel.lead ? root.quietInk : root.ink
                font: digitMetrics.font
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                renderType: Text.CurveRendering
            }
            Text {
                visible: wheel.frac > 0.001
                y: (1 - wheel.frac) * wheel.height
                opacity: Math.max(0, wheel.frac * 1.7 - 0.7)
                width: wheel.width
                height: wheel.height
                text: String(((wheel.low + 1) % 10 + 10) % 10)
                color: wheel.lead ? root.quietInk : root.ink
                font: digitMetrics.font
                horizontalAlignment: Text.AlignHCenter
                verticalAlignment: Text.AlignVCenter
                renderType: Text.CurveRendering
            }
        }
    }
}
