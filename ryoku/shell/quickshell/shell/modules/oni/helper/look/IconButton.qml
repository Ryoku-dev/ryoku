pragma ComponentBehavior: Bound

import QtQuick
import Lithic

// A square glyph button. tier: quiet (nothing at rest), tonal (the soft primary),
// accent (the one filled action), danger (quiet; jasper ink on hover, no fill)
Shape {
    id: root
    readonly property real s: Lithic.scaleOf(root)
    property string glyph: ""
    property string tier: "quiet"
    property real box: 32
    property real glyphSize: 18
    property string label: ""             // what a screen reader and the tooltip say
    property bool lit: false               // the keyboard cursor rests here
    property bool chosen: false
    property bool plate: true              // chosen also lays the hover plate
    property bool focusShown: false
    property bool bounce: false            // a pin: the glyph swells once when chosen flips
    property color inkOverride: "transparent"
    property real glyphCenter: -1          // a labelled button keeps its glyph at the left
    readonly property bool hovered: area.containsMouse || root.lit
    readonly property bool pressed: area.pressed
    readonly property color ink: !Qt.colorEqual(root.inkOverride, "transparent") ? root.inkOverride
        : root.tier === "accent" ? Lithic.onSel
        : root.tier === "tonal" ? Look.tonalInk
        : root.tier === "danger" ? (root.hovered ? Look.danger : Lithic.fg3)
        : (root.hovered ? Lithic.fg : Lithic.fg2)
    default property alias extra: root.data
    signal clicked()

    cutSize: Look.cutRow + (root.pressed && Look.lithic ? Lithic.pressCutGrow : 0)
    height: Math.round(root.box * root.s); width: height
    fill: root.tier === "accent" ? (root.hovered ? Lithic.hoverFill(Lithic.sel) : Lithic.sel)
        : root.tier === "tonal" ? (root.hovered ? Lithic.hoverFill(Look.tonal) : Look.tonal)
        : root.tier === "danger" ? "transparent"
        : root.pressed ? Look.press : (root.hovered || (root.chosen && root.plate)) ? Look.hover : "transparent"
    opacity: enabled ? 1 : Lithic.disabledOpacity
    Behavior on fill { ColorAnimation { duration: Look.dur(root.hovered ? Look.hoverInMs : Look.hoverOutMs) } }

    Accessible.role: Accessible.Button
    Accessible.name: root.label
    Accessible.onPressAction: root.clicked()

    Symbol {
        id: mark
        x: (root.glyphCenter < 0 ? root.width / 2 : root.glyphCenter) - width / 2
        anchors.verticalCenter: parent.verticalCenter
        anchors.verticalCenterOffset: root.pressed && Look.lithic ? Lithic.pressSink * root.s : 0
        visible: root.glyph.length > 0
        name: root.glyph
        size: root.glyphSize
        ink: root.ink
        chosen: root.chosen && Look.fillChosen
    }
    SequentialAnimation {
        id: swell
        NumberAnimation { target: mark; property: "scale"; to: 1.15; duration: Look.dur(Look.pinMs / 2); easing.type: Easing.OutCubic }
        NumberAnimation { target: mark; property: "scale"; to: 1; duration: Look.dur(Look.pinMs / 2); easing.type: Look.overshoot ? Easing.OutBack : Easing.OutCubic }
    }
    onChosenChanged: if (root.bounce && !Look.still) swell.restart()
    MouseArea {
        id: area
        anchors.fill: parent
        hoverEnabled: true
        cursorShape: Qt.PointingHandCursor
        onClicked: root.clicked()
    }
    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: root.focusShown
        cut: root.cutSize
    }
}
