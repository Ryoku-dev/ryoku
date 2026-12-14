import QtQuick
import QtQuick.Shapes
import Lithic

// what is in the pointer's hand over the canvas, before it is a layer: the marquee, a shape or
// line being pulled out, a drawing, the pen's points, and the outline of the layer under it
Item {
    id: root
    property var gesture: null
    property var penPoints: []
    property point pointer: Qt.point(0, 0)
    property var hover: null
    property string readout: ""

    readonly property var from: root.gesture ? root.gesture.start : null
    readonly property var to: root.gesture && root.gesture.at ? root.gesture.at : null
    readonly property rect box: root.from && root.to ? Qt.rect(Math.min(root.from.x, root.to.x), Math.min(root.from.y, root.to.y), Math.abs(root.to.x - root.from.x), Math.abs(root.to.y - root.from.y)) : Qt.rect(0, 0, 0, 0)
    readonly property var line: {
        if (root.penPoints.length > 0)
            return root.penPoints.concat([root.pointer]);
        if (root.gesture && root.gesture.kind === "make" && (root.gesture.tool === "line" || root.gesture.tool === "draw"))
            return root.gesture.points;
        return root.hover ? root.hover.concat([root.hover[0]]) : [];
    }

    Rectangle {
        visible: !!root.to && (root.gesture.kind === "marquee" && root.gesture.moved || root.gesture.kind === "make" && root.gesture.tool === "shape")
        x: root.box.x
        y: root.box.y
        width: root.box.width
        height: root.box.height
        color: Lithic.alpha(Lithic.sel, 0.14)
        border.width: 1
        border.color: Lithic.sel
    }
    Shape {
        anchors.fill: parent
        visible: root.line.length > 1
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            fillColor: "transparent"
            strokeColor: Lithic.sel
            strokeWidth: root.gesture || root.penPoints.length > 0 ? 2 : 1
            capStyle: ShapePath.RoundCap
            joinStyle: ShapePath.RoundJoin
            PathPolyline { path: root.line }
        }
    }
    Repeater {
        model: root.penPoints
        delegate: Rectangle {
            required property var modelData
            required property int index
            readonly property real side: index === 0 && root.penPoints.length > 2 ? 12 : 7
            x: modelData.x - side / 2
            y: modelData.y - side / 2
            width: side
            height: side
            radius: side / 2
            color: index === 0 ? Lithic.ground : Lithic.sel
            border.width: 2
            border.color: Lithic.sel
        }
    }
    CutRect {
        visible: root.readout !== ""
        x: root.pointer.x + 16
        y: root.pointer.y + 16
        width: said.implicitWidth + 2 * LithicTokens.space.s2
        height: said.implicitHeight + LithicTokens.space.s1
        cut: LithicTokens.cut.token
        fill: Lithic.sel
        Label {
            id: said
            anchors.centerIn: parent
            text: root.readout
            typeRole: "monoSm"
            ink: Lithic.onSel
        }
    }
}
