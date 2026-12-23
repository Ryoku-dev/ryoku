import QtQuick

// the box a field, a search or a picker stands in, as the style in use draws it
CutRect {
    id: root

    property bool hovered: false
    property bool pressed: false
    property bool focused: false
    property bool invalid: false
    readonly property var _s: Lithic.styleOf(root)
    // "field", or "search" where a style gives search a shape and a tone of its own
    readonly property color _base: Lithic.paint(part === "search" ? "search" : "field", _s)
    readonly property color _edge: Lithic.paint(part === "search" ? "searchStroke" : "fieldStroke", _s)
    readonly property color _focusInk: Lithic.paint("fieldFocus", _s)
    property real _held: pressed ? 1 : 0
    ChiselNumberBehavior on _held { duration: Lithic.style.motion.press }

    part: "field"
    partTo: "fieldPress"
    morph: _s.look.layer ? 0 : _held
    fill: !hovered ? _base
        : _base.a === 0 ? _base
        : Lithic.mix(_base, Lithic.fg, Lithic.style.alpha.hoverPlane)
    strokeColor: invalid ? Lithic.jasper
        : focused ? _focusInk
        : hovered && _base.a === 0 && _edge.a > 0 ? (_s.look.layer ? Lithic.fg : Lithic.fg3) : _edge
    strokeWidth: focused || (invalid && _edge.a === 0) ? _s.size.textFieldStrokeFocus : LithicTokens.size.textFieldStroke

    ChiselColorBehavior on fill {
        duration: root.hovered ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut
    }

    // the accent along the foot, in a style that marks focus there
    Item {
        readonly property real _line: root.focused ? root._s.size.textFieldLineFocus : root._s.size.textFieldLine
        visible: _line > 0
        anchors.left: parent.left
        anchors.right: parent.right
        anchors.bottom: parent.bottom
        height: _line
        clip: true

        CutRect {
            anchors.bottom: parent.bottom
            width: parent.width
            height: root.height
            part: "field"
            fill: root.invalid ? Lithic.jasper : root.focused ? Lithic.paint("fieldLine", root._s) : Lithic.edge
        }
    }
}
