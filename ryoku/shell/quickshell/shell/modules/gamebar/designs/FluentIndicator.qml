pragma ComponentBehavior: Bound

import QtQuick
import Lithic
import "../look"

Rectangle {
    id: indicator

    property Item at: null
    readonly property real s: Lithic.scaleOf(indicator)

    x: at ? at.x + (at.width - width) / 2 : 0
    y: at ? at.y + at.height - height - Math.round(2 * indicator.s) : 0
    width: Math.round(16 * indicator.s)
    height: Math.max(3, Math.round(3 * indicator.s))
    radius: height / 2
    color: GameBarTone.select
    visible: at !== null && at.visible

    Behavior on x {
        NumberAnimation {
            duration: GameBarTone.dur(167)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: GameBarTone.fluentIn
        }
    }
}
