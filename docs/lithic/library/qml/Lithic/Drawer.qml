import QtQuick
import QtQuick.Controls as C
import QtQuick.Effects
import QtQuick.Shapes
import QtQuick.Templates as T
import "spatial.js" as Spatial

T.Popup {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    default property alias bodyData: bodyHost.data
    property Item opener: null
    property real drawerWidth: root._s.size.dialogWidth
    property int edge: Qt.RightEdge

    readonly property bool _left: edge === Qt.LeftEdge
    // Lithic bows its way out of the edge behind a mask; the others slide in whole
    readonly property bool _slides: root._s.look.layer
    readonly property bool _moving: visible && _reveal < 1 && !_slides
    readonly property real _cut: _s.corner.drawer * Lithic.scaleOf(bodyHost)
    readonly property string _outline: _moving
        ? Spatial.drawer(width, height, _reveal, _bend,
            Lithic.cornerRadius(_cut, width, height, restFace._design),
            root._s.size.drawerCrest * Lithic.scaleOf(bodyHost),
            _left ? "left" : "right", restFace.rounded)
        : ""
    readonly property var _openEase: Spatial.curve(_slides ? Lithic.style.motion.curveMove : Lithic.style.motion.curveOpen)
    readonly property var _closeEase: Spatial.curve(_slides ? Lithic.style.motion.curveTint : Lithic.style.motion.curveClose)

    property real _reveal: 0
    property real _bend: 1
    property real _progress: 1
    property real _fromReveal: 0
    property real _fromBend: 1
    property real _toReveal: 1
    property int _span: 0
    property bool _openedFromKeys: false
    property Item _before: null

    parent: C.Overlay.overlay
    width: parent ? Math.min(drawerWidth, parent.width) : drawerWidth
    height: parent?.height ?? 0
    x: parent && !_left ? parent.width - width : 0
    y: 0
    padding: 0
    modal: true
    dim: modal
    focus: true
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutside

    function _turn(opening) {
        _fromReveal = _reveal;
        _fromBend = _reveal > 0 && _reveal < 1 ? _bend : (opening ? 1 : -1);
        _toReveal = opening ? 1 : 0;
        _span = Math.round(Lithic.duration(opening ? Lithic.style.motion.drawerIn : Lithic.style.motion.drawerOut)
            * Math.sqrt(Math.abs(_toReveal - _fromReveal)));
        _progress = _span > 0 ? 0 : 1;
        _paint();
    }

    function _paint() {
        const opening = _toReveal === 1;
        const eased = (opening ? _openEase : _closeEase)(_progress);
        // an edge panel never passes its open place: it would show a gap at the window's edge
        _reveal = Spatial.mix(_fromReveal, _toReveal, _slides ? Math.min(1, eased) : eased);
        _bend = Spatial.bendAt(eased, _fromBend, opening ? 1 : -1);
    }

    function _holdFocus() {
        if (visible && inputShield.enabled)
            inputShield.forceActiveFocus();
    }

    on_ProgressChanged: _paint()
    onAboutToShow: {
        if (_reveal === 0) {
            _openedFromKeys = opener?.visualFocus === true;
            _before = inputShield.Window.activeFocusItem;
        }
        _turn(true);
        Qt.callLater(_holdFocus);
    }
    onAboutToHide: {
        _turn(false);
        _holdFocus();
    }
    onClosed: {
        const before = _before;
        _before = null;
        if (opener?.visible && opener.enabled && !Lithic.keysTaken(opener, before))
            opener.forceActiveFocus(_openedFromKeys ? Qt.TabFocusReason : Qt.OtherFocusReason);
    }

    enter: Transition {
        NumberAnimation { target: root; property: "_progress"; from: 0; to: 1; duration: root._span }
    }
    exit: Transition {
        NumberAnimation { target: root; property: "_progress"; from: 0; to: 1; duration: root._span }
    }

    C.Overlay.modal: Item {}

    background: Rectangle {
        visible: root.modal
        x: -root.x
        y: -root.y
        width: root.parent?.width ?? 0
        height: root.parent?.height ?? 0
        color: Lithic.scrim
        opacity: root._reveal
    }

    contentItem: Item {
        transform: Translate { x: root._slides ? (root._left ? -1 : 1) * root.width * (1 - root._reveal) : 0 }

        SpatialShape {
            id: silhouette
            anchors.fill: parent
            visible: root._moving
            fill: "white"
            path: root._outline
        }

        ShaderEffectSource {
            id: mask
            sourceItem: silhouette
            hideSource: true
            live: root._moving
            visible: false
        }

        Item {
            anchors.fill: parent
            // Qt's software renderer draws no shader effect, so a host on it gets the content unmasked
            layer.enabled: root._moving && GraphicsInfo.api !== GraphicsInfo.Software
            layer.effect: MultiEffect {
                maskEnabled: true
                maskSource: mask
                maskThresholdMin: 0.5
                maskSpreadAtMin: 1
            }

            CutRect {
                id: restFace
                anchors.fill: parent
                visible: !root._moving
                fill: Lithic.paint(root._s.look.layer ? "menu" : "dialog", root._s)
                strokeColor: Lithic.paint("dialogStroke", root._s)
                strokeWidth: root._s.size.hairline
                part: "drawer"
                cutTopLeft: root._left ? 0 : cut
                cutBottomLeft: cutTopLeft
                cutTopRight: root._left ? cut : 0
                cutBottomRight: cutTopRight
            }

            Shape {
                anchors.fill: parent
                visible: root._moving
                antialiasing: true
                preferredRendererType: Shape.CurveRenderer

                ShapePath {
                    fillColor: restFace.fill
                    strokeColor: restFace.strokeColor
                    strokeWidth: 2 * root._s.size.hairline
                    PathSvg { path: root._outline }
                }
            }

            Item {
                id: bodyHost
                anchors.fill: parent
            }
        }

        // Keep the painted controls at their normal contrast while the reveal blocks input.
        MouseArea {
            id: inputShield
            anchors.fill: parent
            enabled: !root.opened || root._toReveal === 0
            visible: enabled
            focus: true
            acceptedButtons: Qt.AllButtons
            onWheel: event => event.accepted = true
            Keys.onPressed: event => {
                if (event.key === Qt.Key_Escape)
                    root.close();
                event.accepted = true;
            }
        }
    }
}
