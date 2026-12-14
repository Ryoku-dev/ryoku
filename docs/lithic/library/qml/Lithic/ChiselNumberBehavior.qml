import QtQuick

// place, size and corner move on the style's spatial curve and may pass their end a little;
// an opacity never does. `mark` is for a small part on its own, such as a knob or a corner
Behavior {
    id: root
    property int duration: Lithic.style.motion.select
    property bool mark: false
    NumberAnimation {
        duration: Lithic.duration(root.duration)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: root.targetProperty.name === "opacity" ? Lithic.curveTint
            : root.mark ? Lithic.curveMark : Lithic.curveMove
    }
}
