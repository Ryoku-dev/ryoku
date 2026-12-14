import QtQuick
import QtQuick.Layouts
import stage.modules.common
import stage.modules.common.widgets
import Lithic as L

/**
 * A named choice on Edit Mode's panel, drawn as a wrapping run of chips.
 *
 * Settings answers the same question with ConfigSelectionArray, which lays its
 * options out as a fixed row of cards; the panel is 380px wide and four of
 * those do not fit. These wrap, and carry the icon Settings already picked for
 * each option so the two read as the same choice.
 *
 * Only the CHOSEN chip spends the words. Five labelled chips wrapped onto
 * three lines is most of a page spent saying what the options are called, and
 * the answer - which one is on - is the thing the eye is actually looking for.
 * The rest collapse to their icon and name themselves on hover, the same trade
 * ToolbarTabButton's `collapseInactiveLabel` makes in a narrow toolbar.
 */
ColumnLayout {
    id: root

    property string label: ""
    property var options: []
    property var currentValue: null
    property string lockedNote: ""
    // Off for a choice whose icons cannot carry it on their own.
    property bool compact: true

    signal selected(var value)

    spacing: Appearance.sizes.space2
    Layout.fillWidth: true

    EditPanelSectionLabel {
        Layout.topMargin: 0
        Layout.bottomMargin: 0
        visible: root.label !== ""
        text: root.label
    }

    Flow {
        Layout.fillWidth: true
        spacing: Appearance.sizes.space1

        Repeater {
            model: root.options

            delegate: Rectangle {
                id: chip
                required property var modelData
                readonly property bool current: String(chip.modelData.value) === String(root.currentValue)
                readonly property bool available: chip.modelData.enabled !== false
                readonly property string optionLabel: chip.modelData.displayName ?? String(chip.modelData.value)
                readonly property string optionIcon: chip.modelData.icon ?? ""
                // An option with no icon has nothing to collapse to.
                readonly property bool labelShown: !root.compact || chip.current || chip.optionIcon === ""

                implicitWidth: Math.max(52, chipRow.width + Appearance.sizes.space4)
                implicitHeight: 24
                radius: Appearance.engraved ? Appearance.rounding.small : L.Lithic.partCorner(chip.current ? "chipOn" : "chip", width, height)
                opacity: chip.available ? 1 : 0.5
                color: chip.current
                    ? Appearance.colors.colSecondary
                    : (chipMouse.containsPress ? Appearance.colors.colLayer1Active
                        : chipMouse.containsMouse ? Appearance.colors.colLayer1Hover
                        : "transparent")
                border.width: 1
                border.color: chip.current
                    ? Appearance.colors.colSecondary
                    : chipMouse.containsMouse ? Appearance.colors.colOutline
                    : Appearance.colors.colOutlineVariant

                readonly property color colOn: chip.current
                    ? Appearance.colors.colOnSecondary : Appearance.colors.colOnSurface

                Behavior on color {
                    enabled: !Appearance.reducedMotion
                    animation: Appearance.animation.elementMoveFast.colorAnimation.createObject(chip)
                }
                Behavior on implicitWidth {
                    enabled: !Appearance.reducedMotion
                    animation: Appearance.animation.elementMoveFast.numberAnimation.createObject(chip)
                }

                // A Row rather than a RowLayout: the label's width is what
                // animates, and a layout would keep its spacing around a
                // zero-width child, leaving a gap where the word used to be.
                Row {
                    id: chipRow
                    anchors.centerIn: parent
                    spacing: chip.labelShown ? Appearance.sizes.space1 : 0

                    Behavior on spacing {
                        enabled: !Appearance.reducedMotion
                        animation: Appearance.animation.elementMoveFast.numberAnimation.createObject(chipRow)
                    }

                    MaterialSymbol {
                        anchors.verticalCenter: parent.verticalCenter
                        visible: chip.optionIcon !== ""
                        text: chip.optionIcon
                        iconSize: 16
                        fill: chip.current ? 1 : 0
                        color: chip.colOn
                    }
                    StyledText {
                        anchors.verticalCenter: parent.verticalCenter
                        text: chip.optionLabel
                        font.pixelSize: Appearance.font.pixelSize.smaller
                        font.weight: Font.Medium
                        color: chip.colOn
                        clip: true
                        width: chip.labelShown ? implicitWidth : 0
                        opacity: chip.labelShown ? 1 : 0

                        Behavior on width {
                            enabled: !Appearance.reducedMotion
                            animation: Appearance.animation.elementMoveFast.numberAnimation.createObject(this)
                        }
                        Behavior on opacity {
                            enabled: !Appearance.reducedMotion
                            animation: Appearance.animation.elementMoveFast.numberAnimation.createObject(this)
                        }
                    }
                }

                // Below the chip, not above it: the panel's pages are clipped
                // flickables, and a tip drawn upward from the first run of
                // chips is cut off by the page's own top edge.
                StyledToolTipContent {
                    anchors.top: parent.bottom
                    anchors.topMargin: 4
                    anchors.horizontalCenter: parent.horizontalCenter
                    z: 100
                    visible: !chip.labelShown
                    text: chip.optionLabel
                    shown: chipMouse.containsMouse
                }

                MouseArea {
                    id: chipMouse
                    anchors.fill: parent
                    enabled: chip.available
                    hoverEnabled: true
                    cursorShape: Qt.PointingHandCursor
                    onClicked: root.selected(chip.modelData.value)
                }
            }
        }
    }

    EditPanelNotice {
        Layout.fillWidth: true
        visible: root.lockedNote !== ""
        text: root.lockedNote
    }
}
