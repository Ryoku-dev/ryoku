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
    readonly property var _s: Lithic.styleOf(root)
    readonly property bool _pressActive: enabled && (pressed || previewState === "pressed")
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
                                                  : Math.abs(to - from) * root._s.size.sliderKeyboardStep

    property real _wakeX: 0
    property real _energy: 0
    property int _direction: 1
    // settles after each turn, so onMoved still sees the value from before the move
    property real _previous: 0

    from: 0
    to: 100
    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    implicitWidth: root._s.size.sliderWidth * root._scale
    implicitHeight: root._s.size.sliderHeight * root._scale
    opacity: enabled ? 1 : Lithic.disabledOpacity
    handle: null

    Accessible.role: Accessible.Slider
    Accessible.name: accessibleName
    Keys.onPressed: function(event) {
        const minimum = Math.min(from, to);
        const maximum = Math.max(from, to);
        let next = value;
        // mirrored: the scale starts at the right, so Left and Right turn round like Qt's own keys
        if (event.key === Qt.Key_Down || event.key === (root.mirrored ? Qt.Key_Right : Qt.Key_Left))
            next = value - _keyboardStep;
        else if (event.key === Qt.Key_Up || event.key === (root.mirrored ? Qt.Key_Left : Qt.Key_Right))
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

    Component.onCompleted: _previous = position
    onPositionChanged: Qt.callLater(root._settlePrevious)
    function _settlePrevious() {
        root._previous = root.position
    }

    onMoved: {
        const delta = position - _previous
        if (delta === 0 || Lithic.reduceMotion || !visible || _s.look.slider !== "wake")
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
            const step = Spatial.wakeStep({ x: root._wakeX, energy: root._energy }, root.position,
                                          Math.min(32, frameTime * 1000),
                                          Lithic.style.motion.wakeFollow, Lithic.style.motion.wakeSettle)
            root._wakeX = step.x
            root._energy = step.energy
        }
    }

    HoverHandler { cursorShape: Qt.PointingHandCursor }

    background: Item {
        id: face
        x: root.leftPadding
        y: root.topPadding
        width: root.availableWidth
        height: root.availableHeight
        // drawn from the start of the scale; mirrored, the drawing turns round as the pointer already does
        transform: Scale { origin.x: face.width / 2; xScale: root.mirrored ? -1 : 1 }

        FocusRing {
            readonly property bool _handle: root._s.look.slider !== "wake"
            readonly property real _wide: root._s.size.sliderHandleWidth * root._scale
            readonly property real _tall: Math.min(parent.height, root._s.size.sliderHandleHeight * root._scale)
            x: (_handle ? root.position * (parent.width - _wide) : 0) - outset
            y: (_handle ? (parent.height - _tall) / 2 : 0) - outset
            width: (_handle ? _wide : parent.width) + outset * 2
            height: (_handle ? _tall : parent.height) + outset * 2
            keyboardFocusVisible: root._focusActive
            part: _handle ? "switchKnob" : "slider"
        }

        Loader {
            anchors.fill: parent
            sourceComponent: root._s.look.slider === "bar" ? barFace : root._s.look.slider === "knob" ? knobFace : wakeFace
        }
    }

    // Lithic: one band, and the wake the last move left in it
    Component {
        id: wakeFace

        Item {
            id: track
            readonly property real band: root._s.size.sliderTrack * root._scale
            readonly property real hairline: LithicTokens.size.hairline
            readonly property string path: bandPath(width, band)

            function bandPath(length, thickness) {
                return Spatial.wake(length, height, thickness, root._wakeX, root._energy, root._direction,
                                    LithicTokens.size.wakeReach * root._scale, LithicTokens.size.wakeSwell * root._scale,
                                    root._s.shape === "round")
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
                width: root.position * parent.width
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
                        duration: root._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                    }
                }
            }
        }
    }

    // Material: two bars that stop short of a tall thin handle, and a dot where the range ends
    Component {
        id: barFace

        Item {
            id: bar
            readonly property real _wide: root._s.size.sliderHandleWidth * root._scale
            readonly property real _at: _wide / 2 + root.position * Math.max(0, width - _wide)
            readonly property real _gap: _wide / 2 + root._s.size.sliderGap * root._scale
            readonly property real _thick: root._s.size.sliderTrack * root._scale
            readonly property real _stop: root._s.size.sliderStop * root._scale

            CutRect {
                anchors.verticalCenter: parent.verticalCenter
                visible: width > 0
                width: Math.max(0, bar._at - bar._gap)
                height: bar._thick
                part: "slider"
                cutTopRight: root._s.size.sliderInnerCorner
                cutBottomRight: cutTopRight
                fill: Lithic.paint("sliderFill", root._s)
            }
            CutRect {
                anchors.verticalCenter: parent.verticalCenter
                visible: width > 0
                x: bar._at + bar._gap
                width: Math.max(0, parent.width - x)
                height: bar._thick
                part: "slider"
                cutTopLeft: root._s.size.sliderInnerCorner
                cutBottomLeft: cutTopLeft
                fill: root._onField && Qt.colorEqual(Lithic.paint("sliderRest", root._s), root.plane) ? Lithic.edge : Lithic.paint("sliderRest", root._s)

                Rectangle {
                    visible: bar._stop > 0 && parent.width >= bar._thick
                    anchors.verticalCenter: parent.verticalCenter
                    x: parent.width - width - bar._stop
                    width: bar._stop
                    height: width
                    radius: width / 2
                    color: Lithic.paint("sliderStop", root._s)
                }
            }
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                x: bar._at - width / 2
                width: (root._pressActive || root._focusActive ? root._s.size.sliderHandlePress : root._s.size.sliderHandleWidth) * root._scale
                height: Math.min(parent.height, root._s.size.sliderHandleHeight * root._scale)
                radius: width / 2
                color: Lithic.paint("sliderHandle", root._s)
                ChiselNumberBehavior on width { duration: Lithic.style.motion.spatialFast }
            }
        }
    }

    // Adwaita and Fluent: a thin track under a round knob
    Component {
        id: knobFace

        Item {
            id: rail
            readonly property real _knob: root._s.size.sliderHandleWidth * root._scale
            readonly property real _at: _knob / 2 + root.position * Math.max(0, width - _knob)

            CutRect {
                anchors.verticalCenter: parent.verticalCenter
                width: parent.width
                height: root._s.size.sliderTrack * root._scale
                part: "slider"
                fill: Lithic.paint("sliderRest", root._s)
            }
            CutRect {
                anchors.verticalCenter: parent.verticalCenter
                width: rail._at
                height: root._s.size.sliderTrack * root._scale
                part: "slider"
                fill: Lithic.paint("sliderFill", root._s)
            }
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                x: rail._at - width / 2
                width: rail._knob
                height: width
                radius: width / 2
                antialiasing: true
                color: Lithic.paint("sliderHandle", root._s)
                border.width: 1
                border.color: root._s.size.sliderKnobInner > 0 ? Lithic.vein : Lithic.alpha("#000000", 0.12)

                Rectangle {
                    anchors.centerIn: parent
                    visible: root._s.size.sliderKnobInner > 0
                    width: root._s.size.sliderKnobInner * root._scale * (root._pressActive ? 0.83 : root._hoverActive ? 1.17 : 1)
                    height: width
                    radius: width / 2
                    antialiasing: true
                    color: Lithic.paint("sliderKnob", root._s)
                    ChiselNumberBehavior on width { duration: Lithic.style.motion.spatialFast }
                }
            }
        }
    }
}
