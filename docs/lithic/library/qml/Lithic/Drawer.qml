import QtQuick
import QtQuick.Controls as C
import QtQuick.Effects
import QtQuick.Shapes
import QtQuick.Templates as T
import "spatial.js" as Spatial

T.Popup {
    id: root

    default property alias bodyData: bodyHost.data
    property Item opener: null
    property real drawerWidth: LithicTokens.size.dialogWidth
    property int edge: Qt.RightEdge

    readonly property bool _left: edge === Qt.LeftEdge
    readonly property bool _moving: visible && _reveal < 1
    readonly property real _cut: LithicTokens.cut.large * Lithic.scaleOf(bodyHost)
    readonly property string _outline: _moving
        ? Spatial.drawer(width, height, _reveal, _bend,
            Lithic.cornerRadius(_cut, width, height, restFace._design),
            LithicTokens.size.drawerCrest * Lithic.scaleOf(bodyHost),
            _left ? "left" : "right", restFace.rounded)
        : ""
    readonly property var _openEase: Spatial.curve(LithicTokens.motion.curveOpen)
    readonly property var _closeEase: Spatial.curve(LithicTokens.motion.curveClose)

    property real _reveal: 0
    property real _bend: 1
    property real _progress: 1
    property real _fromReveal: 0
    property real _fromBend: 1
    property real _toReveal: 1
    property int _span: 0
    property bool _openedFromKeys: false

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
        _span = Math.round(Lithic.duration(opening ? LithicTokens.motion.drawerIn : LithicTokens.motion.drawerOut)
            * Math.sqrt(Math.abs(_toReveal - _fromReveal)));
        _progress = _span > 0 ? 0 : 1;
        _paint();
    }

    function _paint() {
        const opening = _toReveal === 1;
        const eased = (opening ? _openEase : _closeEase)(_progress);
        _reveal = Spatial.mix(_fromReveal, _toReveal, eased);
        _bend = Spatial.bendAt(eased, _fromBend, opening ? 1 : -1);
    }

    function _holdFocus() {
        if (visible && inputShield.enabled)
            inputShield.forceActiveFocus();
    }

    on_ProgressChanged: _paint()
    onAboutToShow: {
        if (_reveal === 0)
            _openedFromKeys = opener?.visualFocus === true;
        _turn(true);
        Qt.callLater(_holdFocus);
    }
    onAboutToHide: {
        _turn(false);
        _holdFocus();
    }
    onClosed: {
        if (opener?.visible && opener.enabled)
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
            layer.enabled: root._moving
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
                fill: Lithic.stone4
                strokeColor: Lithic.vein
                strokeWidth: LithicTokens.size.hairline
                cutTopLeft: root._left ? 0 : LithicTokens.cut.large
                cutBottomLeft: cutTopLeft
                cutTopRight: root._left ? LithicTokens.cut.large : 0
                cutBottomRight: cutTopRight
            }

            Shape {
                anchors.fill: parent
                visible: root._moving
                antialiasing: true
                preferredRendererType: Shape.CurveRenderer

                ShapePath {
                    fillColor: Lithic.stone4
                    strokeColor: Lithic.vein
                    strokeWidth: 2 * LithicTokens.size.hairline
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
