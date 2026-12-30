import QtQuick
import Quickshell
import shell.services

// The hover name label. A pinned dock sits below application windows, so the
// label is its own popup: compositors stack a layer's popups above windows,
// which keeps the name readable when a window reaches the dock.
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
    readonly property real pad: 16
    readonly property real maxWidth: 240
    readonly property int inward: label.edge === "bottom" ? Edges.Top
        : label.edge === "top" ? Edges.Bottom
        : label.edge === "left" ? Edges.Right : Edges.Left

    color: "transparent"
    implicitWidth: Math.ceil(labelText.width + label.pad)
    implicitHeight: 22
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

    Rectangle {
        anchors.fill: parent
        radius: 6
        color: Qt.rgba(Theme.surfaceContainerHigh.r, Theme.surfaceContainerHigh.g, Theme.surfaceContainerHigh.b, 0.96)
        border.width: 1
        border.color: Qt.rgba(Theme.onSurface.r, Theme.onSurface.g, Theme.onSurface.b, 0.12)

        Text {
            id: labelText
            anchors.centerIn: parent
            width: Math.min(implicitWidth, label.maxWidth - label.pad)
            elide: Text.ElideRight
            text: label.name
            color: Theme.onSurface
            font.family: Theme.fontPrimary
            font.pixelSize: 11
            font.weight: Font.DemiBold
        }
    }
}
