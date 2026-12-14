import QtQuick
import QtQuick.Shapes
import Lithic

// the selection drawn over the canvas: an outline round every chosen layer, and the handles of
// the one layer or of the box round several. Corners scale, the sides stretch one layer, and the
// knob above turns. Points are in this item's coordinates; the canvas does the maths
Item {
    id: root
    // each chosen layer's corners, top-left, top-right, bottom-right, bottom-left
    property var outlines: []
    // the corners the handles sit on, or [] when there is nothing to handle
    property var corners: []
    property bool several: false
    readonly property bool handling: root.corners.length === 4
    // too small for side handles to be told from the corners
    readonly property bool roomy: root.handling && root.length(0, 1) > 44 && root.length(1, 2) > 44
    readonly property point rotateAt: {
        if (!root.handling)
            return Qt.point(0, 0);
        var top = root.middle(0, 1), low = root.middle(2, 3);
        var reach = Math.hypot(top.x - low.x, top.y - low.y);
        return reach < 1 ? Qt.point(top.x, top.y - 24) : Qt.point(top.x + (top.x - low.x) / reach * 26, top.y + (top.y - low.y) / reach * 26);
    }

    signal grab(int sx, int sy, point at)
    signal drag(point at, int modifiers)
    signal drop()

    function middle(a, b) {
        return root.handling ? Qt.point((root.corners[a].x + root.corners[b].x) / 2, (root.corners[a].y + root.corners[b].y) / 2) : Qt.point(0, 0);
    }
    function length(a, b) {
        return Math.hypot(root.corners[a].x - root.corners[b].x, root.corners[a].y - root.corners[b].y);
    }
    // the arrow that points the way a side moves, turned as the layer is
    function cursorFor(from, to) {
        var a = ((Math.atan2(to.y - from.y, to.x - from.x) * 180 / Math.PI) % 180 + 180) % 180;
        return a < 22.5 || a >= 157.5 ? Qt.SizeHorCursor : a < 67.5 ? Qt.SizeFDiagCursor : a < 112.5 ? Qt.SizeVerCursor : Qt.SizeBDiagCursor;
    }

    Repeater {
        model: root.several ? root.outlines.concat([root.corners]) : root.outlines
        delegate: Shape {
            required property var modelData
            required property int index
            anchors.fill: parent
            antialiasing: true
            ShapePath {
                fillColor: "transparent"
                strokeColor: Lithic.sel
                strokeWidth: root.several && index < root.outlines.length ? 1 : 1.5
                PathPolyline { path: modelData.length > 0 ? modelData.concat([modelData[0]]) : [] }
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
            strokeWidth: 1
            PathPolyline { path: root.handling ? [root.middle(0, 1), root.rotateAt] : [] }
        }
    }

    component Knob: Item {
        id: knob
        property int sx: 0
        property int sy: 0
        property point at
        property int cursor: Qt.CrossCursor
        property real wide: 10
        property real tall: 10
        x: knob.at.x - 10
        y: knob.at.y - 10
        width: 20
        height: 20
        Rectangle {
            anchors.centerIn: parent
            width: knob.wide
            height: knob.tall
            radius: Math.min(width, height) / 2
            color: grip.containsMouse || grip.pressed ? Lithic.sel : Lithic.ground
            border.width: 1.5
            border.color: Lithic.sel
        }
        MouseArea {
            id: grip
            anchors.fill: parent
            hoverEnabled: true
            cursorShape: knob.cursor
            preventStealing: true
            onPressed: mouse => root.grab(knob.sx, knob.sy, mapToItem(root, mouse.x, mouse.y))
            onPositionChanged: mouse => { if (pressed) root.drag(mapToItem(root, mouse.x, mouse.y), mouse.modifiers); }
            onReleased: root.drop()
            onCanceled: root.drop()
        }
    }

    Repeater {
        model: root.roomy && !root.several ? [[0, -1, 0, 1], [1, 0, 1, 2], [0, 1, 2, 3], [-1, 0, 3, 0]] : []
        delegate: Knob {
            required property var modelData
            sx: modelData[0]
            sy: modelData[1]
            at: root.middle(modelData[2], modelData[3])
            cursor: root.handling ? root.cursorFor(root.middle(0, 2), at) : Qt.ArrowCursor
            wide: 8
            tall: 8
        }
    }
    Repeater {
        model: root.handling ? [[-1, -1], [1, -1], [1, 1], [-1, 1]] : []
        delegate: Knob {
            required property var modelData
            required property int index
            sx: modelData[0]
            sy: modelData[1]
            at: root.handling ? root.corners[index] : Qt.point(0, 0)
            cursor: root.handling ? root.cursorFor(root.middle(0, 2), at) : Qt.ArrowCursor
        }
    }
    Knob {
        visible: root.handling
        at: root.rotateAt
    }
}
