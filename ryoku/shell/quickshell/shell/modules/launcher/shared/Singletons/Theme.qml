pragma Singleton
import QtQuick
import Quickshell
import Lithic
import shell.services as Svc
import Ryoku.Ui.Singletons as Ui
import "../lib/contrast.js" as Contrast

Singleton {
    // The launcher's printed look (mono capitals, hairlines, a bone lead, a hard shadow) is
    // Lithic's. The other styles draw it from their style file, unless the reader keeps each
    // component's own design (theme.subshellDesign "original").
    readonly property bool original: Svc.Theme.useSubshellDesign
    readonly property bool authored: Lithic.style.look.engraved || original

    // Accent follows the wallpaper when matchWallpaper is on (a core feature);
    // the fixed fallback is the Ryoku brand vermillion (website tokens.css).
    readonly property color brand:    !original ? Lithic.sel : Config.matchWallpaper ? Scheme.accent : "#e2342a"
    readonly property color verm:     brand
    readonly property color vermLit:  !original ? Lithic.sel : Config.matchWallpaper ? Qt.lighter(Scheme.accent, 1.22) : "#e83b30"
    readonly property color vermDeep: Config.matchWallpaper ? Qt.darker(Scheme.accent, 1.3) : "#b81f19"
    readonly property color gold:     "#d9a441"
    // warm-white text ramp (website --ink).
    readonly property color cream:    Ui.Tokens.ink
    readonly property color bright:   Ui.Tokens.ink
    // near-black canvas (website --paper), or palette surfaces when matching.
    readonly property color cardTop:  !original ? drawer : Config.matchWallpaper ? Scheme.base : "#16110b"
    readonly property color border:   !authored ? frame : Config.matchWallpaper ? Scheme.line : Qt.rgba(243/255, 237/255, 225/255, 0.14)
    readonly property color lineStrong: !authored ? Lithic.paint("cardStroke") : Qt.rgba(236/255, 226/255, 205/255, 0.40)
    readonly property color shadow:   "#000000"
    readonly property color tileBg:   !original ? drawerRaised : Config.matchWallpaper ? Scheme.elevated : "#1b150e"
    readonly property color subtle:   Ui.Tokens.inkDim
    readonly property color faint:    Ui.Tokens.inkMuted
    readonly property color iconDim:  Ui.Tokens.inkMuted
    readonly property color hair:     authored ? Ui.Tokens.lineSoft : Lithic.paint("rowLine")
    // the style's hover layer: the ink at its hover strength
    readonly property color sheen:    authored ? Ui.Tokens.tint5 : Lithic.alpha(Lithic.fg, Lithic.style.alpha.hoverInk)
    readonly property color vermDim:  "#b05a43"
    readonly property color vermDimDeep: "#65342b"
    readonly property color vermBurn: "#8f321d"
    readonly property color tickRest: "#8f8770"
    readonly property color threadBg: authored ? Qt.rgba(226/255, 52/255, 42/255, 0.13) : leadContainer
    readonly property color flameCore: "#ffd2bf"
    readonly property color flameGlow: "#ff9e64"

    // Shutter roles. The drawer stays in the same dark surface band as the
    // desktop while the promoted lead borrows the shared bone/Material role.
    // Only the thin provider rail carries route colour. In a style, the lead is the
    // chosen colour and the drawer is the window's own pane.
    readonly property color drawer: authored ? Ui.Tokens.paper : Lithic.paint("pane")
    readonly property color drawerRaised: authored ? Ui.Tokens.paperLift : Lithic.field
    readonly property color frame: authored ? Ui.Tokens.lineStrong : Lithic.paint("paneStroke")
    readonly property color leadContainer: !authored ? Lithic.paint("rowOn")
        : Config.matchWallpaper ? Ui.Tokens.bone : cream
    readonly property color onLead: authored ? leadForeground(leadContainer) : Lithic.paint("rowOnInk")
    readonly property color onLeadDim: leadMetadata(onLead, leadContainer)
    // the promoted result's plate: in a style a card on the pane, so the chosen row
    // below it is the only thing in the chosen colour
    readonly property color leadCard: authored ? leadContainer : Lithic.paint("card")
    readonly property color leadCardInk: authored ? onLead : Lithic.paint("rowInk")
    readonly property color leadCardMuted: leadMetadata(leadCardInk, leadCard)
    readonly property color modeActive: leadContainer
    readonly property color modeActiveInk: onLead
    readonly property color modeIdle: Ui.Tokens.light ? Qt.rgba(1, 1, 1, 0.76) : Qt.rgba(0, 0, 0, 0.76)
    readonly property color providerApps: Ui.Tokens.sun
    readonly property color providerFind: Config.matchWallpaper ? Scheme.accent2 : vermDim
    readonly property color providerRecent: Ui.Tokens.inkMuted
    readonly property color providerOther: Ui.Tokens.inkDim

    /**
     * Flame canvas ramp: literal hex strings (color type won't work), fed
     * directly to Canvas addColorStop/strokeStyle. A color property serializes
     * to #aarrggbb and corrupts the gradient render.
     */
    readonly property string flameInk:   "#e83b30"
    readonly property string flameEmber: "#7a2a1a"
    readonly property string flameBurn:  "#8f321d"
    readonly property string flameTip:   "#ffd2bf"
    readonly property color todayWarm: "#ff9e64"
    // Hero sky follows the palette when matching: the day line is the primary
    // (Ui.Tokens.sun); the night pair is the secondary accent, a hue kept
    // distinct from the day so the two scenes never collapse, lightened for a
    // legible disc. Match wallpaper off keeps the fixed gold / cool blue.
    readonly property color sunGold:  Config.matchWallpaper ? Ui.Tokens.sun : "#ffc777"
    readonly property color moonGlow: Config.matchWallpaper ? Scheme.accent2 : "#7aa2f7"
    readonly property color moonDisc: Config.matchWallpaper ? Qt.lighter(Scheme.accent2, 1.35) : "#c8d3f5"
    readonly property color creamMenu:   Qt.rgba(230/255, 220/255, 203/255, 0.82)
    readonly property real shadowOpacity: 0.5
    // type stack + brutalist geometry, the website language. A style sets its
    // labels in the sans, untracked and in words.
    readonly property string font: Ui.Tokens.ui
    readonly property string mono: authored ? Ui.Tokens.mono : font
    readonly property real tracking: authored ? 1 : 0
    readonly property int radius: 0
    readonly property real border2: 1
    readonly property int shadowStep: 6

    // The labels are written in capitals, which is how translations know them.
    // A style writes them as words; key names keep their capital (Enter, Ctrl+K).
    function words(text) {
        if (authored)
            return String(text);
        return Ui.Tokens.sentence(String(text)).replace(/\b(enter|tab|esc|ctrl|alt|shift)\b(\+\w)?/g,
            (key, name, plus) => name.charAt(0).toUpperCase() + name.slice(1) + (plus || "").toUpperCase());
    }

    // A name the printed look shows in capitals; a style starts it with one.
    function label(text) {
        var value = String(text);
        return authored ? value.toUpperCase() : value.charAt(0).toUpperCase() + value.slice(1);
    }

    // A type size in the launcher's scale: the printed look's own, or the style's role.
    function size(role, own) {
        return authored ? own : Lithic.typeStyle(role).pixelSize;
    }

    // A named part's corner in the style, or the launcher's own where it is authored.
    function corner(part, width, height, own) {
        return authored ? own : Lithic.partCorner(part, width, height);
    }

    function qmlColor(value) {
        return Qt.rgba(value.r, value.g, value.b, value.a);
    }

    function leadForeground(background) {
        return qmlColor(Contrast.readableForeground(
            background, Ui.Tokens.inkOnBone, bright, 4.5));
    }

    function leadMetadata(foreground, background) {
        return qmlColor(Contrast.mutedForeground(
            foreground, background, 4.5));
    }

    function contrastInk(background) {
        return leadForeground(background);
    }

    function providerRail(providerId, type) {
        var provider = String(providerId || "");
        var kind = String(type || "").toLowerCase();
        if (provider === "apps") return providerApps;
        if (provider === "find" || kind === "file" || kind === "folder"
                || kind === "image" || kind === "video")
            return providerFind;
        if (provider === "recent") return providerRecent;
        return providerOther;
    }

    /**
     * MPRIS trackArtists arrives as a JS array from some players and as a
     * plain string from others (Spotify); calling join on the string throws
     * and kills the whole binding. Handles both, falls back to trackArtist.
     */
    function joinArtists(artists, single) {
        if (artists && typeof artists.join === "function" && artists.length > 0)
            return artists.join(", ");
        if (artists && String(artists).length > 0)
            return String(artists);
        return single ? String(single) : "";
    }
}
