import QtQuick
import QtQuick.Templates as T
import "spatial.js" as Spatial

T.Popup {
    id: root

    property string message: ""
    property string actionText: ""
    property int stackIndex: 0
    property bool autoDismiss: true
    property bool previewOpen: false
    property string previewState: ""
    property real remaining: 1
    // the life stands still while the pointer rests on the placard or its action holds focus
    readonly property bool held: placardHover.hovered || action.activeFocus
    property real _lifeLeft: Lithic.style.motion.placardLife
    property real _lifeSince: 0

    property real _t: 1
    property bool _leaving: false
    readonly property var _swell: _leaving
        ? Spatial.swellOut(_t, Lithic.style.size.placardRise)
        : Spatial.swellIn(_t, Lithic.style.size.placardRise, Lithic.style.size.placardOvershoot)
    // Lithic swells out of the window's edge; the others rise, or grow, as they fade in
    readonly property bool _swells: !Lithic.style.look.layer
    readonly property bool _moving: visible && !previewOpen && _swells && _t < 1
    readonly property real _rise: _moving ? _swell.rise : 0
    readonly property real _shownFrom: _moving
        ? _swell.hidden * height + Math.max(0, -_swell.bow) * Lithic.style.size.placardSwellRatio * height / 2
        : 0

    signal actionTriggered()

    component PlacardPlane: CutRect {
        fill: Lithic.paint("snackbar")
        strokeColor: Lithic.paint("snackbarStroke")
        strokeWidth: LithicTokens.size.hairline
        part: "snackbar"
        shadow: "snackbar"
    }

    modal: false
    focus: false
    closePolicy: T.Popup.NoAutoClose
    padding: 0
    width: parent ? Math.min(parent.width, Lithic.style.size.placardWidthMax)
                  : Lithic.style.size.placardWidthMax
    height: Lithic.style.size.placardHeight
    x: parent ? (parent.width - width) / 2 : 0
    y: parent
       ? Math.max(0, parent.height - Lithic.style.size.placardBottom
                  - height - Math.min(stackIndex,
                                      Lithic.style.size.placardStackCount - 1)
                             * (height + Lithic.style.size.placardStackGap))
       : 0

    onAboutToShow: {
        _leaving = false
        _t = 0
    }
    onAboutToHide: {
        _leaving = true
        _t = 0
    }
    onOpened: {
        remaining = 1
        _lifeLeft = Lithic.style.motion.placardLife
        if (!autoDismiss)
            return
        if (Lithic.reduceMotion) {
            if (!held)
                _runLife()
        } else {
            drain.restart()
            if (held)
                drain.pause()
        }
    }
    onClosed: {
        drain.stop()
        lifeTimer.stop()
        _leaving = false
        _t = 1
    }
    onHeldChanged: {
        if (!opened || !autoDismiss)
            return
        if (held) {
            if (drain.running)
                drain.pause()
            if (lifeTimer.running) {
                lifeTimer.stop()
                _lifeLeft -= Date.now() - _lifeSince
            }
        } else if (Lithic.reduceMotion) {
            _runLife()
        } else if (drain.paused) {
            drain.resume()
        }
    }

    // reduced motion keeps the blade whole, so a timer counts the life instead
    function _runLife() {
        _lifeSince = Date.now()
        lifeTimer.interval = Math.max(1, _lifeLeft)
        lifeTimer.restart()
    }

    background: Item {
        transform: Translate { y: root._rise }

        PlacardPlane {
            id: plane
            anchors.fill: parent
            visible: !root._moving
        }

        SpatialShape {
            anchors.fill: parent
            visible: root._moving
            fill: Lithic.paint("snackbar")
            path: root._moving
                  ? Spatial.swell(width, height, Lithic.style.corner.snackbar * plane._scale, root._swell.hidden,
                                  root._swell.bow * Lithic.style.size.placardSwellRatio)
                  : ""
        }
    }

    contentItem: Item {
        id: placardContent
        transform: Translate { y: root._rise }

        HoverHandler { id: placardHover }

        Item {
            id: aperture
            y: root._shownFrom
            width: parent.width
            height: Math.max(0, parent.height - y)
            clip: root._moving
            // a clip of no height clips nothing in Qt
            visible: height >= 0.5

            Item {
                y: -aperture.y
                width: placardContent.width
                height: placardContent.height

                Label {
                    anchors.left: parent.left
                    anchors.leftMargin: Lithic.style.size.placardInset
                    anchors.right: action.visible ? action.left : parent.right
                    anchors.rightMargin: action.visible
                                         ? Lithic.style.size.placardTrailingInset
                                         : Lithic.style.size.placardInset
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.message
                    typeRole: "body"
                    ink: Lithic.paint("snackbarInk")
                    elide: Text.ElideRight
                }

                Plaque {
                    id: action
                    visible: root.actionText.length > 0
                    anchors.right: parent.right
                    anchors.rightMargin: Lithic.style.size.placardTrailingInset
                    anchors.verticalCenter: parent.verticalCenter
                    height: Lithic.style.size.placardActionHeight
                    text: root.actionText
                    kind: Lithic.style.look.layer ? "quiet" : "on"
                    tint: Lithic.style.look.layer ? Lithic.paint("snackbarAction") : "transparent"
                    small: true
                    previewState: root.previewState
                    onClicked: {
                        root.actionTriggered()
                        root.close()
                    }
                }

                CutRect {
                    visible: Lithic.style.look.snackbarLife
                    anchors.left: parent.left
                    anchors.bottom: parent.bottom
                    width: parent.width * Math.max(0, Math.min(1, root.remaining))
                    height: Lithic.style.size.placardBlade
                    fill: Lithic.onSel
                    cut: 0
                }
            }
        }
    }

    PlacardPlane {
        id: previewPlane
        parent: root.parent
        visible: root.previewOpen
        x: root.x
        y: root.y
        width: root.width
        height: root.height
        z: 100
    }

    StateGroup {
        states: State {
        name: "preview"
        when: root.previewOpen
        ParentChange {
            target: placardContent
            parent: previewPlane
            x: 0
            y: 0
            width: previewPlane.width
            height: previewPlane.height
        }
        PropertyChanges {
            target: placardContent
            visible: true
            enabled: true
        }
    }
        }

    NumberAnimation {
        id: drain
        target: root
        property: "remaining"
        from: 1
        to: 0
        duration: Lithic.style.motion.placardLife
        onFinished: root.close()
    }

    Timer {
        id: lifeTimer
        repeat: false
        onTriggered: root.close()
    }

    component Entry: ParallelAnimation {
        id: entry
        property bool leaving: false
        NumberAnimation {
            target: root
            property: "_t"
            from: 0
            to: 1
            duration: Lithic.duration(entry.leaving ? Lithic.style.motion.placardOut : Lithic.style.motion.placardIn)
        }
        NumberAnimation {
            target: root
            property: "opacity"
            from: root._swells || entry.leaving ? 1 : 0
            to: root._swells || !entry.leaving ? 1 : 0
            duration: root._swells ? 0 : Lithic.duration(Lithic.style.motion.effectsFast)
        }
        NumberAnimation {
            target: root
            property: "scale"
            from: root._swells || Lithic.reduceMotion || entry.leaving ? 1 : Lithic.style.size.openScaleRatio
            to: root._swells || Lithic.reduceMotion || !entry.leaving ? 1 : Lithic.style.size.openScaleRatio
            duration: root._swells ? 0 : Lithic.duration(entry.leaving ? Lithic.style.motion.effectsFast : Lithic.style.motion.spatialFast)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: entry.leaving ? Lithic.curveTint : Lithic.curveMark
        }
    }

    enter: Transition { Entry {} }
    exit: Transition { Entry { leaving: true } }
}
