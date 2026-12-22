import QtQuick
import QtQuick.Templates as T

T.Switch {
    id: root

    property string previewState: ""
    readonly property var _s: Lithic.styleOf(root)

    readonly property bool _hoverActive: enabled && (hovered || previewState === "hover")
    readonly property bool _pressActive: enabled && (pressed || previewState === "pressed")
    readonly property bool _focusActive: enabled && (visualFocus || previewState === "focus")

    readonly property bool _hot: _hoverActive || _pressActive || _focusActive
    readonly property real _on: ride.value
    readonly property real _held: grip.value
    readonly property Spring ride: Spring { target: root.checked ? 1 : 0; duration: Lithic.style.motion.switchMove }
    readonly property Spring grip: Spring { target: root._pressActive ? 1 : 0; duration: Lithic.style.motion.switchMove }

    hoverEnabled: true
    focusPolicy: Qt.StrongFocus
    implicitWidth: contentItem.implicitWidth
    implicitHeight: Math.max(root._s.size.toggleHeight, labelItem.implicitHeight)
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Accessible.role: Accessible.CheckBox
    Accessible.name: text
    Accessible.checked: checked

    HoverHandler { cursorShape: Qt.PointingHandCursor }

    background: FocusRing {
        x: track.x - outset
        y: track.y - outset
        width: track.width + outset * 2
        height: track.height + outset * 2
        keyboardFocusVisible: root._focusActive
        part: "switchTrack"
    }

    contentItem: Item {
        implicitWidth: root._s.size.toggleWidth
                       + (root.text.length > 0 ? root._s.size.toggleLabelGap + labelItem.implicitWidth : 0)
        implicitHeight: Math.max(root._s.size.toggleHeight, labelItem.implicitHeight)

        transform: Translate {
            y: root._pressActive ? Lithic.pressSink : 0
            ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
        }

        CutRect {
            id: track
            anchors.left: parent.left
            anchors.verticalCenter: parent.verticalCenter
            width: root._s.size.toggleWidth
            height: root._s.size.toggleHeight
            fill: {
                const base = Lithic.paint(root.checked ? "switchOn" : "switchOff", root._s);
                return root._hoverActive && root._s.size.toggleHalo === 0 ? Lithic.mix(base, Lithic.fg, Lithic.style.alpha.hoverPlane) : base;
            }
            strokeColor: Lithic.paint("switchOffStroke", root._s)
            strokeWidth: root.checked ? 0 : root._s.size.toggleStroke
            part: "switchTrack"

            ChiselColorBehavior on fill { duration: Lithic.style.motion.field }

            // the knob rides between the two ends by its centre, so it can grow on the way
            Item {
                id: knobAt
                readonly property real _end: parent.height / 2
                x: root._s.look.layer
                   ? _end + root._on * (parent.width - _end * 2)
                   : root._s.size.toggleInset + knob.width / 2 + root._on * (parent.width - root._s.size.toggleInset * 2 - knob.width)
                y: parent.height / 2

                Rectangle {
                    anchors.centerIn: parent
                    visible: root._hot && width > 0
                    width: root._s.size.toggleHalo
                    height: width
                    radius: width / 2
                    color: Lithic.alpha(root.checked ? Lithic.sel : Lithic.fg,
                                        root._pressActive || root._focusActive ? Lithic.style.alpha.pressFill : Lithic.style.alpha.hoverFill)
                }

                CutRect {
                    id: knob
                    readonly property real _rest: root._s.size.toggleKnob + (root._s.size.toggleKnobOn - root._s.size.toggleKnob) * root._on
                    anchors.centerIn: parent
                    width: _rest + (root._s.size.toggleKnobPress - _rest) * root._held
                    height: width
                    fill: Lithic.paint(root.checked ? (root._hot ? "switchOnKnobHot" : "switchOnKnob")
                                                    : (root._hot ? "switchOffKnobHot" : "switchOffKnob"), root._s)
                    part: "switchKnob"
                    ChiselColorBehavior on fill { duration: Lithic.style.motion.field }

                    // a second cue besides colour, where the style draws one
                    Glyph {
                        anchors.centerIn: parent
                        visible: root._s.size.toggleCheck > 0 && opacity > 0
                        opacity: Math.max(0, Math.min(1, root._on * 2 - 1))
                        name: "check"
                        size: root._s.size.toggleCheck
                        ink: Lithic.paint("switchOn", root._s)
                    }
                }
            }
        }

        Label {
            id: labelItem
            anchors.left: track.right
            anchors.leftMargin: root.text.length > 0 ? root._s.size.toggleLabelGap : 0
            anchors.verticalCenter: parent.verticalCenter
            visible: root.text.length > 0
            text: root.text
            typeRole: "label"
            inkRole: "fg"
        }
    }
}
