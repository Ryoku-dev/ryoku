import QtQuick
import "spatial.js" as Spatial

// one cut plane, drawn by cut.frag: `cuts` are pixels from the top left clockwise. The host
// anchors it 1 px outside the box it draws, so an edge between two pixels keeps its soft half
ShaderEffect {
    id: root

    property color fill: "transparent"
    property color ink: "transparent"
    property real line: 0
    property vector4d cuts: Qt.vector4d(0, 0, 0, 0)
    // x, y and reach of the pointer's light on the line; no reach paints all of it
    property vector4d light: Qt.vector4d(0, 0, 0, 0)
    readonly property size box: Qt.size(width - 2, height - 2)

    anchors.margins: -1
    fragmentShader: "cut.frag.qsb"

    // Qt's software renderer draws no shader effect
    Loader {
        anchors.fill: parent
        anchors.margins: 1
        active: root.visible && root.light.z === 0 && GraphicsInfo.api === GraphicsInfo.Software
        sourceComponent: Component {
            SpatialShape {
                readonly property var edge: ({ left: 0, top: 0, right: width, bottom: height })
                readonly property var cut: ({ tl: root.cuts.x, tr: root.cuts.y, br: root.cuts.z, bl: root.cuts.w })
                readonly property var inner: Spatial.inset(edge, cut, root.line, false)
                fill: root.fill
                strokeColor: root.ink
                path: Spatial.outline(edge, cut, 0, 0, false)
                innerPath: root.line > 0 ? Spatial.outline(inner.box, inner.cuts, 0, 0, false) : ""
            }
        }
    }
}
