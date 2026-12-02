import QtQuick
import QtQuick.Shapes
import Lithic

// the selection drawn over the canvas: an outline round every selected layer and, for a single
// layer, its handles. Corners scale it, the knob above the top edge turns it and the one under
// the bottom edge skews it. Points are in this item's coordinates; the canvas does the maths
Item {
    id: root
    // each selected layer's corners, top-left, top-right, bottom-right, bottom-left
    property var outlines: []
    // the single selected layer's corners, or [] when there is nothing to handle
    property var corners: []
    property point rotateAt: Qt.point(0, 0)
    property point skewAt: Qt.point(0, 0)
    readonly property bool handling: root.corners.length === 4
    readonly property real knob: 10

    signal grab(string kind, point at)
    signal drag(point at, int modifiers)
    signal drop()

    Repeater {
        model: root.outlines
        delegate: Shape {
            required property var modelData
            anchors.fill: parent
            antialiasing: true
            ShapePath {
                fillColor: "transparent"
                strokeColor: Lithic.sel
                strokeWidth: LithicTokens.size.hairline
                PathPolyline { path: modelData.concat([modelData[0]]) }
            }
        }
    }
    Shape {
        visible: root.handling
        anchors.fill: parent
        antialiasing: true
        ShapePath {
            fillColor: "transparent"
            strokeColor: Lithic.sel
            strokeWidth: LithicTokens.size.hairline
            PathPolyline {
                path: root.handling ? [Qt.point((root.corners[0].x + root.corners[1].x) / 2, (root.corners[0].y + root.corners[1].y) / 2), root.rotateAt] : []
            }
        }
    }

    component Knob: Rectangle {
        id: knob
        property string kind
        property point at
        property int cursor: Qt.SizeAllCursor
        visible: root.handling
        x: knob.at.x - width / 2
        y: knob.at.y - height / 2
        width: root.knob
        height: root.knob
        color: Lithic.sel
        border.width: LithicTokens.size.hairline
        border.color: Lithic.ground
        MouseArea {
            anchors.fill: parent
            anchors.margins: -4
            cursorShape: knob.cursor
            preventStealing: true
            onPressed: mouse => root.grab(knob.kind, mapToItem(root, mouse.x, mouse.y))
            onPositionChanged: mouse => root.drag(mapToItem(root, mouse.x, mouse.y), mouse.modifiers)
            onReleased: root.drop()
            onCanceled: root.drop()
        }
    }

    Repeater {
        model: root.handling ? 4 : 0
        delegate: Knob {
            required property int index
            kind: "scale" + index
            at: root.corners[index]
            cursor: index % 2 ? Qt.SizeBDiagCursor : Qt.SizeFDiagCursor
        }
    }
    Knob {
        kind: "rotate"
        at: root.rotateAt
        cursor: Qt.CrossCursor
    }
    Knob {
        kind: "skew"
        at: root.skewAt
        cursor: Qt.SizeHorCursor
    }
}
