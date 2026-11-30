import QtQuick
import Lithic
import stage.services
import "../../../../shell/modules/stage/kit"

/**
 * The selection's own toolbar: align and distribute, over whatever is picked.
 *
 * It appears only for two or more widgets, because that is the fewest a line
 * can be made of, and its distribute half needs three - the two ends of a
 * distribution are held where they are, so with nothing between them there is
 * nothing to place. Rather than hiding those two, they dim: a control that
 * comes and goes moves every other control on the row with it, and the row is
 * centred on the selection, so the whole thing would slide under the pointer
 * as a third widget is picked.
 *
 * It wears the same plate as the selected widget's context bar, so the one
 * selection has one toolbar look in every design.
 *
 * Drawn on the widgets surface rather than on the chrome's, unlike the widget
 * menu. The menu is summoned at a pointer that can be anywhere, including over
 * the bar; this belongs to a rectangle that is always inside the card, which
 * the bar and the dock are inset away from by construction. Staying on the
 * canvas means it shares the widgets' coordinate space and follows a group
 * drag with no mapping at all - it only has to undo the mode's shrink, which
 * is one number.
 */
Item {
    id: root

    property int count: 0
    readonly property bool canDistribute: root.count >= 3

    signal requested(string mode)

    implicitWidth: plate.width
    implicitHeight: plate.height

    readonly property var alignModes: [
        { "mode": "left", "symbol": "align_horizontal_left", "label": Translation.tr("Align left") },
        { "mode": "hcenter", "symbol": "align_horizontal_center", "label": Translation.tr("Align centre") },
        { "mode": "right", "symbol": "align_horizontal_right", "label": Translation.tr("Align right") },
        { "mode": "top", "symbol": "align_vertical_top", "label": Translation.tr("Align top") },
        { "mode": "vcenter", "symbol": "align_vertical_center", "label": Translation.tr("Align middle") },
        { "mode": "bottom", "symbol": "align_vertical_bottom", "label": Translation.tr("Align bottom") }
    ]
    readonly property var distributeModes: [
        { "mode": "hdistribute", "symbol": "align_justify_space_even", "label": Translation.tr("Even gaps across") },
        { "mode": "vdistribute", "symbol": "align_space_even", "label": Translation.tr("Even gaps down") }
    ]

    // The plate's own padding is part of the toolbar, not a hole through it.
    // Without this a press between two buttons reaches the canvas underneath,
    // which reads it as the start of a marquee and clears the very selection
    // the toolbar is about.
    MouseArea {
        anchors.fill: plate
        acceptedButtons: Qt.AllButtons
    }

    CutRect {
        id: plate
        readonly property var planes: Lithic.planes()
        width: row.implicitWidth + LithicTokens.space.s2 * 2
        height: 44
        cut: LithicTokens.cut.small
        fill: plate.planes.card
        strokeWidth: 1
        strokeColor: plate.planes.cardStroke !== undefined && plate.planes.cardStroke !== "transparent"
            ? plate.planes.cardStroke : Lithic.vein

        Row {
            id: row
            anchors.verticalCenter: parent.verticalCenter
            x: LithicTokens.space.s2
            spacing: LithicTokens.space.s1

            Repeater {
                model: root.alignModes
                delegate: StageBarButton {
                    required property var modelData
                    anchors.verticalCenter: parent.verticalCenter
                    glyph: modelData.symbol
                    tip: modelData.label
                    onClicked: root.requested(modelData.mode)
                }
            }

            Item {
                anchors.verticalCenter: parent.verticalCenter
                width: LithicTokens.space.s3
                height: 20
                Rectangle {
                    anchors.centerIn: parent
                    width: 1
                    height: parent.height
                    color: Lithic.vein
                }
            }

            // Kept live so its tip can say what it needs.
            Repeater {
                model: root.distributeModes
                delegate: StageBarButton {
                    required property var modelData
                    anchors.verticalCenter: parent.verticalCenter
                    glyph: modelData.symbol
                    tip: root.canDistribute ? modelData.label
                        : Translation.tr("Pick a third widget to spread them out")
                    opacity: root.canDistribute ? 1 : Lithic.disabledOpacity
                    onClicked: if (root.canDistribute)
                        root.requested(modelData.mode)
                }
            }
        }
    }
}
