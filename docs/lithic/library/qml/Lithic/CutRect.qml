import QtQuick
import QtQuick.Effects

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

    // a cut in pixels; one the host names is fitted to the shape, a part's is the style's own
    function _bounded(value) {
        const fitted = root.part !== "" ? value
            : Lithic.cutSize(value, root.width / root._scale, root.height / root._scale);
        return Math.max(0, Math.min(fitted * root._scale, Math.min(width, height) / 2));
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

    CutPlane {
        id: plane
        anchors.fill: parent
        visible: !root.rounded && (root.fill.a > 0 || (line > 0 && ink.a > 0))
        fill: root.fill
        ink: root.strokeColor
        line: root.strokeWidth
        cuts: root.rounded ? Qt.vector4d(0, 0, 0, 0)
            : Qt.vector4d(root._bounded(root.cutTopLeft), root._bounded(root.cutTopRight),
                          root._bounded(root.cutBottomRight), root._bounded(root.cutBottomLeft))
    }

    // the outline lights up in the accent around the pointer, for the sheet a window is about
    property bool lit: false
    Loader {
        anchors.fill: parent
        active: root.lit && !root.rounded && root._style.size.edgeLight > 0
        sourceComponent: Component { EdgeLight { cuts: plane.cuts; reach: root._style.size.edgeLight * root._scale } }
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
