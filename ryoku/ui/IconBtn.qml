import QtQuick
import Lithic as L

// `glyph` is an icon's name, as the Lithic parts take it
L.IconPlaque {
    id: btn

    property bool armed: true
    property bool stealFocus: false     // see Btn.stealFocus
    signal act()
    // what a setting row keeps free for it, whatever width its host reserved
    readonly property real leastWidth: implicitWidth

    kind: "quiet"
    small: true
    enabled: armed
    focusPolicy: stealFocus ? Qt.StrongFocus : Qt.TabFocus
    onClicked: act()
}
