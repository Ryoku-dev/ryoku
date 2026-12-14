import QtQuick

Plaque {
    id: root

    property bool compact: false
    property bool menuOpen: false

    width: compact ? root._s.size.newPlaqueWidthCompact
                   : root._s.size.newPlaqueWidth
    height: compact ? root._s.size.newPlaqueHeightCompact
                    : root._s.size.newPlaqueHeight
    kind: "gold"
    part: "fab"
    small: compact
    glyph: menuOpen ? "close" : "add"
    text: compact ? "" : Lithic.tr("New")
    accessibleName: menuOpen ? Lithic.tr("Close New menu") : Lithic.tr("New")

    contentItem: Column {
        spacing: root.compact ? 0 : root._s.size.newPlaqueLabelGap
        transform: Translate {
            y: root._pressActive ? Lithic.pressSink : 0
            ChiselNumberBehavior on y { duration: Lithic.style.motion.press }
        }

        Glyph {
            anchors.horizontalCenter: parent.horizontalCenter
            name: root.glyph
            size: root.compact ? root._s.size.newPlaqueIconCompact
                               : root._s.size.newPlaqueIcon
            ink: root.ink
        }
        Label {
            visible: !root.compact
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.text
            typeRole: "label"
            ink: root.ink
        }
    }
}
