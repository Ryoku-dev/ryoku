import QtQuick
import Lithic

// One action on the selected widget's bar: a glyph, an optional word, and the
// word as a tip when it is left out. Gold marks the scene's own action, the
// danger tone the one that removes.
Item {
    id: button

    property string glyph: ""
    property string text: ""
    property string tip: ""
    // "", "gold" or "danger".
    property string tone: ""
    property bool toggled: false

    signal clicked()
    signal doubleClicked()

    readonly property bool hovered: hover.hovered && button.enabled
    readonly property bool _engraved: Lithic.styleOf(button).look.engraved
    readonly property color ink: button.toggled ? (button._engraved ? Lithic.containerInk : Lithic.onSel)
        : button.tone === "gold" ? Lithic.gold
        : button.tone === "danger" && button.hovered ? Lithic.jasper
        : button.hovered ? Lithic.fg : Lithic.fg2

    implicitHeight: 32
    implicitWidth: button.text === "" ? implicitHeight : row.implicitWidth + LithicTokens.space.s3 * 2
    opacity: button.enabled ? 1 : Lithic.disabledOpacity
    activeFocusOnTab: true
    Accessible.role: Accessible.Button
    Accessible.name: button.text !== "" ? button.text : button.tip
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            button.clicked();
            event.accepted = true;
        }
    }

    CutRect {
        id: face
        // Material draws the style's icon and text buttons and answers a press with their
        // corner, on the effects curve; the others keep the small cut and dip
        readonly property bool cornerPress: Lithic.styleOf(button).id === "material"
        anchors.fill: parent
        scale: tap.pressed && !face.cornerPress ? 0.94 : 1
        part: face.cornerPress ? (button.text === "" ? "iconButton" : "button") : ""
        partTo: face.cornerPress ? face.part + "Press" : ""
        morph: tap.pressed ? 1 : 0
        cut: face.cornerPress ? face.partCut(face.part, face.partTo) : LithicTokens.cut.small
        Behavior on morph {
            NumberAnimation { duration: Lithic.duration(Lithic.style.motion.effects); easing.type: Easing.BezierSpline; easing.bezierCurve: Lithic.curve }
        }
        fill: button.toggled ? (button._engraved ? Lithic.container : Lithic.sel)
            : button.tone === "gold" ? Lithic.alpha(Lithic.gold, button.hovered ? 0.22 : 0.12)
            : button.tone === "danger" && button.hovered ? Lithic.alpha(Lithic.jasper, 0.16)
            : button.hovered ? Lithic.hoverPlane(Lithic.stone2, 1) : "transparent"
        ChiselNumberBehavior on scale { duration: Lithic.style.motion.press }
        ChiselColorBehavior on fill {
            duration: button.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
        }
    }
    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: button.activeFocus
        cut: LithicTokens.cut.small
        part: face.part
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
            scale: tap.pressed ? Lithic.style.size.iconPressRatio : button.hovered ? Lithic.style.size.iconHoverRatio : 1
            ChiselNumberBehavior on scale { mark: true }
            ChiselColorBehavior on ink { duration: Lithic.style.motion.hoverIn }
        }
        Text {
            visible: button.text !== ""
            anchors.verticalCenter: parent.verticalCenter
            text: button.text
            color: button.ink
            font.family: Lithic.font.sans
            font.pixelSize: 13
            font.weight: Font.DemiBold
        }
    }

    CutRect {
        id: tipPlate
        z: 2
        visible: opacity > 0
        opacity: button.text === "" && button.tip !== "" && button.hovered ? 1 : 0
        x: (button.width - width) / 2
        y: button.height + LithicTokens.space.s2 + (1 - tipPlate.opacity) * -4
        width: tipText.implicitWidth + LithicTokens.space.s4
        height: 26
        cut: LithicTokens.cut.token
        fill: Lithic.stone4
        strokeWidth: 1
        strokeColor: Lithic.vein
        ChiselNumberBehavior on opacity { duration: Lithic.style.motion.hoverIn }
        Text {
            id: tipText
            anchors.centerIn: parent
            text: button.tip
            color: Lithic.fg
            font.family: Lithic.font.sans
            font.pixelSize: 12
        }
    }

    HoverHandler {
        id: hover
        cursorShape: Qt.PointingHandCursor
    }
    TapHandler {
        id: tap
        onTapped: button.clicked()
        onDoubleTapped: button.doubleClicked()
    }
}
