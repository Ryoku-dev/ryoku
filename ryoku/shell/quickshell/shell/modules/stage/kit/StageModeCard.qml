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
    property bool compact: false
    property real thumbHeight: card.compact ? 92 : 120
    property string wallUrl: ""
    property string subjectUrl: ""
    property string backgroundUrl: ""
    property string depthUrl: ""

    signal chosen()

    readonly property var planes: Lithic.planes()
    readonly property bool hovered: hover.hovered && card.enabled
    readonly property bool pressed: tap.pressed

    implicitWidth: 220
    implicitHeight: body.implicitHeight + LithicTokens.space.s2 * 2
    activeFocusOnTab: true
    Accessible.role: Accessible.RadioButton
    Accessible.name: card.title
    Accessible.checked: card.selected
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
            card.chosen();
            event.accepted = true;
        }
    }

    transform: Translate {
        y: card.hovered && !card.pressed ? -2 : 0
        ChiselNumberBehavior on y { duration: LithicTokens.motion.hoverIn }
    }

    CutRect {
        id: plate
        anchors.fill: parent
        scale: card.pressed ? 0.985 : 1
        cut: LithicTokens.cut.mid
        fill: card.selected ? Lithic.mix(card.planes.card, Lithic.gold, 0.1)
            : Lithic.hoverPlane(card.planes.card, card.hovered ? 1 : 0)
        strokeWidth: card.selected ? 2 : 1
        strokeColor: card.selected ? Lithic.gold
            : (card.planes.cardStroke !== undefined && card.planes.cardStroke !== null
                ? card.planes.cardStroke : Lithic.vein)
        ChiselNumberBehavior on scale { duration: LithicTokens.motion.press }
        ChiselColorBehavior on fill { duration: card.hovered ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut }
    }

    FocusRing {
        anchors.fill: parent
        anchors.margins: -outset
        keyboardFocusVisible: card.activeFocus
        cut: LithicTokens.cut.mid
    }

    Column {
        id: body
        x: LithicTokens.space.s2
        y: LithicTokens.space.s2
        width: card.width - LithicTokens.space.s2 * 2
        spacing: LithicTokens.space.s2

        StageModeThumb {
            width: parent.width
            height: card.thumbHeight
            mode: card.mode
            wallUrl: card.wallUrl
            subjectUrl: card.subjectUrl
            backgroundUrl: card.backgroundUrl
            depthUrl: card.depthUrl
            animate: card.selected || card.hovered
        }
        // The name and its state share a row while they fit; a long state
        // ("Needs update") drops under the name instead of over it.
        Item {
            id: footer
            readonly property bool stacked: mark.visible
                && name.implicitWidth + mark.implicitWidth + LithicTokens.space.s3 > footer.width
            width: parent.width
            height: footer.stacked ? name.implicitHeight + LithicTokens.space.s1 + mark.implicitHeight
                : Math.max(name.implicitHeight, mark.implicitHeight)
            Label {
                id: name
                x: LithicTokens.space.s1
                y: footer.stacked ? 0 : (footer.height - height) / 2
                width: Math.min(implicitWidth, footer.width - LithicTokens.space.s1)
                elide: Text.ElideRight
                typeRole: "row"
                font.weight: Font.DemiBold
                text: card.title
            }
            StageChip {
                id: mark
                visible: card.status && card.status.text !== ""
                x: footer.stacked ? LithicTokens.space.s1 : footer.width - width
                y: footer.stacked ? name.implicitHeight + LithicTokens.space.s1 : (footer.height - height) / 2
                text: card.status ? card.status.text : ""
                tone: card.status ? card.status.tone : "plain"
                glyph: card.status ? card.status.glyph : ""
                solid: card.selected && card.status && card.status.tone === "gold"
            }
        }
        Label {
            visible: !card.compact && card.line !== ""
            x: LithicTokens.space.s1
            width: parent.width - LithicTokens.space.s1 * 2
            typeRole: "detail"
            wrapMode: Text.WordWrap
            text: card.line
        }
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
