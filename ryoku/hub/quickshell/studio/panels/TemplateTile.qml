import QtQuick
import Lithic
import Ryoku.Ui.Singletons

// a ready-made design to start from: its picture and its name
Column {
    id: root
    property var template: ({ id: "", name: "", moves: false, thumb: "" })
    property bool selected: false
    signal picked()

    width: 208
    spacing: LithicTokens.space.s1
    opacity: enabled ? 1 : Lithic.disabledOpacity

    Item {
        width: root.width
        height: Math.round(root.width * 294 / 440)
        activeFocusOnTab: true
        Accessible.role: Accessible.Button
        Accessible.name: I18n.tr("Start from %1").replace("%1", I18n.tr(root.template.name))
        Accessible.onPressAction: root.picked()
        Keys.onReturnPressed: root.picked()
        Keys.onSpacePressed: root.picked()
        FocusRing {
            x: -outset
            y: -outset
            width: parent.width + outset * 2
            height: parent.height + outset * 2
            cut: LithicTokens.cut.small
            keyboardFocusVisible: parent.activeFocus
        }
        Lift {
            anchors.fill: parent
            hovered: over.hovered
            pressed: tap.pressed

            CutRect {
                anchors.fill: parent
                cut: LithicTokens.cut.small
                fill: over.hovered ? Lithic.hoverPlane(Lithic.field) : Lithic.field
                strokeColor: root.selected ? Lithic.gold : over.hovered ? Lithic.sel : Lithic.vein
                strokeWidth: root.selected ? 2 * Lithic.style.size.hairline : Lithic.style.size.hairline
                Image {
                    anchors.fill: parent
                    anchors.margins: LithicTokens.space.s1
                    source: root.template.thumb ? "file://" + root.template.thumb : ""
                    sourceSize: Qt.size(440, 294)
                    fillMode: Image.PreserveAspectCrop
                    asynchronous: true
                }
                CutRect {
                    anchors.centerIn: moving
                    visible: moving.visible
                    width: moving.width + LithicTokens.space.s1
                    height: width
                    part: "menu"
                    fill: Lithic.paint("menu")
                }
                Glyph {
                    id: moving
                    anchors.right: parent.right
                    anchors.bottom: parent.bottom
                    anchors.margins: LithicTokens.space.s2
                    visible: root.template.moves
                    name: "animation"
                    size: 16
                    ink: Lithic.fg2
                }
            }
        }
        HoverHandler { id: over; cursorShape: Qt.PointingHandCursor }
        TapHandler { id: tap; onTapped: root.picked() }
    }
    Label {
        width: root.width
        text: I18n.tr(root.template.name)
        ink: root.selected ? Lithic.gold : Lithic.fg
        typeRole: "label"
        elide: Text.ElideRight
    }
}
