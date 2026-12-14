import QtQuick
import QtQuick.Shapes
import "spatial.js" as Spatial
import "loading.js" as Loading

// it is busy, for nobody knows how long: Lithic's turning seal, Material's loading shapes
// (a plain ring where there is no room for them), or a ring
Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property bool active: false
    property real size: root._s.size.iconPlaqueIcon
    // a plaque passes its own ink
    property color body: Lithic.field
    property color ink: Lithic.sel

    readonly property string _face: _s.look.working === "shapes" && size < 38 ? "ring" : _s.look.working
    readonly property bool _turning: active && visible && !Lithic.reduceMotion

    property real _phase: 0
    NumberAnimation on _phase {
        from: 0
        to: 1
        duration: Lithic.style.motion.seal
        loops: Animation.Infinite
        running: root._turning && root._face === "seal"
    }

    implicitWidth: size
    implicitHeight: size

    // the face exists only while it shows, so an idle control carries none
    Loader {
        anchors.centerIn: parent
        width: root.size
        height: root.size
        active: root.visible
        sourceComponent: root._face === "seal" ? seal : root._face === "ring" ? ring : shapes
    }

    Component {
        id: seal
        Item {
            readonly property var mark: root._turning ? Spatial.seal(root._phase, width) : Spatial.stillSeal(width)
            rotation: mark.turn

            SpatialShape {
                anchors.fill: parent
                fill: root.body
                path: parent.mark.outline
            }
            SpatialShape {
                anchors.fill: parent
                fill: root.ink
                path: parent.mark.lobe
            }
        }
    }

    // three turns in six seconds while the arc opens and closes (docs/material/motion.md)
    Component {
        id: ring
        Item {
            id: hoop
            property real turn: 0
            property real arc: 0.1
            readonly property real stroke: Math.max(1.5, Math.min(root._s.size.workingStroke, width / 8))

            Shape {
                anchors.fill: parent
                preferredRendererType: Shape.CurveRenderer
                rotation: hoop.turn
                ShapePath {
                    strokeColor: root.ink
                    strokeWidth: hoop.stroke
                    fillColor: "transparent"
                    capStyle: ShapePath.RoundCap
                    PathAngleArc {
                        centerX: hoop.width / 2
                        centerY: hoop.height / 2
                        radiusX: (hoop.width - hoop.stroke) / 2
                        radiusY: radiusX
                        startAngle: -90
                        sweepAngle: 360 * (root._turning ? hoop.arc : 0.75)
                    }
                }
            }
            NumberAnimation on turn {
                from: 0
                to: 1440
                duration: 6000
                loops: Animation.Infinite
                running: root._turning
            }
            SequentialAnimation on arc {
                loops: Animation.Infinite
                running: root._turning
                NumberAnimation { from: 0.1; to: 0.87; duration: 3000; easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
                NumberAnimation { from: 0.87; to: 0.1; duration: 3000; easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
            }
        }
    }

    // seven outlines, each reached on a spring that passes it a little
    Component {
        id: shapes
        Item {
            id: figure
            property int step: 0
            property real mixed: 0
            property real turn: 0
            rotation: turn + (step + mixed) * 90

            function outline() {
                const cubics = Loading.morphs[step % Loading.morphs.length];
                const n = (pair, i) => (pair[0][i] + (pair[1][i] - pair[0][i]) * mixed) * 100;
                let path = "M" + n(cubics[0], 0) + " " + n(cubics[0], 1);
                for (let i = 0; i < cubics.length; ++i) {
                    path += "C";
                    for (let k = 2; k < 8; ++k)
                        path += n(cubics[i], k).toFixed(2) + " ";
                }
                return path + "Z";
            }

            Shape {
                anchors.centerIn: parent
                width: 100
                height: 100
                // the shape is 38 inside a 48 box
                scale: figure.width * 38 / 48 / 100
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    strokeColor: "transparent"
                    fillColor: root.ink
                    PathSvg { path: figure.outline() }
                }
            }
            NumberAnimation on turn {
                from: 0
                to: 360
                duration: 4666
                loops: Animation.Infinite
                running: root._turning
            }
            SequentialAnimation {
                loops: Animation.Infinite
                running: root._turning
                NumberAnimation {
                    target: figure
                    property: "mixed"
                    from: 0
                    to: 1
                    duration: 426
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: Lithic.curveMark
                }
                PauseAnimation { duration: 224 }
                ScriptAction { script: { figure.step = (figure.step + 1) % (Loading.morphs.length * 4); figure.mixed = 0; } }
            }
        }
    }
}
