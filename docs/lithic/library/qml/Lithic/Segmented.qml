import QtQuick
import QtQuick.Templates as T

T.Control {
    id: root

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
    readonly property real _inset: LithicTokens.size.segmentInset * root._scale
    readonly property real _segmentWidth: _labels.length > 0 ? Math.max(0, width - _inset * 2) / _labels.length : 0
    readonly property int _previewIndex: currentIndex === 0 ? 1 : 0

    focusPolicy: Qt.StrongFocus
    implicitWidth: _labels.length * (_widest + LithicTokens.space.s4 * 2 * root._scale) + _inset * 2
    implicitHeight: LithicTokens.size.segmentHeight * root._scale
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
        font.family: Lithic.type.label.family
        font.pixelSize: Lithic.type.label.pixelSize * root._scale
        font.weight: Lithic.type.label.weight
    }

    background: Item {
        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root.enabled && (root.visualFocus || root.previewState === "focus")
            cut: LithicTokens.cut.mid
        }

        CutRect {
            anchors.fill: parent
            fill: Lithic.field
            strokeColor: Lithic.vein
            strokeWidth: LithicTokens.size.hairline
            cut: LithicTokens.cut.mid
        }
    }

    contentItem: Item {
        LiquidMark {
            id: mark
            visible: root.currentIndex >= 0 && root.currentIndex < root._labels.length
            key: root.currentIndex
            vertical: false
            targetX: root._inset + Math.max(0, Math.min(root._labels.length - 1, root.currentIndex)) * root._segmentWidth
            targetY: root._inset
            targetWidth: root._segmentWidth
            targetHeight: Math.max(0, root.height - root._inset * 2)
            fill: Lithic.sel
            cut: LithicTokens.cut.segment
        }

        Repeater {
            model: root._labels

            delegate: T.AbstractButton {
                id: segment

                required property int index
                required property string modelData
                readonly property bool selected: index === root.currentIndex
                readonly property bool _hoverActive: enabled && !selected
                                                     && (hovered || (index === root._previewIndex && root.previewState === "hover"))
                readonly property bool _pressActive: enabled && !selected
                                                     && (pressed || (index === root._previewIndex && root.previewState === "pressed"))

                x: root._inset + index * root._segmentWidth
                y: root._inset
                width: root._segmentWidth
                height: Math.max(0, root.height - root._inset * 2)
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

                background: CutRect {
                    fill: segment._hoverActive ? Lithic.hoverInk(Lithic.fg2) : "transparent"
                    cut: LithicTokens.cut.segment + (segment._pressActive ? Lithic.pressCutGrow : 0)

                    ChiselColorBehavior on fill {
                        duration: segment._hoverActive ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut
                    }
                    ChiselNumberBehavior on cut { duration: LithicTokens.motion.press }
                }

                // two inks split at the plane's edge, so every label stays readable mid-glide
                contentItem: Item {
                    readonly property real _planeFrom: mark.visible ? Math.max(0, Math.min(width, mark.x - segment.x)) : 0
                    readonly property real _planeTo: mark.visible
                                                     ? Math.max(_planeFrom, Math.min(width, mark.x + mark.width - segment.x))
                                                     : _planeFrom

                    transform: Translate {
                        y: segment._pressActive ? Lithic.pressSink * root._scale : 0
                        ChiselNumberBehavior on y { duration: LithicTokens.motion.press }
                    }

                    SegmentText { from: 0; to: parent._planeFrom; text: segment.modelData; ink: Lithic.fg2 }
                    SegmentText { from: parent._planeFrom; to: parent._planeTo; text: segment.modelData; ink: Lithic.onSel }
                    SegmentText { from: parent._planeTo; to: parent.width; text: segment.modelData; ink: Lithic.fg2 }
                }
            }
        }
    }
}
