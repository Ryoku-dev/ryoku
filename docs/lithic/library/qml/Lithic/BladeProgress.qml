import QtQuick
import "spatial.js" as Spatial

Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property real value: 0
    property bool active: false
    property bool indeterminate: false
    property real _sweepPosition: -_segmentWidth

    readonly property real _value: Math.max(0, Math.min(1, value))
    readonly property real _segmentWidth: width * root._s.size.bladeIndeterminateFraction
    property real _from: 0
    property real _to: 0
    property real _t: 1
    readonly property var _step: Spatial.bladeAt(_from, _to, _t)
    readonly property real _shown: _step.value
    readonly property bool _round: designProbe.rounded

    implicitWidth: root._s.size.listMedium
    implicitHeight: root._s.size.bladeTrack
    // read on the item: a transform is not an Item, so it inherits no mirroring of its own
    readonly property bool _mirrored: LayoutMirroring.enabled
    transform: Scale { origin.x: root.width / 2; xScale: root._mirrored ? -1 : 1 }
    clip: true

    Component.onCompleted: {
        _from = _value
        _to = _value
    }
    on_ValueChanged: {
        const shown = _shown
        advance.stop()
        _to = _value
        if (_value === 0 || Lithic.reduceMotion || !visible) {
            _from = _value
            _t = 1
            return
        }
        _from = shown
        _t = 0
        advance.start()
    }

    readonly property bool _gapped: root._s.look.progress === "gap"
    readonly property real _between: _gapped ? root._s.size.progressGap : 0
    readonly property real _stop: root._s.size.progressStop

    // Material leaves a gap after the part that is done and marks where it ends
    component Run: CutRect {
        property real from: 0
        property real to: 0
        x: from
        width: Math.max(0, to - from)
        height: root.height
        visible: width >= 0.5
        part: "progress"
    }
    Loader {
        anchors.fill: parent
        active: root._gapped
        sourceComponent: Component {
            Item {
                id: loop
                property real clock: 0
                readonly property var _ease: Spatial.curve([0.3, 0, 0.8, 0.15])
                function at(start, span) { return root.width * _ease(Math.max(0, Math.min(1, (clock - start) / span))); }
                readonly property real _head: at(0, 1000)
                readonly property real _tail: at(250, 1000)
                readonly property real _head2: at(650, 850)
                readonly property real _tail2: at(900, 850)
                readonly property real _done: root._shown * root.width

                Run {
                    fill: Lithic.paint("progressRest", root._s)
                    from: root.indeterminate ? (loop._head > 0 ? loop._head + root._between : 0)
                        : loop._done > 0 ? loop._done + root._between : 0
                    to: root.width
                }
                Run {
                    visible: root.indeterminate && width >= 0.5
                    fill: Lithic.paint("progressRest", root._s)
                    from: loop._head2 > 0 ? loop._head2 + root._between : 0
                    to: loop._tail - root._between
                }
                Run {
                    visible: root.indeterminate && loop._head2 > 0 && width >= 0.5
                    fill: Lithic.paint("progressRest", root._s)
                    from: 0
                    to: loop._tail2 - root._between
                }
                Run {
                    fill: Lithic.paint("progress", root._s)
                    from: root.indeterminate ? loop._tail : 0
                    to: root.indeterminate ? loop._head : loop._done
                }
                Run {
                    visible: root.indeterminate && width >= 0.5
                    fill: Lithic.paint("progress", root._s)
                    from: loop._tail2
                    to: loop._head2
                }
                Run {
                    visible: !root.indeterminate && loop._done < root.width - root._stop
                    fill: Lithic.paint("progressStop", root._s)
                    from: root.width - root._stop
                    to: root.width
                }
                NumberAnimation on clock {
                    from: 0
                    to: 1750
                    duration: 1750
                    loops: Animation.Infinite
                    running: root.active && root.indeterminate && !Lithic.reduceMotion && root.visible
                }
            }
        }
    }

    // only here to read the design's corners
    CutRect {
        id: designProbe
        visible: false
    }

    SpatialShape {
        anchors.fill: parent
        visible: !root._gapped
        fill: Lithic.paint("progressRest", root._s)
        path: Spatial.blade(width, height, 0, root._round)
    }

    SpatialShape {
        visible: !root._gapped && !root.indeterminate && width >= 0.5
        width: root._shown * root.width
        height: root.height
        fill: Lithic.paint("progress", root._s)
        path: visible ? Spatial.blade(width, height, advance.running && !root._s.look.layer ? root._step.flex : 0, root._round) : ""
    }

    SpatialShape {
        visible: root.indeterminate && !root._gapped
        x: sweep.running ? root._sweepPosition : (root.width - width) / 2
        width: root._segmentWidth
        height: root.height
        fill: Lithic.paint("progress", root._s)
        path: Spatial.blade(width, height, 0, root._round)
    }

    NumberAnimation {
        id: advance
        target: root
        property: "_t"
        from: 0
        to: 1
        duration: Lithic.style.motion.bladeFlex
    }

    NumberAnimation {
        id: sweep
        target: root
        property: "_sweepPosition"
        from: -root._segmentWidth
        to: root.width
        duration: Lithic.duration(Lithic.style.motion.sweep)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
        loops: Animation.Infinite
        running: root.active && root.indeterminate
            && !Lithic.reduceMotion && root.visible
    }
}
