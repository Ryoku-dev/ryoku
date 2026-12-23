import QtQuick
import QtQuick.Effects

// a tile that answers the pointer: it lifts off its sheet with a glow in `glow` under it, and
// presses in. A picture inside binds its scale to `zoom`. Still in a style that sets no lift
Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property bool hovered: false
    property bool pressed: false
    // the picture's own colour; none for a tile without one
    property color glow: "transparent"
    readonly property real zoom: _zoom
    default property alias content: art.data

    readonly property bool _up: root.hovered && !root.pressed && !Lithic.reduceMotion
    property real _zoom: root.hovered && !Lithic.reduceMotion ? root._s.size.pictureZoomRatio : 1
    Behavior on _zoom {
        NumberAnimation {
            duration: Lithic.duration(root._s.motion.pictureZoom)
            easing.type: Easing.BezierSpline
            easing.bezierCurve: Lithic.curveMove
        }
    }

    Loader {
        active: root.glow.a > 0 && root._s.size.lift > 0
        x: root.width * 0.03
        y: root.height * 0.18
        width: root.width * 0.94
        height: root.height * 0.82 + 10
        opacity: root.hovered ? 0.62 : 0
        visible: opacity > 0
        ChiselNumberBehavior on opacity { duration: root._s.motion.select }
        sourceComponent: Component { RectangularShadow { color: root.glow; blur: 30 } }
    }

    Item {
        id: art
        width: root.width
        height: root.height
        y: root._up ? -root._s.size.lift : 0
        ChiselNumberBehavior on y { mark: true }
        scale: root.pressed ? root._s.size.cardPressRatio : 1
        ChiselNumberBehavior on scale { duration: root.pressed ? root._s.motion.press : root._s.motion.select }
    }
}
