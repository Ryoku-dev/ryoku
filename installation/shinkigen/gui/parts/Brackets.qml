import QtQuick
import Lithic

// four corner brackets on the item's own rect: square L corners, `arm` long and `line` thick,
// drawn on whole pixels. `outset` pushes them out past the rect (negative pulls them in).
// Takes no input
Item {
    id: root

    property real arm: 8
    property real line: 1
    property real outset: 0
    property color color: Lithic.fg2

    enabled: false

    readonly property real _w: Math.max(1, Math.round(root.line))
    readonly property real _a: Math.max(root._w, Math.round(root.arm))
    readonly property real _x0: Math.round(-root.outset)
    readonly property real _y0: Math.round(-root.outset)
    readonly property real _x1: Math.round(root.width + root.outset)
    readonly property real _y1: Math.round(root.height + root.outset)

    // top left
    Rectangle { x: root._x0; y: root._y0; width: root._a; height: root._w; color: root.color }
    Rectangle { x: root._x0; y: root._y0; width: root._w; height: root._a; color: root.color }
    // top right
    Rectangle { x: root._x1 - root._a; y: root._y0; width: root._a; height: root._w; color: root.color }
    Rectangle { x: root._x1 - root._w; y: root._y0; width: root._w; height: root._a; color: root.color }
    // bottom left
    Rectangle { x: root._x0; y: root._y1 - root._w; width: root._a; height: root._w; color: root.color }
    Rectangle { x: root._x0; y: root._y1 - root._a; width: root._w; height: root._a; color: root.color }
    // bottom right
    Rectangle { x: root._x1 - root._a; y: root._y1 - root._w; width: root._a; height: root._w; color: root.color }
    Rectangle { x: root._x1 - root._w; y: root._y1 - root._a; width: root._w; height: root._a; color: root.color }
}
