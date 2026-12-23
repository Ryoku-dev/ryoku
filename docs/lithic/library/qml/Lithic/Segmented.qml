import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root
    readonly property var _s: Lithic.styleOf(root)

    property var model: []
    property int currentIndex: 0
    property string previewState: ""
    property string accessibleName: Lithic.tr("Options")

    signal activated(int index)

    component SegmentText: Item {
        property real from: 0
        property real to: 0
        property alias text: glyphs.text
        property alias ink: glyphs.ink

        x: from
        width: Math.max(0, to - from)
        height: parent ? parent.height : 0
        clip: true
        // a clip of no width clips nothing in Qt
        visible: width >= 0.5

        Label {
            id: glyphs
            x: -parent.x
            width: parent.parent ? parent.parent.width : 0
            height: parent.height
            typeRole: "label"
            // a segment narrower than its word steps the word down before cutting it
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: 9
            leftPadding: 4
            rightPadding: 4
            horizontalAlignment: Text.AlignHCenter
            verticalAlignment: Text.AlignVCenter
        }
    }

    readonly property var _labels: {
        const result = [];
        for (let index = 0; index < model.length; ++index) {
            const entry = model[index];
            result.push(typeof entry === "string" ? entry : String(entry.label || ""));
        }
        return result;
    }
    readonly property real _widest: {
        let widest = 0;
        for (let index = 0; index < _labels.length; ++index)
            widest = Math.max(widest, metrics.advanceWidth(_labels[index]));
        return Math.ceil(widest);
    }
    readonly property real _scale: Lithic.scaleOf(root)
    readonly property real _inset: root._s.size.segmentInset * root._scale
    readonly property bool _joined: root._s.look.segments === "joined"
    readonly property real _between: root._s.size.segmentGap * root._scale
    readonly property real _segmentWidth: _labels.length > 0 ? Math.max(0, width - _inset * 2 - _between * (_labels.length - 1)) / _labels.length : 0
    readonly property int _previewIndex: currentIndex === 0 ? 1 : 0

    focusPolicy: Qt.StrongFocus
    implicitWidth: _labels.length * (_widest + _s.size.segmentLabelInset * 2 * root._scale) + _inset * 2 + _between * Math.max(0, _labels.length - 1)
    implicitHeight: (Lithic.inRow(root) ? root._s.size.segmentHeightRow : root._s.size.segmentHeight) * root._scale
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.List
    Accessible.name: accessibleName

    function select(index) {
        if (!enabled || _labels.length === 0)
            return;
        const next = Math.max(0, Math.min(_labels.length - 1, index));
        if (next !== currentIndex) {
            currentIndex = next;
            activated(next);
        }
    }

    Keys.onPressed: function(event) {
        if (event.key === Qt.Key_Left || event.key === Qt.Key_Up)
            select(currentIndex - 1);
        else if (event.key === Qt.Key_Right || event.key === Qt.Key_Down)
            select(currentIndex + 1);
        else if (event.key === Qt.Key_Home)
            select(0);
        else if (event.key === Qt.Key_End)
            select(_labels.length - 1);
        else
            return;
        event.accepted = true;
    }

    FontMetrics {
        id: metrics
        font.family: Lithic.typeStyle("label", root._s).family
        font.pixelSize: Lithic.typeStyle("label", root._s).pixelSize * root._scale
        font.weight: Lithic.typeStyle("label", root._s).weight
    }

    background: Item {
        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root.enabled && (root.visualFocus || root.previewState === "focus")
            part: "segmentTrack"
        }

        CutRect {
            anchors.fill: parent
            visible: !root._joined
            fill: Lithic.paint("segmentTrack", root._s)
            strokeColor: Lithic.paint("segmentStroke", root._s)
            strokeWidth: root._s.size.hairline
            part: "segmentTrack"
        }
    }

    contentItem: Item {
        LiquidMark {
            id: mark
            visible: !root._joined && root.currentIndex >= 0 && root.currentIndex < root._labels.length
            key: root.currentIndex
            vertical: false
            targetX: root._inset + Math.max(0, Math.min(root._labels.length - 1, root.currentIndex)) * (root._segmentWidth + root._between)
            targetY: root._inset
            targetWidth: root._segmentWidth
            targetHeight: Math.max(0, root.height - root._inset * 2)
            fill: Lithic.paint("segmentOn", root._s)
            part: "segmentOn"
        }

        Repeater {
            model: root._labels

            delegate: T.AbstractButton {
                id: segment

                required property int index
                required property string modelData
                readonly property bool selected: index === root.currentIndex
                readonly property color _rest: root._joined ? Lithic.paint("segment", root._s) : "transparent"
                readonly property color _ink: Lithic.paint("segmentInk", root._s)
                readonly property color _onInk: Lithic.paint("segmentOnInk", root._s)
                property real _held: _pressActive ? 1 : 0
                ChiselNumberBehavior on _held { duration: Lithic.style.motion.press }
                // a joined segment turns into a pill of its own when it is chosen
                property real _on: selected ? 1 : 0
                ChiselNumberBehavior on _on { mark: true; duration: Lithic.style.motion.select }
                readonly property bool _hoverActive: enabled && !selected
                                                     && (hovered || (index === root._previewIndex && root.previewState === "hover"))
                readonly property bool _pressActive: enabled && !selected
                                                     && (pressed || (index === root._previewIndex && root.previewState === "pressed"))

                x: root._inset + index * (root._segmentWidth + root._between)
                y: root._inset
                width: root._segmentWidth
                height: Math.max(0, root.height - root._inset * 2)
                // the track's rim and the gaps look like the control, so they take the press of
                // the nearest segment: without this a fifth of the control's height did nothing
                containmentMask: QtObject {
                    function contains(point: point): bool {
                        const left = segment.index === 0 ? root._inset : root._between / 2;
                        const right = segment.index === root._labels.length - 1 ? root._inset : root._between / 2;
                        return point.x >= -left && point.x < segment.width + right
                            && point.y >= -root._inset && point.y < segment.height + root._inset;
                    }
                }
                hoverEnabled: true
                focusPolicy: Qt.NoFocus
                enabled: root.enabled
                text: modelData

                Accessible.role: Accessible.RadioButton
                Accessible.name: modelData
                Accessible.checked: selected

                onClicked: {
                    root.forceActiveFocus();
                    root.select(index);
                }

                HoverHandler { cursorShape: Qt.PointingHandCursor }

                background: CutRect {
                    id: face
                    readonly property real inner: segment._on > 0 ? partCut("segment", "") + (partCut("segmentOn", "") - partCut("segment", "")) * segment._on
                        : partCut("segment", "") + (partCut("segmentPress", "") - partCut("segment", "")) * segment._held
                    readonly property real outer: root._joined ? partCut("segmentTrack", "") : inner
                    part: "segment"
                    fill: root._joined && segment.selected ? Lithic.paint("segmentOn", root._s)
                        : Lithic.stateFill(segment._rest, segment._ink, segment._hoverActive, segment._pressActive)
                    cutTopLeft: segment.index === 0 ? outer : inner
                    cutBottomLeft: cutTopLeft
                    cutTopRight: segment.index === root._labels.length - 1 ? outer : inner
                    cutBottomRight: cutTopRight
                    pressSource: segment
                    pressInk: segment._ink

                    ChiselColorBehavior on fill {
                        duration: segment._hoverActive ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
                    }
                }

                // two inks split at the plane's edge, so every label stays readable mid-glide
                contentItem: Item {
                    readonly property real _planeFrom: mark.visible ? Math.max(0, Math.min(width, mark.x - segment.x)) : 0
                    readonly property real _planeTo: mark.visible
                                                     ? Math.max(_planeFrom, Math.min(width, mark.x + mark.width - segment.x))
                                                     : _planeFrom

                    transform: Translate {
                        y: segment._pressActive ? Lithic.pressSink * root._scale : 0
                        ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
                    }

                    SegmentText { from: 0; to: parent._planeFrom; text: segment.modelData; ink: root._joined && segment.selected ? segment._onInk : segment._ink }
                    SegmentText { from: parent._planeFrom; to: parent._planeTo; text: segment.modelData; ink: segment._onInk }
                    SegmentText { from: parent._planeTo; to: parent.width; text: segment.modelData; ink: root._joined && segment.selected ? segment._onInk : segment._ink }
                }
            }
        }
    }
}
