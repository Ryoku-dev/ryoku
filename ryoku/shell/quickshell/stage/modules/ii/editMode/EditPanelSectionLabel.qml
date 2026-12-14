import QtQuick
import QtQuick.Layouts
import stage.modules.common
import stage.modules.common.widgets

/**
 * The heading over a run of rows on Edit Mode's panel.
 */
StyledText {
    Layout.fillWidth: true
    Layout.leftMargin: Appearance.sizes.space2
    Layout.topMargin: Appearance.sizes.space4
    Layout.bottomMargin: Appearance.sizes.space1
    font.family: Appearance.engraved ? Appearance.font.family.monospace : Appearance.font.family.main
    font.pixelSize: Appearance.engraved ? Appearance.font.pixelSize.smaller : Appearance.font.pixelSize.small
    font.weight: Font.Medium
    font.capitalization: Appearance.engraved ? Font.AllUppercase : Font.MixedCase
    font.letterSpacing: Appearance.font.trackLabel
    color: Appearance.colors.colSubtext
}
