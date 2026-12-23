import QtQuick
import Lithic
import stage.modules.common.widgets

// One toolbar destination in the desktop's style: a glyph and a word, the
// selection plate when its catalogue is open, and the action's gold for the
// signature section (Scene), which also carries its state as a badge.
Item {
    id: button

    property string glyph: ""
    property string text: ""
    property string tooltip: ""
    property bool toggled: false
    property bool signature: false
    property bool compact: false
    // { text, tone, glyph }, or null for none.
    property var badge: null
    property real maximumLabelWidth: 120

    signal clicked()

    readonly property bool hovered: hover.hovered && button.enabled
    readonly property bool _engraved: Lithic.styleOf(button).look.engraved
    readonly property bool pressed: tap.pressed
    readonly property bool down: button.pressed
    readonly property color ink: button.toggled ? (button._engraved ? Lithic.containerInk : Lithic.onSel)
        : button.signature ? Lithic.gold
        : button.hovered ? Lithic.fg : Lithic.fg2
    readonly property bool showBadge: !!button.badge && String(button.badge.text || "") !== ""
        && !button.compact

    implicitHeight: 34
    implicitWidth: button.compact ? implicitHeight
        : row.implicitWidth + LithicTokens.space.s3 * 2
    opacity: button.enabled ? 1 : Lithic.disabledOpacity
    activeFocusOnTab: true
    Accessible.role: Accessible.Button
    Accessible.name: button.text
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            button.clicked();
            event.accepted = true;
        }
    }

    CutRect {
        id: plate
        // Material answers a press with the corner, on the effects curve; the others dip
        readonly property bool cornerPress: Lithic.styleOf(button).id === "material"
        anchors.fill: parent
        scale: button.pressed && !plate.cornerPress ? 0.96 : 1
        part: "iconButton"
        partTo: plate.cornerPress ? "iconButtonPress" : ""
        morph: button.pressed ? 1 : 0
        Behavior on morph {
            NumberAnimation { duration: Lithic.duration(Lithic.style.motion.effects); easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
        }
        fill: button.toggled ? (button._engraved ? Lithic.container : Lithic.sel)
            : button.signature ? Lithic.alpha(Lithic.gold, button.hovered ? 0.2 : 0.11)
            : button.hovered ? Lithic.hoverPlane(Lithic.stone2, 1) : "transparent"
        strokeWidth: button.signature && !button.toggled ? 1 : 0
        strokeColor: Lithic.alpha(Lithic.gold, 0.55)
        ChiselNumberBehavior on scale { duration: Lithic.style.motion.press }
        ChiselColorBehavior on fill {
            duration: button.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
        }
    }
    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: button.activeFocus
        part: "iconButton"
    }

    Row {
        id: row
        anchors.centerIn: parent
        spacing: LithicTokens.space.s2

        Glyph {
            anchors.verticalCenter: parent.verticalCenter
            name: button.glyph
            size: 18
            ink: button.ink
            scale: button.pressed ? Lithic.style.size.iconPressRatio : button.hovered ? Lithic.style.size.iconHoverRatio : 1
            ChiselNumberBehavior on scale { mark: true }
        }
        Text {
            visible: !button.compact && button.text !== ""
            width: Math.min(implicitWidth, button.maximumLabelWidth)
            anchors.verticalCenter: parent.verticalCenter
            text: button.text
            elide: Text.ElideRight
            color: button.ink
            font.family: Lithic.font.sans
            font.pixelSize: 14
            font.weight: Font.DemiBold
        }
        CutRect {
            id: badgePlate
            visible: button.showBadge
            anchors.verticalCenter: parent.verticalCenter
            readonly property color toneColor: !button.badge ? Lithic.fg2
                : button.badge.tone === "gold" ? Lithic.gold
                : button.badge.tone === "amber" ? Lithic.amber
                : button.badge.tone === "jasper" ? Lithic.jasper
                : button.badge.tone === "jade" ? Lithic.jade : Lithic.fg2
            width: badgeText.implicitWidth + LithicTokens.space.s2 * 2
            height: 18
            part: "badge"
            fill: badgePlate.toneColor
            Text {
                id: badgeText
                anchors.centerIn: parent
                text: button.badge ? String(button.badge.text) : ""
                color: Lithic.inkOn(badgePlate.toneColor)
                font.family: Lithic.style.look.engraved ? Lithic.font.mono : Lithic.font.sans
                font.capitalization: Lithic.style.look.engraved ? Font.AllUppercase : Font.MixedCase
                font.pixelSize: Lithic.style.look.engraved ? 9 : 11
                font.weight: Font.Bold
                font.letterSpacing: Lithic.style.look.engraved ? 0.6 : 0
            }
        }
    }

    // The signature's resting spark while it has nothing to report.
    Rectangle {
        visible: button.signature && !button.showBadge && !button.toggled
        width: 6
        height: 6
        radius: 3
        color: Lithic.gold
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.margins: 4
    }

    HoverHandler {
        id: hover
        enabled: button.enabled
        cursorShape: Qt.PointingHandCursor
    }
    TapHandler {
        id: tap
        enabled: button.enabled
        onTapped: button.clicked()
    }

    StyledToolTip {
        requireOverlay: false
        extraVisibleCondition: text !== ""
        text: button.tooltip !== "" ? button.tooltip : button.text
    }
}
