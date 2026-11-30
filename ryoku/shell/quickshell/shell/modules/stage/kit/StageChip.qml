import QtQuick
import Lithic

// A small state mark: a glyph and a word on the tone's mineral. Working
// glyphs turn while the chip is on screen.
CutRect {
    id: chip

    property string glyph: ""
    property string text: ""
    property string tone: "plain"
    property bool solid: false

    readonly property color toneColor: chip.tone === "gold" ? Lithic.gold
        : chip.tone === "jade" ? Lithic.jade
        : chip.tone === "lapis" ? Lithic.lapis
        : chip.tone === "amber" ? Lithic.amber
        : chip.tone === "jasper" ? Lithic.jasper
        : Lithic.fg2
    readonly property color ink: chip.solid ? Lithic.inkOn(chip.toneColor) : chip.toneColor
    readonly property bool spinning: chip.glyph === "progress_activity"

    cut: LithicTokens.cut.token
    fill: chip.solid ? chip.toneColor : Lithic.alpha(chip.toneColor, 0.14)
    strokeWidth: chip.solid ? 0 : 1
    strokeColor: Lithic.alpha(chip.toneColor, 0.45)
    implicitWidth: content.implicitWidth + LithicTokens.space.s3
    implicitHeight: 22

    ChiselColorBehavior on fill { duration: LithicTokens.motion.select }

    Row {
        id: content
        anchors.centerIn: parent
        spacing: LithicTokens.space.s1

        Glyph {
            id: mark
            visible: chip.glyph !== ""
            anchors.verticalCenter: parent.verticalCenter
            name: chip.glyph
            size: 14
            ink: chip.ink
            RotationAnimator on rotation {
                from: 0
                to: 360
                duration: LithicTokens.motion.working
                loops: Animation.Infinite
                running: chip.spinning && chip.visible && !Lithic.reduceMotion
            }
        }
        Text {
            anchors.verticalCenter: parent.verticalCenter
            text: chip.text
            color: chip.ink
            font.family: Lithic.font.sans
            font.pixelSize: 12
            font.weight: Font.DemiBold
        }
    }
}
