import QtQuick
import QtQuick.Templates as T
import Lithic
import "../Singletons"

// one page in the list pane: its title over a live summary
T.AbstractButton {
    id: root

    property string summary: ""
    property string glyph: ""
    property string trailingGlyph: ""
    property bool selected: false
    property bool cursor: false

    readonly property bool _hover: root.hovered || root.cursor
    readonly property color _ink: root.selected ? Tone.chosenInk : Lithic.fg
    readonly property color _ink2: root.selected ? Tone.chosenInk2 : Lithic.fg2

    implicitWidth: Lithic.style.size.listMedium
    implicitHeight: root.summary.length > 0 ? 48 : 36
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: Accessible.Button
    Accessible.name: root.text
    Accessible.description: root.summary

    background: CutRect {
        cut: LithicTokens.cut.small
        fill: root.selected ? Tone.chosen
            : root.down ? Lithic.pressRow(Lithic.stone1)
            : root._hover ? Lithic.hoverPlane(Lithic.stone1) : "transparent"
        ChiselColorBehavior on fill {
            duration: root._hover ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
        }
        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            keyboardFocusVisible: root.visualFocus
            cut: LithicTokens.cut.small
        }
    }

    contentItem: Item {
        Glyph {
            id: lead
            visible: root.glyph.length > 0
            anchors.left: parent.left
            anchors.leftMargin: LithicTokens.space.s3
            anchors.verticalCenter: parent.verticalCenter
            name: root.glyph
            size: Lithic.style.size.menuIcon
            ink: root._ink2
        }

        Column {
            anchors.left: lead.visible ? lead.right : parent.left
            anchors.leftMargin: LithicTokens.space.s3
            anchors.right: trail.visible ? trail.left : parent.right
            anchors.rightMargin: LithicTokens.space.s3
            anchors.verticalCenter: parent.verticalCenter
            spacing: Lithic.style.size.settingsDetailGap

            Label {
                width: parent.width
                text: root.text
                horizontalAlignment: Text.AlignLeft
                typeRole: "row"
                ink: root._ink
            }
            Label {
                width: parent.width
                visible: root.summary.length > 0
                text: root.summary
                horizontalAlignment: Text.AlignLeft
                typeRole: "detail"
                ink: root._ink2
            }
        }

        Glyph {
            id: trail
            visible: root.trailingGlyph.length > 0
            anchors.right: parent.right
            anchors.rightMargin: LithicTokens.space.s3
            anchors.verticalCenter: parent.verticalCenter
            name: root.trailingGlyph
            size: Lithic.style.size.plaqueIconSmall
            ink: root._ink2
        }
    }
}
