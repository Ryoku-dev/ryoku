import QtQuick
import QtQuick.Effects
import QtQuick.Shapes

Item {
    id: root

    property color fill: "transparent"
    property color strokeColor: "transparent"
    property real strokeWidth: 0
    // a part the style files name ("button", "menu"): its corner is the style's own number,
    // and while `morph` runs from 0 to 1 it changes into the corner of `partTo`
    property string part: ""
    property string partTo: ""
    property real morph: 0
    property real cut: part !== "" ? partCut(part, partTo) : 0
    // a name in the style files' shadow group, for a plane that floats
    property string shadow: ""
    // a press on this control spreads from the pointer in the styles that ripple
    property Item pressSource: null
    property color pressInk: Lithic.fg
    function partCut(from, to) {
        const start = Lithic.partCorner(from, width / _scale, height / _scale, _style);
        return to === "" || morph === 0 ? start
            : start + (Lithic.partCorner(to, width / _scale, height / _scale, _style) - start) * morph;
    }
    property real cutTopLeft: cut
    property real cutTopRight: cut
    property real cutBottomRight: cut
    property real cutBottomLeft: cut
    property alias cutNW: root.cutTopLeft
    property alias cutNE: root.cutTopRight
    property alias cutSE: root.cutBottomRight
    property alias cutSW: root.cutBottomLeft
    // the design language to draw in: this shape's own, else the nearest DesignScope's, else
    // the desktop's. Lithic cuts each corner, the others round it (Lithic.cornerRadius)
    property string design: ""
    readonly property var _style: root.design !== "" && root.design !== "native" ? Lithic.styleFor(root.design) : Lithic.styleOf(root)
    readonly property string _design: root.design !== "" ? root.design : root._style.id
    // Native is an explicit shape override for an authored desktop component,
    // rather than another global application style or palette.
    readonly property bool rounded: root.design === "native" || root._style.shape === "round"
    readonly property real _scale: Lithic.scaleOf(root)
    function _radius(cut) {
        if (root.part !== "" || root.design === "native")
            return Math.max(0, Math.min(cut * (root.part !== "" ? root._scale : 1), root.width / 2, root.height / 2));
        return Lithic.cornerRadius(cut * root._scale, root.width, root.height, root._design);
    }
    default property alias content: contentItem.data

    function _bounded(value) {
        return Math.max(0, Math.min(value * root._scale, Math.min(width, height) / 2));
    }

    function _innerCut(value) {
        return Math.max(0, _bounded(value) - strokeWidth * (2 - Math.SQRT2));
    }

    // the same octagon as before, as one point list per ring
    readonly property var _outer: {
        const tl = _bounded(cutTopLeft), tr = _bounded(cutTopRight)
        const br = _bounded(cutBottomRight), bl = _bounded(cutBottomLeft)
        return [Qt.point(tl, 0), Qt.point(width - tr, 0), Qt.point(width, tr), Qt.point(width, height - br),
                Qt.point(width - br, height), Qt.point(bl, height), Qt.point(0, height - bl), Qt.point(0, tl),
                Qt.point(tl, 0)]
    }
    readonly property var _inner: {
        const s = strokeWidth
        const tl = _innerCut(cutTopLeft), tr = _innerCut(cutTopRight)
        const br = _innerCut(cutBottomRight), bl = _innerCut(cutBottomLeft)
        return [Qt.point(s + tl, s), Qt.point(width - s - tr, s), Qt.point(width - s, s + tr),
                Qt.point(width - s, height - s - br), Qt.point(width - s - br, height - s),
                Qt.point(s + bl, height - s), Qt.point(s, height - s - bl), Qt.point(s, s + tl), Qt.point(s + tl, s)]
    }

    Loader {
        z: -1
        anchors.fill: parent
        active: root.shadow !== "" && root.rounded && root._style.shadow[root.shadow][2] > 0
        sourceComponent: Component {
            RectangularShadow {
                readonly property var from: root._style.shadow[root.shadow]
                offset: Qt.vector2d(0, from[0])
                blur: from[1]
                color: Qt.rgba(0, 0, 0, from[2])
                radius: root._radius(root.cutTopLeft)
            }
        }
    }

    Rectangle {
        visible: root.rounded
        anchors.fill: parent
        color: root.fill
        border.width: root.strokeWidth
        border.color: root.strokeColor
        antialiasing: true
        topLeftRadius: root.rounded ? root._radius(root.cutTopLeft) : 0
        topRightRadius: root.rounded ? root._radius(root.cutTopRight) : 0
        bottomRightRadius: root.rounded ? root._radius(root.cutBottomRight) : 0
        bottomLeftRadius: root.rounded ? root._radius(root.cutBottomLeft) : 0
    }

    Shape {
        visible: !root.rounded
        anchors.fill: parent
        antialiasing: true
        preferredRendererType: Shape.CurveRenderer

        ShapePath {
            fillColor: root.fill
            strokeColor: "transparent"
            PathPolyline { path: root._outer }
        }

        ShapePath {
            fillColor: root.strokeWidth > 0 ? root.strokeColor : "transparent"
            strokeColor: "transparent"
            fillRule: ShapePath.OddEvenFill
            PathMultiline { paths: [root._outer, root._inner] }
        }
    }

    Loader {
        anchors.fill: parent
        id: ripple
        // stays for as long as the last press still fades
        active: false
        sourceComponent: Component {
            Ripple {
                source: root.pressSource
                onLiveChanged: if (!live) Qt.callLater(() => { if (!live) ripple.active = false; })
                ink: root.pressInk
                radii: [root._radius(root.cutTopLeft), root._radius(root.cutTopRight),
                        root._radius(root.cutBottomRight), root._radius(root.cutBottomLeft)]
            }
        }
    }

    Connections {
        target: root.pressSource !== null && root._style.look.ripple ? root.pressSource : null
        ignoreUnknownSignals: true
        function onDownChanged() {
            if (root.pressSource.down && !Lithic.reduceMotion)
                ripple.active = true;
        }
    }

    Item {
        id: contentItem
        anchors.fill: parent
    }
}
