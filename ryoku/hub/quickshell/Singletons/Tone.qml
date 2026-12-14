pragma Singleton

import QtQuick
import Quickshell
import Lithic

// Settings' surfaces and motion, in the design language the desktop draws in (Lithic.design).
// Lithic lays everything on one paper and draws each plane by its cut hairline; the round
// designs lift the page and its groups of rows off the ground in their palette's surface
// containers. Every shape is a CutRect, so its corners follow the design too.
Singleton {
    readonly property string design: Lithic.shape.id
    readonly property bool flat: design === "lithic"
    // the sheet's ornaments (rulers, register marks, numbers, kanji) belong to the engraved
    // style; the others draw the same page without them
    readonly property bool engraved: Lithic.style.look.engraved

    // the planes of the style in use, from the library
    readonly property var _planes: Lithic.planes()

    readonly property color side: _planes.side
    readonly property color pane: _planes.pane
    readonly property color paneStroke: _planes.paneStroke
    readonly property color card: _planes.card
    readonly property color cardStroke: _planes.cardStroke
    readonly property color line: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.08 : 0.1)
    readonly property color guide: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.16 : 0.2)
    readonly property color guideLit: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.36 : 0.42)
    readonly property color hover: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.06 : 0.07)
    readonly property color press: Lithic.alpha(Lithic.fg, Lithic.dark ? 0.1 : 0.12)
    readonly property color accent: Lithic.sel
    readonly property color accentInk: Lithic.onSel
    // the open page's wash and the ink on it
    readonly property color select: engraved ? Lithic.container : Lithic.paint("navOn", Lithic.style)
    readonly property color selectInk: engraved ? Lithic.containerInk : Lithic.paint("navOnInk", Lithic.style)

    // the sidebar's lines: how far the indicator stands from the edge, and where the words of a
    // page under a folder start, level with the folder's own
    readonly property var nav: Lithic.style.size
    readonly property int navEdge: engraved ? 4 : 8
    readonly property int navText: navEdge + nav.navInset + nav.navIcon + nav.navGap

    // cuts, which each design turns into its own corner
    readonly property int paneCut: LithicTokens.cut.large
    readonly property int cardCut: LithicTokens.cut.mid
    readonly property int rowCut: LithicTokens.cut.small

    // quick, interruptible feedback; a new target cuts into a running move
    readonly property int quick: Lithic.duration(120)
    readonly property int move: Lithic.duration(240)
    readonly property int unfold: Lithic.duration(260)
    readonly property int stagger: Lithic.reduceMotion ? 0 : 18
}
