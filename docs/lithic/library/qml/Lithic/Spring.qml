import QtQuick
import "spring.js" as Motion

// a value that goes to its target the way the style in use moves: on a spring that keeps its
// speed when the target changes, or over `duration` on the style's curve where it names no
// spring. `kind` is a key of the style files' spring group
QtObject {
    id: root

    property real target: 0
    property string kind: "mark"
    property int duration: Lithic.style.motion.select
    // the distance that no longer shows: half a pixel, or 0.002 of a share
    property real epsilon: 0.002
    property real value: 0
    property real velocity: 0
    readonly property bool moving: clock.running || timed.running
    readonly property var _spring: Lithic.style.spring[kind]

    property bool _placed: false
    Component.onCompleted: {
        land();
        _placed = true;
    }
    readonly property bool _still: Lithic.reduceMotion
    on_StillChanged: if (_still) land()

    // never assigns target, so a binding on it survives
    function land() {
        clock.stop();
        timed.stop();
        value = target;
        velocity = 0;
    }
    onTargetChanged: {
        if (!_placed || _still) {
            land();
        } else if (_spring[1] > 0) {
            clock.start();
        } else {
            timed.stop();
            timed.to = target;
            timed.start();
        }
    }

    property FrameAnimation clock: FrameAnimation {
        onTriggered: {
            const next = Motion.step(root.value, root.velocity, root.target, root._spring[0], root._spring[1],
                                     frameTime / Math.max(0.01, Lithic.motionScale));
            root.value = next[0];
            root.velocity = next[1];
            if (Math.abs(next[0] - root.target) < root.epsilon
                    && Math.abs(next[1]) < root.epsilon * Math.sqrt(root._spring[1]))
                root.land();
        }
    }
    property NumberAnimation timed: NumberAnimation {
        target: root
        property: "value"
        duration: Lithic.duration(root.duration)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curveMark
    }
}
