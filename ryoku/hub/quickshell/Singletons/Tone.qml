pragma Singleton

import QtQuick
import Quickshell
import Lithic

// Settings' surfaces and motion, in the design language the desktop draws in (Lithic.design).
// Every design lifts the page off the sidebar and a card off the page; Lithic also rules each
// plane with a cut hairline, and the round designs take their steps from their palette's surface
// containers. Every shape is a CutRect, so its corners follow the design too.
Singleton {
    readonly property string design: Lithic.shape.id
    readonly property bool flat: design === "lithic"
    // the sheet's ornaments (rulers, register marks, numbers, kanji) belong to the engraved
    // style; the others draw the same page without them
    readonly property bool engraved: Lithic.style.look.engraved

    // the planes of the style in use, from the library
    readonly property var _planes: Lithic.planes()

    // Material lays its sidebar out as segmented groups, as Android's Settings does: the groups
    // stand on the window's own ground, so the sidebar takes the page's tone, not a plane
    readonly property bool segmented: Lithic.style.look.rows === "segmented"
    readonly property color side: segmented ? Lithic.ground : _planes.side
    readonly property color pane: _planes.pane
    readonly property color paneStroke: _planes.paneStroke
    readonly property color card: _planes.card
    readonly property color cardStroke: _planes.cardStroke
    readonly property color line: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.1)
    readonly property color guide: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.16 : 0.2)
    readonly property color guideLit: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.36 : 0.42)
    // the round designs take their state layers from the style (Material: 0.08, 0.10)
    readonly property color hover: Lithic.alpha(Lithic.fg, engraved ? (Lithic.dark ? 0.06 : 0.07) : Lithic.style.alpha.hoverPlane)
    readonly property color press: Lithic.alpha(Lithic.fg, engraved ? (Lithic.dark ? 0.1 : 0.12) : Lithic.style.alpha.pressRow)
    readonly property color accent: Lithic.sel
    readonly property color accentInk: Lithic.onSel
    // a chosen tile among its like: Lithic's chosen tone, the accent elsewhere
    readonly property color chosen: engraved ? Lithic.container : Lithic.sel
    readonly property color chosenInk: engraved ? Lithic.containerInk : Lithic.onSel
    readonly property color chosenInk2: engraved ? Lithic.fg2 : Lithic.onSel2
    // the open page's wash and the ink on it
    readonly property color select: Lithic.paint("navOn", Lithic.style)
    readonly property color selectInk: Lithic.paint("navOnInk", Lithic.style)
    // a thing the reader picked, tinted in Lithic
    readonly property color picked: flat ? Lithic.container : select
    readonly property color pickedInk: flat ? Lithic.containerInk : selectInk

    // the sidebar's lines: how far the indicator stands from the edge, and where the words of a
    // page under a folder start, level with the folder's own
    readonly property var nav: Lithic.style.size
    readonly property int navEdge: engraved ? 4 : 8
    readonly property int navText: navEdge + nav.navInset + nav.navIcon + nav.navGap

    // cuts, which each design turns into its own corner
    readonly property int paneCut: LithicTokens.cut.large
    readonly property int cardCut: LithicTokens.cut.mid
    readonly property int rowCut: LithicTokens.cut.small

    // quick, interruptible feedback; a new target cuts into a running move. Lithic keeps the
    // sheet's own pace; the round designs move at their style's
    readonly property int quick: Lithic.duration(engraved ? 120 : Lithic.style.motion.hoverIn)
    readonly property int move: Lithic.duration(engraved ? 240 : Lithic.style.motion.spatial)
    readonly property int unfold: Lithic.duration(engraved ? Lithic.style.motion.spatial : Lithic.style.motion.unfold)
    readonly property int stagger: Lithic.reduceMotion ? 0 : engraved ? Lithic.style.motion.revealStagger : 18
    // what changes place runs on Lithic's big spring; the round designs ease out
    readonly property int travel: engraved ? Lithic.duration(Lithic.style.motion.spatial) : move
    readonly property int ease: engraved ? Easing.BezierSpline : Easing.OutCubic
}
