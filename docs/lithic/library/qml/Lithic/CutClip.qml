import QtQuick
import QtQuick.Shapes

// clips content to a cut outline: the outline is the intersection of this
// rectangle and a 45 degree square, so the stencil clip needs no mask layer
Item {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    // a named part's own corner ("card"), as CutRect's; or a cut, fitted to the shape
    property string part: ""
    property real cut: part === "" ? 0 : Lithic.partCorner(part, width / _scale, height / _scale, _s) * _scale
    readonly property real _scale: Lithic.scaleOf(root)
    property bool squareBottom: false
    // what lies behind, for a style that rounds its corners: its corner pieces are painted back
    // over the content, which costs no mask layer either
    property color behind: "transparent"
    default property alias content: inner.data
    readonly property bool _round: root._s.shape === "round"

    readonly property real _clipHeight: squareBottom ? height + width : height
    // the cut a CutRect of this size and cut has
    readonly property real _cut: part !== "" ? cut : Lithic.cutSize(cut, width, height)
    readonly property real _side: Math.max(0, (width + _clipHeight - _cut * 2) / Math.SQRT2)
    // the content centre sits above the square's centre when the bottom is square
    readonly property real _shift: (height - _clipHeight) / 2 / Math.SQRT2

    clip: true

    Item {
        id: diamond
        width: root._round ? root.width : root._side
        height: root._round ? root.height : root._side
        x: root._round ? 0 : (root.width - width) / 2
        y: root._round ? 0 : (root._clipHeight - height) / 2
        rotation: root._round ? 0 : 45
        clip: !root._round

        Item {
            id: inner
            width: root.width
            height: root.height
            x: root._round ? 0 : (diamond.width - root.width) / 2 + root._shift
            y: root._round ? 0 : (diamond.height - root.height) / 2 + root._shift
            rotation: root._round ? 0 : -45
        }
    }

    Loader {
        anchors.fill: parent
        active: root._round && root.behind.a > 0 && root.cut > 0
        sourceComponent: Component {
            Shape {
                preferredRendererType: Shape.CurveRenderer
                ShapePath {
                    strokeColor: "transparent"
                    fillColor: root.behind
                    fillRule: ShapePath.OddEvenFill
                    PathRectangle { x: -1; y: -1; width: root.width + 2; height: root.height + 2 }
                    PathRectangle {
                        width: root.width
                        height: root.height
                        topLeftRadius: root.cut
                        topRightRadius: root.cut
                        bottomLeftRadius: root.squareBottom ? 0 : root.cut
                        bottomRightRadius: bottomLeftRadius
                    }
                }
            }
        }
    }
}
