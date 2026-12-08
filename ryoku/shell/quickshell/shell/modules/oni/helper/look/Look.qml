pragma Singleton

import QtQuick
import Quickshell
import Lithic

// Oni Helper in the desktop's design (theme.design), followed live. The design
// decides corners, how a floating plane is set off from the page under it, the
// type's manner and the motion; every colour is a Lithic role, so the palette
// stays the reader's own (Ryoku's or the wallpaper's, light or dark).
//   lithic    a stone4 slip ruled by a vein hairline, cut corners, tracked mono
//             micro labels, short chisel moves, no overshoot
//   material  a tonal container with no outline, pills, the primary on a tonal
//             container, springs that pass their mark a little
//   adwaita   a near-white (or lifted) popover with a faint border, rounded,
//             calm ease-out, a small overshoot on arrival only
//   fluent    a faintly tinted layer with a thin outline, small corners, the
//             decelerate curve, no overshoot
// Sizes are reference px; every surface multiplies them by the output's UI
// scale (the nearest lithicScale, which the host window sets).
Singleton {
    id: look

    readonly property string design: Lithic.design
    readonly property bool lithic: look.design === "lithic"
    readonly property bool material: look.design === "material"
    readonly property bool adwaita: look.design === "adwaita"
    readonly property bool fluent: look.design === "fluent"
    readonly property bool dark: Lithic.dark
    readonly property bool still: Lithic.reduceMotion
    readonly property var planes: Lithic.planes(look.design)

    // ── planes: every helper surface floats over somebody else's page
    readonly property color bubble: look.material ? Lithic.mix(Lithic.stone4, Lithic.sel, look.dark ? 0.06 : 0.05)
        : look.adwaita ? (look.dark ? Lithic.mix(Lithic.stone4, Lithic.fg, 0.06) : Lithic.stone4)
        : look.fluent ? Lithic.mix(look.planes.card, Lithic.sel, look.dark ? 0.04 : 0.03)
        : Lithic.stone4
    readonly property color bubbleStroke: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.fg, look.dark ? 0.14 : 0.13)
        : look.adwaita ? Lithic.alpha(Lithic.fg, look.dark ? 0.1 : 0.09)
        : "transparent"
    readonly property real bubbleStrokeWidth: look.material ? 0 : 1
    // each design's own lift, two layers at most (from approval/form.js)
    readonly property var shadows: look.material ? [{ y: 3, blur: 12, spread: 1, a: look.dark ? 0.55 : 0.16 }, { y: 1, blur: 3, spread: 0, a: look.dark ? 0.5 : 0.2 }]
        : look.adwaita ? [{ y: 4, blur: 20, spread: 1, a: look.dark ? 0.6 : 0.13 }, { y: 1, blur: 3, spread: 1, a: look.dark ? 0.4 : 0.08 }]
        : look.fluent ? [{ y: 8, blur: 26, spread: 0, a: look.dark ? 0.62 : 0.18 }, { y: 1, blur: 3, spread: 0, a: look.dark ? 0.3 : 0.08 }]
        : [{ y: 10, blur: 28, spread: -2, a: look.dark ? 0.9 : 0.3 }]
    // the room a surface keeps round itself for its shadow (reference px)
    readonly property real bleed: 30

    // a field (input) inside a bubble
    readonly property color well: look.material ? Lithic.alpha(Lithic.fg, look.dark ? 0.07 : 0.05)
        : look.adwaita ? Lithic.alpha(Lithic.fg, look.dark ? 0.08 : 0.06)
        : look.fluent ? Lithic.alpha(look.dark ? Lithic.fg : "#ffffff", look.dark ? 0.05 : 0.7)
        : Lithic.alpha(Lithic.ground, 0.5)
    readonly property color wellStroke: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.fg, look.dark ? 0.12 : 0.14)
        : "transparent"
    readonly property bool wellLined: look.lithic || look.fluent

    // a card set into a bubble: the quote, a sense, an approval
    readonly property color inset: look.material ? Lithic.alpha(Lithic.fg, look.dark ? 0.055 : 0.045)
        : look.adwaita ? Lithic.alpha(Lithic.fg, look.dark ? 0.06 : 0.045)
        : look.fluent ? Lithic.alpha(Lithic.fg, look.dark ? 0.04 : 0.03)
        : "transparent"
    readonly property color insetStroke: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.fg, 0.1)
        : "transparent"

    // rows and buttons
    readonly property color hover: Lithic.alpha(Lithic.fg, look.dark ? 0.07 : 0.055)
    readonly property color press: Lithic.alpha(Lithic.fg, look.dark ? 0.12 : 0.1)
    // the row under the pointer or keyboard cursor
    readonly property color cursorRow: look.material ? Lithic.container : Lithic.alpha(Lithic.fg, look.dark ? 0.08 : 0.06)
    readonly property color cursorInk: look.material ? Lithic.containerInk : Lithic.fg
    // the one tonal action (the Oni mark, a chosen chip)
    readonly property color tonal: Lithic.container
    readonly property color tonalInk: look.material ? Lithic.containerInk : Lithic.fg
    // a pinned glyph, a chosen check
    readonly property color pinInk: look.material ? Lithic.containerInk : Lithic.goldInk
    readonly property color markInk: look.material ? Lithic.containerInk : Lithic.sel
    readonly property color rule: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.fg, 0.1)
        : Lithic.alpha(Lithic.fg, 0.09)
    readonly property color cap: look.lithic ? "transparent" : Lithic.alpha(Lithic.fg, look.dark ? 0.09 : 0.07)
    readonly property color capStroke: look.lithic ? Lithic.vein : look.fluent ? Lithic.alpha(Lithic.fg, 0.16) : "transparent"
    readonly property color danger: Lithic.jasper

    // ── the answer's layers, each a step off the plane it sits on: the deck
    // at the window's foot a step up (dark) or down (light), code a step down,
    // the person's own words on the design's tonal container
    readonly property color deck: look.lithic ? Lithic.mix(look.bubble, Lithic.ground, look.dark ? 0.45 : 0.55)
        : look.dark ? Lithic.mix(look.bubble, Lithic.fg, look.material ? 0.06 : 0.05)
        : Lithic.mix(look.bubble, Lithic.ground, look.material ? 0.55 : 0.5)
    readonly property color deckStroke: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.fg, look.dark ? 0.1 : 0.09)
        : look.adwaita && !look.dark ? Lithic.alpha(Lithic.fg, 0.06)
        : "transparent"
    // the deck's own lift where the design lifts things (dark only: in the
    // light a lower tone already sets it apart)
    readonly property var deckShadow: look.dark && !look.lithic ? { y: 2, blur: 10, a: 0.35 } : null
    readonly property color userFill: look.material ? Lithic.container
        : look.adwaita ? Lithic.alpha(Lithic.sel, look.dark ? 0.2 : 0.14)
        : look.fluent ? Lithic.alpha(Lithic.sel, look.dark ? 0.14 : 0.1)
        : Lithic.mix(look.bubble, Lithic.fg, look.dark ? 0.06 : 0.04)
    readonly property color userStroke: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.sel, 0.3)
        : "transparent"
    readonly property color userInk: look.material ? Lithic.containerInk : Lithic.fg
    readonly property color codeWell: look.lithic ? Lithic.mix(look.bubble, Lithic.ground, 0.7)
        : Lithic.mix(look.bubble, Lithic.ground, look.dark ? 0.55 : 0.6)
    readonly property color codeWellStroke: look.lithic ? Lithic.vein
        : look.fluent ? Lithic.alpha(Lithic.fg, 0.1)
        : "transparent"
    readonly property color codeHead: look.lithic ? Lithic.alpha(Lithic.vein, 0.35) : Lithic.alpha(Lithic.fg, look.dark ? 0.045 : 0.04)
    readonly property color codeInk: Lithic.fg
    // never fully opaque: inside a layer an opaque span would draw black
    readonly property color inlineCode: Lithic.alpha(Lithic.mix(look.bubble, Lithic.fg, look.dark ? 0.1 : 0.07), 0.99)
    readonly property color tableHead: Lithic.alpha(Lithic.fg, look.dark ? 0.05 : 0.04)
    readonly property color tableStroke: look.lithic ? Lithic.vein : Lithic.alpha(Lithic.fg, 0.12)
    readonly property color tableFill: "transparent"
    // the accent used as ink: links, bullets, code's calls
    readonly property color linkInk: look.material ? Lithic.sel : Lithic.goldInk
    readonly property color bulletInk: Lithic.alpha(look.linkInk, 0.9)
    readonly property color doneInk: Lithic.jade
    readonly property var syntax: ({ kw: String(Lithic.lapis), str: String(Lithic.jade), num: String(Lithic.amber), com: String(Lithic.fg3), fn: String(look.linkInk) })
    // Oni's mark on its tile: the host's mark in onSel on the accent (Lithic's BrandMark)
    readonly property color brandFill: Lithic.sel
    readonly property color brandInk: Lithic.onSel

    // ── shapes: cuts, which each design turns into its own corner
    readonly property real cutToken: LithicTokens.cut.token      // 3: keycaps, inline code
    readonly property real cutRow: LithicTokens.cut.small        // 8: rows, buttons, chips
    readonly property real cutRound: look.lithic ? LithicTokens.cut.small : 20   // the mark, the model chip, send, play
    readonly property real cutPill: look.lithic ? LithicTokens.cut.large : 28   // the selection pill, the read-aloud pill
    readonly property real cutBubble: look.lithic ? LithicTokens.cut.large : LithicTokens.cut.notch  // menus, composer, window
    readonly property real cutDeck: look.material ? 22 : look.adwaita ? LithicTokens.cut.mid : LithicTokens.cut.small   // the deck in the window's foot
    readonly property real cutUser: look.material ? 18 : look.adwaita ? LithicTokens.cut.mid : LithicTokens.cut.small   // the person's question
    readonly property real cutField: look.material ? 28 : look.adwaita ? LithicTokens.cut.mid : LithicTokens.cut.small
    readonly property real cutTip: look.lithic ? LithicTokens.cut.tooltip : 8
    function corner(cut, w, h) { return Lithic.cornerRadius(cut, w, h, look.design) }

    // ── type
    readonly property string sans: Lithic.font.sans
    readonly property string mono: Lithic.font.mono
    readonly property string icons: look.lithic ? "Material Symbols Sharp"
        : look.fluent ? "Material Symbols Outlined" : "Material Symbols Rounded"
    readonly property int iconWeight: look.material ? 500 : look.fluent ? 300 : 400
    readonly property bool fillChosen: look.material || look.adwaita
    readonly property bool monoMicro: look.lithic
    readonly property real tracking: look.lithic ? 1.2 : 0

    // ── motion (ms before Lithic.duration; reduced motion collapses all to 0)
    function dur(ms) { return Lithic.duration(ms) }
    // effects: colour and opacity never bounce
    readonly property int hoverInMs: LithicTokens.motion.hoverIn      // 160
    readonly property int hoverOutMs: LithicTokens.motion.hoverOut    // 100
    readonly property int pressMs: LithicTokens.motion.press          // 90
    readonly property int tipDelay: LithicTokens.motion.tooltipDelay  // 600
    // the pill's arrival and leaving
    readonly property bool pillSprings: look.material || look.adwaita
    readonly property int pillInMs: look.fluent ? 167 : 160
    readonly property var pillInCurve: look.fluent ? [0, 0, 0, 1] : [0.2, 0, 0, 1]
    readonly property int pillOpacityMs: look.fluent ? 83 : 120
    readonly property int pillOutMs: 100
    readonly property var pillOutCurve: look.fluent ? [0.7, 0, 1, 0.5] : [0.3, 0, 0.8, 0.15]
    // a menu unfolding from its trigger's edge (Lithic's dropdown)
    readonly property int menuOpenMs: look.adwaita ? 380 : look.fluent ? 250 : 440
    readonly property int menuCloseMs: look.adwaita ? 300 : look.fluent ? 200 : 380
    readonly property int subOpenMs: look.fluent ? 200 : 300
    readonly property int subCloseMs: look.fluent ? 160 : 240
    readonly property var menuOpenCurve: look.fluent ? [0, 0, 0, 1] : LithicTokens.motion.curveOpen
    readonly property var menuCloseCurve: look.fluent ? [0.7, 0, 1, 0.5] : LithicTokens.motion.curveClose
    readonly property bool menuBends: !look.fluent
    // the anchored unfold (Lithic's morph) per design
    readonly property int unfoldMs: look.material ? 500 : look.adwaita ? 380 : look.fluent ? 330 : 420
    readonly property int foldMs: look.material ? 300 : look.adwaita ? 260 : look.fluent ? 220 : 280
    readonly property var unfoldCurve: look.material ? [0.38, 1.21, 0.22, 1]
        : look.adwaita ? [0.3, 1.08, 0.5, 1]
        : look.fluent ? [0, 0, 0, 1]
        : LithicTokens.motion.curveMorph
    readonly property var foldCurve: look.fluent ? [0.7, 0, 1, 0.5] : [0.3, 0, 0.8, 0.15]
    readonly property real bow: look.fluent ? 0 : look.lithic ? LithicTokens.size.morphBow : 12
    // a size that changes in place (the window while it writes, the quote opening)
    readonly property bool sizeSprings: look.material || look.adwaita
    readonly property int sizeMs: look.fluent ? 250 : 240
    readonly property var sizeCurve: look.fluent ? [0, 0, 0, 1] : LithicTokens.motion.curveMorph
    readonly property int pinMs: look.fluent ? 120 : 160
    // the small spatial marks: M3E springs as Qt SpringAnimation values matched
    // to the discrete poles (ζ .6 k 800 fast, ζ .8 k 380 default)
    readonly property var springFast: ({ spring: 9.71, damping: 0.419, epsilon: 0.002 })
    readonly property var springDefault: ({ spring: 4.748, damping: 0.393, epsilon: 0.002 })
    readonly property bool overshoot: look.material || look.adwaita
}
