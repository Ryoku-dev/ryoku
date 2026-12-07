import QtQuick
import QtQuick.Templates as T
import "spatial.js" as Spatial

T.Slider {
    id: root

    property string previewState: ""
    property string accessibleName: Lithic.tr("Value")
    // the plane the slider sits on: the nearest holder that names one (a SettingRow, a
    // ListEditor form), else the work pane
    property color plane: _holderPlane()

    readonly property real _scale: Lithic.scaleOf(root)
    readonly property bool _onField: Qt.colorEqual(plane, Lithic.field)

    function _holderPlane() {
        for (let item = parent; item; item = item.parent) {
            if (item.plane !== undefined && item.plane !== null)
                return item.plane
        }
        return Lithic.stone2
    }

    readonly property bool _hoverActive: enabled && (hovered || previewState === "hover")
    readonly property bool _focusActive: enabled && (visualFocus || previewState === "focus")
    readonly property real _keyboardStep: stepSize > 0
                                                  ? stepSize
                                                  : Math.abs(to - from) * LithicTokens.size.sliderKeyboardStep

    property real _wakeX: 0
    property real _energy: 0
    property int _direction: 1
    // settles after each turn, so onMoved still sees the value from before the move
    property real _previous: 0

    from: 0
    to: 100
    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    implicitWidth: LithicTokens.size.sliderWidth * root._scale
    implicitHeight: LithicTokens.size.sliderHeight * root._scale
    opacity: enabled ? 1 : Lithic.disabledOpacity
    handle: null

    Accessible.role: Accessible.Slider
    Accessible.name: accessibleName
    Keys.onPressed: function(event) {
        const minimum = Math.min(from, to);
        const maximum = Math.max(from, to);
        let next = value;
        if (event.key === Qt.Key_Left || event.key === Qt.Key_Down)
            next = value - _keyboardStep;
        else if (event.key === Qt.Key_Right || event.key === Qt.Key_Up)
            next = value + _keyboardStep;
        else if (event.key === Qt.Key_Home)
            next = minimum;
        else if (event.key === Qt.Key_End)
            next = maximum;
        else
            return;
        event.accepted = true;
        next = Math.max(minimum, Math.min(maximum, next));
        // this handler replaces the template's keys, so it reports the move itself
        if (next !== value) {
            value = next;
            moved();
        }
    }

    Component.onCompleted: _previous = visualPosition
    onVisualPositionChanged: Qt.callLater(root._settlePrevious)
    function _settlePrevious() {
        root._previous = root.visualPosition
    }

    onMoved: {
        const delta = visualPosition - _previous
        if (delta === 0 || Lithic.reduceMotion || !visible)
            return
        if (!wakeFrames.running)
            _wakeX = _previous
        _direction = delta > 0 ? 1 : -1
        _energy = Math.min(1, _energy + Math.abs(delta) * 5)
    }

    FrameAnimation {
        id: wakeFrames
        running: root._energy > 0 && root.visible
        onTriggered: {
            const step = Spatial.wakeStep({ x: root._wakeX, energy: root._energy }, root.visualPosition,
                                          Math.min(32, frameTime * 1000),
                                          LithicTokens.motion.wakeFollow, LithicTokens.motion.wakeSettle)
            root._wakeX = step.x
            root._energy = step.energy
        }
    }

    background: Item {
        id: track
        x: root.leftPadding
        y: root.topPadding
        width: root.availableWidth
        height: root.availableHeight

        readonly property real band: LithicTokens.size.sliderTrack * root._scale
        readonly property real hairline: LithicTokens.size.hairline
        readonly property string path: bandPath(width, band)

        function bandPath(length, thickness) {
            return Spatial.wake(length, height, thickness, root._wakeX, root._energy, root._direction,
                                LithicTokens.size.wakeReach * root._scale, LithicTokens.size.wakeSwell * root._scale,
                                designProbe.rounded)
        }

        // only here to read the design's corners
        CutRect {
            id: designProbe
            visible: false
        }

        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root._focusActive
            cut: LithicTokens.cut.mid
        }

        // a field band on a field plane carries the edge hairline a field has there,
        // so the range still shows
        SpatialShape {
            anchors.fill: parent
            fill: root._onField ? Lithic.edge : Lithic.field
            path: track.path
        }

        SpatialShape {
            visible: root._onField
            x: track.hairline
            width: Math.max(0, parent.width - track.hairline * 2)
            height: parent.height
            fill: Lithic.field
            path: visible ? track.bandPath(width, Math.max(0, track.band - track.hairline * 2)) : ""
        }

        Item {
            width: root.visualPosition * parent.width
            height: parent.height
            clip: true
            // a clip of no width clips nothing in Qt
            visible: width >= 0.5

            SpatialShape {
                width: track.width
                height: track.height
                fill: root._hoverActive ? Lithic.hoverFill(Lithic.sel) : Lithic.sel
                path: track.path

                ChiselColorBehavior on fill {
                    duration: root._hoverActive ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut
                }
            }
        }
    }
}
