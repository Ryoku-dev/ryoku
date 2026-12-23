import QtQuick
import Lithic

// One scene mode, picked by its picture: the miniature, the name, and what the
// mode still needs on this wallpaper. The chosen card carries the action's
// gold edge; hovering lifts a card and sets its miniature moving.
Item {
    id: card

    property string mode: "off"
    property string title: ""
    property string line: ""
    property var status: ({ text: "", tone: "plain", glyph: "" })
    property bool selected: false
    readonly property bool compact: width < 212
    property string wallUrl: ""
    property string subjectUrl: ""
    property string backgroundUrl: ""
    property string depthUrl: ""

    signal chosen()

    readonly property var planes: Lithic.planes()
    readonly property bool hovered: hover.hovered && card.enabled
    readonly property bool pressed: tap.pressed

    implicitWidth: 220
    implicitHeight: 92
    opacity: enabled ? 1 : Lithic.disabledOpacity
    activeFocusOnTab: true
    Accessible.role: Accessible.RadioButton
    Accessible.name: card.title
    Accessible.checked: card.selected
    Accessible.description: card.line
    Accessible.onPressAction: card.chosen()
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            card.chosen();
            event.accepted = true;
        }
    }

    transform: Translate {
        y: card.hovered && !card.pressed ? -(Lithic.style.size.lift || 2) : 0
        ChiselNumberBehavior on y { duration: Lithic.style.motion.hoverIn }
    }

    CutRect {
        id: plate
        anchors.fill: parent
        scale: card.pressed ? Math.min(0.985, Lithic.style.size.cardPressRatio) : 1
        cut: LithicTokens.cut.mid
        fill: card.selected ? Lithic.mix(card.planes.card, Lithic.gold, 0.1)
            : Lithic.hoverPlane(card.planes.card, card.hovered ? 1 : 0)
        strokeWidth: card.selected ? 2 : 1
        strokeColor: card.selected ? Lithic.gold
            : (card.planes.cardStroke !== undefined && card.planes.cardStroke !== null
                ? card.planes.cardStroke : Lithic.vein)
        ChiselNumberBehavior on scale { duration: Lithic.style.motion.press }
        ChiselColorBehavior on fill { duration: card.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut }
    }

    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: card.activeFocus
        cut: LithicTokens.cut.mid
    }

    StageModeThumb {
        id: image
        anchors.left: parent.left
        anchors.top: parent.top
        anchors.bottom: card.compact ? name.top : parent.bottom
        anchors.margins: LithicTokens.space.s2
        width: card.compact ? card.width - LithicTokens.space.s2 * 2 : card.width * 0.40
        mode: card.mode
        wallUrl: card.wallUrl
        subjectUrl: card.subjectUrl
        backgroundUrl: card.backgroundUrl
        depthUrl: card.depthUrl
        animate: card.hovered
    }
    Label {
        id: name
        x: card.compact ? LithicTokens.space.s2 : image.x + image.width + LithicTokens.space.s3
        width: Math.max(0, card.width - x - LithicTokens.space.s2)
        y: card.compact ? card.height - height - LithicTokens.space.s2
            : (card.height - height - (mark.visible ? mark.height + LithicTokens.space.s2 : 0)) / 2
        horizontalAlignment: card.compact ? Text.AlignHCenter : Text.AlignLeft
        typeRole: "row"
        font.weight: Font.DemiBold
        inkRole: card.selected ? "gold" : "fg"
        elide: Text.ElideRight
        text: card.title
    }
    StageChip {
        id: mark
        visible: !card.compact && text !== "" && implicitWidth <= name.width
        x: name.x
        y: name.y + name.height + LithicTokens.space.s2
        text: card.status.text || ""
        tone: card.status.tone || "plain"
        glyph: card.status.glyph || ""
        solid: card.selected && card.status.tone === "gold"
    }

    HoverHandler {
        id: hover
        cursorShape: Qt.PointingHandCursor
    }
    TapHandler {
        id: tap
        onTapped: card.chosen()
    }
}
