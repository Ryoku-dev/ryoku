import QtQuick
import "../core"

// declares an interactive control to the Reticle: put one inside the control item itself
// (never on an item a later sibling overlaps). While the pointer rests on its parent it
// claims the parent in Pointer, so the Reticle brackets it with `label`. `labelSide` says
// where the label goes: "auto" (beside the brackets for targets under 48u, none for short
// targets wider than 320u such as full-width rows, above taller ones), "right", "left",
// "above", or "none" for a control whose own words already say it
HoverHandler {
    id: magnet

    property string label: ""
    property string labelSide: "auto"

    cursorShape: Qt.PointingHandCursor

    onHoveredChanged: {
        if (magnet.hovered)
            Pointer.claim(magnet.parent, magnet.label, magnet.labelSide);
        else
            Pointer.release(magnet.parent);
    }
    onLabelChanged: {
        if (magnet.hovered)
            Pointer.claim(magnet.parent, magnet.label, magnet.labelSide);
    }
    onLabelSideChanged: {
        if (magnet.hovered)
            Pointer.claim(magnet.parent, magnet.label, magnet.labelSide);
    }
    onEnabledChanged: {
        if (!magnet.enabled)
            Pointer.release(magnet.parent);
    }
    Component.onDestruction: Pointer.release(magnet.parent)
}
