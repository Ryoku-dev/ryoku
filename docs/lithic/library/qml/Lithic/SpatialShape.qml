import QtQuick
import QtQuick.Shapes

// the hairline is the band between path and innerPath, CutRect's rule, so it meets the CutRect it rests as
Shape {
    id: root

    property string path: ""
    property string innerPath: ""
    property color fill: "transparent"
    property color strokeColor: "transparent"
    readonly property bool _stroked: root.innerPath.length > 0 && root.strokeColor.a > 0

    antialiasing: true
    preferredRendererType: Shape.CurveRenderer

    ShapePath {
        fillColor: root.fill
        strokeColor: "transparent"
        PathSvg { path: root.path }
    }

    ShapePath {
        fillColor: root._stroked ? root.strokeColor : "transparent"
        strokeColor: "transparent"
        fillRule: ShapePath.OddEvenFill
        PathSvg { path: root._stroked ? root.path + " " + root.innerPath : "" }
    }
}
