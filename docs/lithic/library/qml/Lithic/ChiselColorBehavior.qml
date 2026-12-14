import QtQuick

Behavior {
    id: root
    property int duration: Lithic.style.motion.hoverIn
    ColorAnimation {
        duration: Lithic.duration(root.duration)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curveTint
    }
}
