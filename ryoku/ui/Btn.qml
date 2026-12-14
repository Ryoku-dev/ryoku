import QtQuick
import Lithic as L

L.Plaque {
    id: btn

    property bool primary: false
    property bool armed: true
    property bool compact: false
    // Off by default: inside a list row the commit's rebuild would destroy this
    // button mid-press. A page's own button turns it on, so a focused text field
    // commits its edit before the press acts (#294).
    property bool stealFocus: false
    signal act()
    // what a setting row keeps free for it, whatever width its host reserved
    readonly property real leastWidth: implicitWidth

    kind: primary ? "gold" : "line"
    small: compact
    enabled: armed
    focusPolicy: stealFocus ? Qt.StrongFocus : Qt.TabFocus
    onClicked: act()
}
