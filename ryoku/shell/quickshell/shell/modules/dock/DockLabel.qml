import QtQuick
import Quickshell
import shell.services

// The hover name label. A pinned dock sits below application windows, so the
// label is its own popup: where the compositor stacks a layer's popups above
// windows, the name stays readable when a window reaches the dock. Elsewhere
// DockLabelLayer shows it.
PopupWindow {
    id: label

    required property Item band
    required property string edge
    required property string name
    // Centre of the hovered island along the band.
    required property real along
    // Extent of the band away from the screen edge.
    required property real depth

    readonly property bool horizontal: label.edge === "top" || label.edge === "bottom"
    readonly property real gap: 8
    readonly property real maxWidth: 240
    readonly property int inward: label.edge === "bottom" ? Edges.Top
        : label.edge === "top" ? Edges.Bottom
        : label.edge === "left" ? Edges.Right : Edges.Left

    color: "transparent"
    implicitWidth: face.width
    implicitHeight: face.height
    // Click-through, so the label never takes the hover from the dock.
    mask: Region {}

    anchor.item: label.band
    anchor.edges: label.inward
    anchor.gravity: label.inward
    anchor.adjustment: PopupAdjustment.Slide
    anchor.rect.x: label.horizontal ? Math.round(label.along) : -label.gap
    anchor.rect.y: label.horizontal ? -label.gap : Math.round(label.along)
    anchor.rect.width: label.horizontal ? 1 : label.depth + 2 * label.gap
    anchor.rect.height: label.horizontal ? label.depth + 2 * label.gap : 1

    DockLabelFace {
        id: face
        name: label.name
        maxWidth: label.maxWidth
    }
}
