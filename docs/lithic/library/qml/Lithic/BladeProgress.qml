import QtQuick
import "spatial.js" as Spatial

Item {
    id: root

    property real value: 0
    property bool active: false
    property bool indeterminate: false
    property real _sweepPosition: -_segmentWidth

    readonly property real _value: Math.max(0, Math.min(1, value))
    readonly property real _segmentWidth: width * LithicTokens.size.bladeIndeterminateFraction
    property real _from: 0
    property real _to: 0
    property real _t: 1
    readonly property var _step: Spatial.bladeAt(_from, _to, _t)
    readonly property real _shown: _step.value
    readonly property bool _round: designProbe.rounded

    implicitWidth: LithicTokens.size.listMedium
    implicitHeight: LithicTokens.size.bladeTrack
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

    // only here to read the design's corners
    CutRect {
        id: designProbe
        visible: false
    }

    SpatialShape {
        anchors.fill: parent
        fill: Lithic.field
        path: Spatial.blade(width, height, 0, root._round)
    }

    SpatialShape {
        visible: !root.indeterminate && width >= 0.5
        width: root._shown * root.width
        height: root.height
        fill: Lithic.sel
        path: visible ? Spatial.blade(width, height, advance.running ? root._step.flex : 0, root._round) : ""
    }

    SpatialShape {
        visible: root.indeterminate
        x: sweep.running ? root._sweepPosition : (root.width - width) / 2
        width: root._segmentWidth
        height: root.height
        fill: Lithic.sel
        path: Spatial.blade(width, height, 0, root._round)
    }

    NumberAnimation {
        id: advance
        target: root
        property: "_t"
        from: 0
        to: 1
        duration: LithicTokens.motion.bladeFlex
    }

    NumberAnimation {
        id: sweep
        target: root
        property: "_sweepPosition"
        from: -root._segmentWidth
        to: root.width
        duration: Lithic.duration(LithicTokens.motion.sweep)
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
        loops: Animation.Infinite
        running: root.active && root.indeterminate
            && !Lithic.reduceMotion && root.visible
    }
}
