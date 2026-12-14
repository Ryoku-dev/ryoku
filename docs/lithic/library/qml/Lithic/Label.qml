import QtQuick

Text {
    id: root

    property string typeRole: "body"
    property string inkRole: typeRole === "detail" ? "fg2" : "fg"
    property color ink: _roleColor(inkRole)
    // Counts, proofs and values that change in place keep their width
    property bool numeric: false
    // a stamp or a column's head: spaced capitals in the engraved style, plain words elsewhere
    property bool stamp: false
    readonly property var token: Lithic.typeStyle(typeRole, Lithic.styleOf(root))
    readonly property real _scale: Lithic.scaleOf(root)

    // Labels carry names, paths and other external data. Markup must be an explicit opt-in.
    textFormat: Text.PlainText
    color: ink
    font.family: token.family
    font.pixelSize: Math.round(token.pixelSize * root._scale)
    font.weight: token.weight
    font.capitalization: stamp && Lithic.styleOf(root).look.engraved ? Font.AllUppercase : Font.MixedCase
    font.letterSpacing: stamp && Lithic.styleOf(root).look.engraved ? 1.4 : 0
    font.features: numeric ? { "tnum": 1 } : {}
    lineHeightMode: Text.FixedHeight
    lineHeight: Math.round(token.lineHeight * root._scale)
    renderType: Text.NativeRendering
    elide: Text.ElideRight

    function _roleColor(name) {
        var value = Lithic[name];
        return value === undefined ? Lithic.fg : value;
    }
}
