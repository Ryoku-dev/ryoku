pragma ComponentBehavior: Bound

import QtQuick
import "../.." as Pill
import shell.services
import "../../../../components"
import "../widgets" as Widgets
import Ryoku.Ui.Singletons

Item {
    id: root

    required property real s
    required property bool open

    readonly property var layouts: layoutControl.layouts
    readonly property string current: layoutControl.current

    // A compositor with no tiled-layout choice (niri) has nothing to pick:
    // hide rather than render rows whose choices all refuse.
    visible: layoutControl.available
    implicitWidth: 250 * s
    implicitHeight: layoutControl.available ? col.implicitHeight : 0

    Widgets.LayoutControl {
        id: layoutControl
        active: root.open
    }

    function choose(layout) {
        layoutControl.choose(layout)
    }

    function label(layout) {
        switch (layout) {
        case "dwindle": return I18n.tr("Dwindle");
        case "master": return I18n.tr("Master");
        case "scrolling": return I18n.tr("Scrolling");
        case "monocle": return I18n.tr("Monocle");
        case "stacking": return I18n.tr("Stacking");
        }
        return layout;
    }


    Column {
        id: col
        width: root.width
        spacing: 8 * root.s

        MicroLabel { label: I18n.tr("Layout"); s: root.s }

        Repeater {
            model: root.layouts
            delegate: Rectangle {
                id: lrow
                required property var modelData
                readonly property bool sel: root.current === lrow.modelData
                width: col.width
                height: 38 * root.s
                radius: Theme.radiusWidget
                color: lrow.sel ? Qt.alpha(Theme.primary, 0.16) : (lHov.hovered ? Theme.frameBg : "transparent")
                border.width: 1
                border.color: lrow.sel ? Theme.primary : (lHov.hovered ? Theme.frameBorder : Theme.outline)
                Behavior on color { ColorAnimation { duration: Motion.fast } }
                Behavior on border.color { ColorAnimation { duration: Motion.fast } }

                Text {
                    anchors.left: parent.left
                    anchors.leftMargin: 14 * root.s
                    anchors.verticalCenter: parent.verticalCenter
                    text: root.label(lrow.modelData)
                    color: lrow.sel ? Theme.primary : Theme.onSurface
                    font.family: Theme.fontPrimary
                    font.pixelSize: 12.5 * root.s
                    font.weight: lrow.sel ? Font.DemiBold : Font.Medium
                }
                GlyphIcon {
                    anchors.right: parent.right
                    anchors.rightMargin: 12 * root.s
                    anchors.verticalCenter: parent.verticalCenter
                    width: 13 * root.s
                    height: 13 * root.s
                    name: "check"
                    color: Theme.primary
                    stroke: 2
                    visible: lrow.sel
                }

                HoverHandler { id: lHov; cursorShape: Qt.PointingHandCursor }
                TapHandler { onTapped: root.choose(lrow.modelData) }
            }
        }
    }
}
