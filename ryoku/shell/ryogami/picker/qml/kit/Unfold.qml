import QtQuick
import Lithic

// 0 to 1 on Lithic's open curve and back on its close curve, from wherever it is when it turns.
StateGroup {
    id: unfold

    property bool open: false
    property real value: 0

    states: State {
        name: "open"
        when: unfold.open
        PropertyChanges { target: unfold; value: 1 }
    }
    transitions: [
        Transition {
            to: "open"
            enabled: !Lithic.reduceMotion
            NumberAnimation {
                target: unfold
                property: "value"
                duration: Theme.slow
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Theme.curveOpen
            }
        },
        Transition {
            from: "open"
            enabled: !Lithic.reduceMotion
            NumberAnimation {
                target: unfold
                property: "value"
                duration: Theme.fold
                easing.type: Easing.BezierSpline
                easing.bezierCurve: Theme.curveClose
            }
        }
    ]
}
