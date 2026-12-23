import QtQuick

// what each kind of button is painted in, for the style it stands in
QtObject {
    property string kind: "gold"
    property var style: Lithic.style
    // an icon with no words wears the style's icon ink where it has no fill
    property bool iconOnly: false
    property bool usable: true

    // a style that tones a disabled control greys its fill and its ink apart
    readonly property bool _toned: !usable && style.look.disabled === "tone"
    // what is switched on is a chosen thing: tinted in Lithic, whose accent fills only the one
    // main action
    readonly property bool _tinted: style.shape === "cut"
    readonly property bool edged: kind === "line" || kind === "dangerLine"
    readonly property bool transparent: edged || kind === "quiet"
    readonly property color base: _toned ? (transparent ? "transparent" : Lithic.alpha(Lithic.fg, 0.1))
        : kind === "on" ? (_tinted ? Lithic.container : Lithic.sel)
        : kind === "danger" ? Lithic.jasper
        : kind === "tonal" ? Lithic.paint("buttonTonal", style)
        : kind === "line" ? Lithic.paint("buttonLine", style)
        : transparent ? "transparent" : Lithic.gold
    readonly property color ink: _toned ? Lithic.alpha(Lithic.fg, style.alpha.disabled)
        : kind === "on" ? (_tinted ? Lithic.containerInk : Lithic.onSel)
        : kind === "danger" ? Lithic.inkOn(Lithic.jasper)
        : kind === "dangerLine" ? Lithic.jasper
        : kind === "line" ? Lithic.paint("buttonLineInk", style)
        : kind === "quiet" ? Lithic.paint(iconOnly ? "iconInk" : "buttonQuietInk", style)
        : kind === "tonal" ? Lithic.paint("buttonTonalInk", style) : Lithic.onGold
    readonly property color stroke: !edged ? "transparent"
        : _toned ? Lithic.alpha(Lithic.fg, 0.1)
        : kind === "line" ? Lithic.paint("buttonLineStroke", style) : Lithic.jasper
    readonly property real strokeWidth: edged ? LithicTokens.size.hairline : 0
    readonly property real opacity: usable || _toned ? 1 : style.alpha.disabled

    function fill(hovered, held, focused) {
        if (!hovered && !held)
            return focused ? Lithic.stateFill(base, ink, false, false, true) : base;
        if (!style.look.layer && kind === "tonal")
            return Lithic.mix(base, Lithic.fg, style.alpha.hoverPlane);
        // the ripple is the press where there is one
        return Lithic.stateFill(base, ink, hovered, held && !style.look.ripple, focused);
    }
}
