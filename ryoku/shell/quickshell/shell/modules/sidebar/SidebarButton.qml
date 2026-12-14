import QtQuick
import Lithic

Plaque {
    id: root

    property real s: 1
    readonly property real lithicScale: root.s
    property bool primary: false
    property bool armed: true
    property bool compact: false
    signal act()

    kind: root.primary ? "gold" : Lithic.style.look.engraved ? "quiet" : "line"
    tint: root.kind === "quiet" ? Lithic.fg : "transparent"
    small: root.compact
    enabled: root.armed
    onClicked: root.act()

    CutRect {
        visible: root.kind === "quiet"
        anchors.fill: parent
        part: root.part
        strokeColor: Lithic.vein
        strokeWidth: LithicTokens.size.hairline
    }
    HoverHandler {
        enabled: root.enabled
        cursorShape: Qt.PointingHandCursor
    }
}
