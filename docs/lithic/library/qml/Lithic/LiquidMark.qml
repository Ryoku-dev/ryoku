import QtQuick
import "spatial.js" as Spatial

// rests as a CutRect, so it wears the design in use like any plane
Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    // a new key glides to its place, the same key follows its place live
    property var key
    property real targetX: 0
    property real targetY: 0
    property real targetWidth: 0
    property real targetHeight: 0
    property bool vertical: true
    // false sets it down without a glide
    property bool animate: true
    property color fill: Lithic.sel
    property color strokeColor: "transparent"
    property real strokeWidth: 0
    property real cut: part !== "" ? rest.partCut(part, "") : LithicTokens.cut.small
    // the part the style files shape it by
    property string part: ""
    // how the mark changes place: "liquid" runs there with its front ahead of its tail, "slide" glides, "grow" opens at the new
    // place from its middle while the old one fades, "fade" only fades
    property string move: root._s.look.mark
    property string design: ""
    readonly property bool moving: glide.running
    property rect _left: Qt.rect(0, 0, 0, 0)
    property real _come: 1

    function jump() {
        glide.stop();
        come.stop();
        root._come = 1;
        root._rest = root.key;
        root._settle();
    }

    property var _rest
    property var _from: null
    property real _t: 0
    property int _span: 0
    property real _start: 0
    property real _end: 0
    // for a host whose new place is bound before its new key
    property real _prevStart: 0
    property real _prevEnd: 0
    property bool _prevFresh: false

    readonly property real _targetStart: root.vertical ? root.targetY : root.targetX
    readonly property real _targetEnd: root.vertical ? root.targetY + root.targetHeight : root.targetX + root.targetWidth
    readonly property real _crossStart: root.vertical ? root.targetX : root.targetY
    readonly property real _crossLength: Math.max(0, root.vertical ? root.targetWidth : root.targetHeight)

    x: root.vertical ? root._crossStart : root._start
    y: root.vertical ? root._start : root._crossStart
    width: root.vertical ? root._crossLength : Math.max(0, root._end - root._start)
    height: root.vertical ? Math.max(0, root._end - root._start) : root._crossLength

    function _settle() {
        root._start = root._targetStart;
        root._end = root._targetEnd;
    }

    function _follow() {
        if (glide.running) {
            // a place bound after its key lands before the first frame, so time the glide by it
            if (root._t === 0)
                root._span = Spatial.glideDuration(root._targetStart - root._from.start,
                                                   Lithic.style.motion.glide, Lithic.style.motion.glideMax);
            root._sample();
            return;
        }
        if (root.key !== root._rest)
            return;
        if (!root._prevFresh) {
            root._prevStart = root._start;
            root._prevEnd = root._end;
            root._prevFresh = true;
            Qt.callLater(() => root._prevFresh = false);
        }
        root._settle();
    }

    function _sample() {
        if (root.move === "slide") {
            root._start = root._from.start + (root._targetStart - root._from.start) * root._t;
            root._end = root._from.end + (root._targetEnd - root._from.end) * root._t;
            return;
        }
        const step = Spatial.glideAt(root._from, { start: root._targetStart, end: root._targetEnd }, root._t);
        root._start = step.start;
        root._end = step.end;
    }

    on_TargetStartChanged: root._follow()
    on_TargetEndChanged: root._follow()
    on_TChanged: {
        if (glide.running)
            root._sample();
    }

    onKeyChanged: {
        const placed = root._rest !== undefined && root._end > root._start;
        const painted = root._prevFresh && !glide.running
            ? { start: root._prevStart, end: root._prevEnd }
            : { start: root._start, end: root._end };
        root._rest = root.key;
        root._prevFresh = false;
        if (!placed || !root.animate || Lithic.reduceMotion || !(root._targetEnd > root._targetStart)) {
            root.jump();
            return;
        }
        glide.stop();
        if (root.move === "grow" || root.move === "fade") {
            root._left = root.vertical ? Qt.rect(root._crossStart, painted.start, root._crossLength, painted.end - painted.start)
                                       : Qt.rect(painted.start, root._crossStart, painted.end - painted.start, root._crossLength);
            root._settle();
            come.restart();
            return;
        }
        root._from = painted;
        root._span = Spatial.glideDuration(root._targetStart - painted.start,
                                           Lithic.style.motion.glide, Lithic.style.motion.glideMax);
        root._t = 0;
        root._sample();
        glide.start();
    }

    Component.onCompleted: root.jump()

    NumberAnimation {
        id: glide
        target: root
        property: "_t"
        from: 0
        to: 1
        duration: root.move === "slide" ? root._s.motion.spatial : root._span
        easing.type: root.move === "slide" ? Easing.BezierSpline : Easing.Linear
        easing.bezierCurve: Lithic.curveMove
        onFinished: root._settle()
    }

    NumberAnimation {
        id: come
        target: root
        property: "_come"
        from: 0
        to: 1
        duration: root._s.motion.select
        easing.type: Easing.BezierSpline
        easing.bezierCurve: root.move === "grow" ? Lithic.curveMove : Lithic.curveTint
    }
    CutRect {
        visible: come.running
        x: root._left.x - root.x
        y: root._left.y - root.y
        width: root._left.width
        height: root._left.height
        opacity: Math.max(0, 1 - root._come * 2)
        fill: root.fill
        part: root.part
        cut: root.cut
        design: root.design
    }

    CutRect {
        id: rest
        anchors.horizontalCenter: parent.horizontalCenter
        width: root.move === "grow" ? parent.width * (0.4 + 0.6 * root._come) : parent.width
        height: parent.height
        opacity: Math.min(1, root._come * 2)
        part: root.part
        fill: root.fill
        strokeColor: root.strokeColor
        strokeWidth: root.strokeWidth
        cut: root.cut
        design: root.design
    }
}
