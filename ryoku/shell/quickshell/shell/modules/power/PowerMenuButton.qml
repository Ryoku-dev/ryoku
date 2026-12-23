import QtQuick
import Lithic
import "../ask/look"

// One session action in the power menu: the design's plate, a glyph and its
// name. It rises into place a beat after the one before it, lifts its plate on
// hover or keyboard selection, and gives a little under the press.
Item {
    id: root

    property real s: 1
    property int order: 0
    property bool up: false
    property bool selected: false
    property string glyph: ""
    property string label: ""

    signal activated()
    signal hovered()

    implicitWidth: Math.round(86 * root.s)
    implicitHeight: Math.round(92 * root.s)

    readonly property bool lit: root.selected || mouse.containsMouse
    readonly property color ink: root.lit ? Look.plateInk : Lithic.fg2

    property real arrive: root.up ? 1 : 0
    Behavior on arrive {
        SequentialAnimation {
            PauseAnimation { duration: root.up ? Look.dur(root.order * 28) : 0 }
            NumberAnimation {
                duration: Look.dur(root.up ? Look.openMs : Look.closeMs)
                easing.type: Easing.BezierSpline
                easing.bezierCurve: root.up ? Look.arrive : Look.leave
            }
        }
    }

    opacity: root.arrive
    transform: Translate { y: Math.round(10 * root.s) * (1 - root.arrive) }

    Shape {
        id: plate
        anchors.fill: parent
        s: root.s
        cutSize: Look.cutCard
        // Material presses a card with its 0.10 layer, never by shrinking it
        fill: root.lit ? (Look.material && mouse.pressed ? Lithic.mix(Look.plate, Look.plateMark, Lithic.style.alpha.pressFill) : Look.plate)
            : Look.material ? Lithic.field : Look.cap
        strokeColor: root.lit && Look.lithic ? Lithic.sel : Look.lithic ? Lithic.vein : Look.plateStroke
        strokeWidth: Qt.colorEqual(plate.strokeColor, "transparent") ? 0 : 1
        scale: mouse.pressed && !Look.material ? 0.95 : 1
        Behavior on scale { NumberAnimation { duration: Look.dur(Look.stateMs); easing.type: Easing.OutCubic } }
        Behavior on fill { ColorAnimation { duration: Look.dur(Look.stateMs) } }

        Symbol {
            id: icon
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.top: parent.top
            anchors.topMargin: Math.round(20 * root.s)
            s: root.s
            name: root.glyph
            size: 26
            ink: root.lit ? Look.plateMark : Lithic.fg2
            chosen: root.lit
            scale: root.lit ? 1.08 : 1
            Behavior on scale { NumberAnimation { duration: Look.dur(Look.plateMs); easing.type: Easing.OutBack; easing.overshoot: 2 } }
        }

        Text {
            anchors.horizontalCenter: parent.horizontalCenter
            anchors.bottom: parent.bottom
            anchors.bottomMargin: Math.round(14 * root.s)
            width: parent.width - Math.round(8 * root.s)
            horizontalAlignment: Text.AlignHCenter
            text: root.label
            color: root.ink
            font.family: Look.monoMicro ? Look.mono : Look.sans
            font.pixelSize: Math.round((Look.monoMicro ? 10 : 12) * root.s)
            font.weight: Look.monoMicro ? Font.Normal : Font.Medium
            font.capitalization: Look.monoMicro ? Font.AllUppercase : Font.MixedCase
            font.letterSpacing: Look.tracking * root.s
            // one long word ("Unterbrechen") steps down a little before it is cut
            fontSizeMode: Text.HorizontalFit
            minimumPixelSize: Math.round(9 * root.s)
            elide: Text.ElideRight
            renderType: Text.NativeRendering
        }
    }

    MouseArea {
        id: mouse
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onEntered: root.hovered()
        onClicked: root.activated()
    }
}
