pragma Singleton

import QtQuick
import Quickshell
import Lithic
import Ryoku.Ui.Singletons

// Shared semantic palette & per-design tokens for all four Game Bar designs
// (Lithic, Material, Adwaita, Fluent). Every colour resolves from Lithic roles.
Singleton {
    id: tone

    readonly property string design: Lithic.design
    readonly property bool lithic: tone.design === "lithic"
    readonly property bool material: tone.design === "material"
    readonly property bool adwaita: tone.design === "adwaita"
    readonly property bool fluent: tone.design === "fluent"
    readonly property bool dark: Lithic.dark
    readonly property bool reduceMotion: Lithic.reduceMotion

    readonly property var _planes: Lithic.planes(tone.design)

    readonly property color side: _planes.side
    readonly property color pane: _planes.pane
    readonly property color paneStroke: _planes.paneStroke
    readonly property color card: _planes.card
    readonly property color cardStroke: _planes.cardStroke
    readonly property color field: Lithic.field
    readonly property color overlay: Lithic.stone4
    readonly property color stone3: Lithic.stone3
    readonly property color container: Lithic.container
    readonly property color containerInk: Lithic.containerInk

    // Fluent solid card surface: subtly accent-tinted, 100% opaque with specular rim
    readonly property color acrylic: Lithic.mix(_planes.card, Lithic.sel, tone.dark ? 0.035 : 0.025)
    readonly property color specular: Lithic.alpha(Lithic.fg, tone.dark ? 0.11 : 0.16)
    readonly property color shadow: Lithic.alpha(Lithic.scrim, tone.dark ? 0.78 : 0.30)

    readonly property color ink: Lithic.fg
    readonly property color ink2: Lithic.fg2
    readonly property color ink3: Lithic.fg3
    readonly property color line: tone.adwaita ? Lithic.alpha(Lithic.fg, 0.14) : Lithic.vein
    readonly property color edge: Lithic.edge
    readonly property color hoverWash: Lithic.alpha(Lithic.fg, tone.fluent ? (tone.dark ? 0.06 : 0.045) : (tone.dark ? 0.07 : 0.08))
    readonly property color pressWash: Lithic.alpha(Lithic.fg, tone.fluent ? 0.04 : (tone.dark ? 0.12 : 0.13))

    readonly property color select: Lithic.sel
    readonly property color selectInk: Lithic.onSel
    readonly property color gold: Lithic.gold
    readonly property color onGold: Lithic.onGold
    readonly property color goldInk: Lithic.goldInk
    readonly property color lyric: Lithic.gold

    readonly property color jade: Lithic.jade
    readonly property color lapis: Lithic.lapis
    readonly property color amber: Lithic.amber
    readonly property color danger: Lithic.jasper
    readonly property color dangerInk: Lithic.inkOn(Lithic.jasper)
    readonly property color scrim: Lithic.scrim

    readonly property bool engraved: tone.lithic
    readonly property bool showGloss: tone.lithic && UiPreferences.showJapaneseGloss

    // Style-authentic motion curves (matching ryoshot & OSD)
    readonly property var decelerate: [0, 0, 0.2, 1, 1, 1]
    readonly property var accelerate: [0.3, 0, 0.8, 0.15, 1, 1]
    readonly property var springFast: [0.42, 1.67, 0.21, 0.9, 1, 1]
    readonly property var springDefault: [0.38, 1.21, 0.22, 1, 1, 1]
    readonly property var fluentIn: [0, 0, 0, 1, 1, 1]
    readonly property var fluentOut: [0.7, 0, 1, 0.5, 1, 1]
    readonly property var adwaitaEase: [0.25, 0.46, 0.45, 0.94, 1, 1]

    readonly property int stateMs: tone.adwaita ? 100 : tone.fluent ? 83 : 120

    function dur(ms) {
        return Lithic.duration(ms);
    }

    readonly property int paneCut: LithicTokens.cut.large
    readonly property int cardCut: LithicTokens.cut.mid
    readonly property int controlCut: LithicTokens.cut.small
}
