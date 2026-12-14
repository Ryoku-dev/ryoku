import QtQuick
import QtQuick.Shapes

// a press spreading from the pointer over a part's own shape: the shape is filled with a
// gradient centred on the press, so it needs no mask and no layer
Shape {
    id: root

    property Item source: null
    property color ink: Lithic.fg
    // top left, top right, bottom right, bottom left
    property var radii: [0, 0, 0, 0]
    readonly property bool live: grow.running || fade.running || (root.source !== null && root.source.down)

    readonly property bool _pointed: root.source !== null && root.source.pressX !== undefined
                                     && (root.source.pressX > 0 || root.source.pressY > 0)
    readonly property point _at: _pointed ? root.mapFromItem(root.source, root.source.pressX, root.source.pressY)
                                          : Qt.point(width / 2, height / 2)
    readonly property real _reach: Math.hypot(Math.max(_at.x, width - _at.x), Math.max(_at.y, height - _at.y))
    property real _grown: 0
    property real _strength: 0
    readonly property color _clear: Lithic.alpha(root.ink, 0)
    readonly property color _ink: Lithic.alpha(root.ink, Lithic.style.alpha.pressFill * root._strength)

    preferredRendererType: Shape.CurveRenderer

    ShapePath {
        strokeColor: "transparent"
        fillGradient: RadialGradient {
            centerX: root._at.x
            centerY: root._at.y
            focalX: centerX
            focalY: centerY
            centerRadius: Math.max(1, root._reach * root._grown)
            GradientStop { position: 0; color: root._ink }
            GradientStop { position: 0.8; color: root._ink }
            GradientStop { position: 1; color: root._grown < 1 ? root._clear : root._ink }
        }
        PathRectangle {
            width: root.width
            height: root.height
            topLeftRadius: root.radii[0]
            topRightRadius: root.radii[1]
            bottomRightRadius: root.radii[2]
            bottomLeftRadius: root.radii[3]
        }
    }

    function _start() {
        fade.stop();
        root._strength = 1;
        grow.restart();
    }
    Component.onCompleted: root._start()
    Connections {
        target: root.source
        function onDownChanged() {
            if (root.source.down)
                root._start();
            else
                fade.restart();
        }
    }

    NumberAnimation {
        id: grow
        target: root
        property: "_grown"
        from: 0.2
        to: 1.25
        duration: Lithic.style.motion.rippleGrow
        easing.type: Easing.BezierSpline
        easing.bezierCurve: Lithic.curve
    }
    // a quick tap still shows its spread before it fades
    SequentialAnimation {
        id: fade
        PauseAnimation { duration: Math.max(0, 225 - grow.duration * (root._grown - 0.2)) }
        NumberAnimation { target: root; property: "_strength"; to: 0; duration: Lithic.style.motion.rippleFade }
    }
}
