import QtQuick

// what one row of a list or a setting group lies on, as the style in use builds its lists:
// nothing but ink under the pointer (Lithic), a plane of its own with a small gap (Material),
// one card with lines between (Adwaita), or a card each (Fluent)
CutRect {
    id: root

    property bool first: true
    property bool last: true
    property bool hovered: false
    property bool held: false
    property bool selected: false
    property bool focused: false
    // a row that takes no press keeps its plane still
    property bool acts: true

    // on a plane that is drawn already (a toned slab): only its answer to the pointer shows
    property bool bare: false

    readonly property var _s: Lithic.styleOf(root)
    readonly property string look: _s.look.rows
    readonly property color _base: bare && !selected ? "transparent" : Lithic.paint(selected ? "rowOn" : "rowPlane", _s)
    readonly property color ink: Lithic.paint(selected ? "rowOnInk" : "rowInk", _s)
    readonly property real _outer: partCut("row", "")
    readonly property real _inner: look === "segmented" && (selected || held || focused) ? _outer
        : look === "segmented" && hovered && acts ? partCut("rowHover", "") : partCut("rowInner", "")
    property real _innerShown: _inner
    ChiselNumberBehavior on _innerShown { duration: Lithic.style.motion.effects }

    part: "row"
    cutTopLeft: first || bare ? _outer : _innerShown
    cutTopRight: cutTopLeft
    cutBottomLeft: last || bare ? _outer : _innerShown
    cutBottomRight: cutBottomLeft
    // one state layer, the strongest: a press, else hover or keyboard focus (Material's 0.10)
    readonly property real _layer: !acts ? 0
        : held ? Lithic.style.alpha.pressRow + (_base.a === 0 ? Lithic.style.alpha.hoverPlane : 0)
        : Math.max(hovered ? Lithic.style.alpha.hoverPlane : 0, focused ? Lithic.style.alpha.focusFill : 0)
    fill: _layer <= 0 ? _base : _base.a === 0 ? Lithic.alpha(ink, _layer) : Lithic.mix(_base, ink, _layer)
    strokeColor: !bare && (look === "cards" || look === "boxed") ? Lithic.paint("cardStroke", _s) : "transparent"
    strokeWidth: LithicTokens.size.hairline
    pressInk: ink

    ChiselColorBehavior on fill {
        duration: root.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
    }

    Rectangle {
        visible: root.look === "boxed" && !root.first
        width: parent.width
        height: LithicTokens.size.hairline
        y: -height
        color: Lithic.paint("rowLine", root._s)
    }

    // a row's ring stays inside it, where the next row cannot cover it
    FocusRing {
        anchors.fill: parent
        keyboardFocusVisible: root.focused
        part: "row"
        cut: root._outer
    }
}
