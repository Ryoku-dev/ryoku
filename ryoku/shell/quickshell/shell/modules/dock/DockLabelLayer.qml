import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services

// The hover name label where a layer's popups lie no higher than the layer, so
// DockLabel would stay under the windows with the dock. It is a layer surface
// above them and spans the dock's edge like the dock, so both start at the same
// place.
PanelWindow {
    id: label

    required property string edge
    required property string name
    // Centre of the hovered island, along the dock's surface.
    required property real along
    // From the edge of the free area to the label.
    required property real off

    readonly property bool horizontal: label.edge === "top" || label.edge === "bottom"
    readonly property real maxWidth: 240

    color: "transparent"
    WlrLayershell.namespace: "ryoku-dock-label"
    WlrLayershell.layer: WlrLayer.Top
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    // It keeps clear of what others reserve and reserves nothing.
    exclusiveZone: 0
    // Click-through, so the label never takes the hover from the dock.
    mask: Region {}

    anchors {
        left: label.horizontal || label.edge === "left"
        right: label.horizontal || label.edge === "right"
        top: !label.horizontal || label.edge === "top"
        bottom: !label.horizontal || label.edge === "bottom"
    }
    margins {
        left: label.edge === "left" ? label.off : 0
        right: label.edge === "right" ? label.off : 0
        top: label.edge === "top" ? label.off : 0
        bottom: label.edge === "bottom" ? label.off : 0
    }
    implicitWidth: label.maxWidth
    implicitHeight: face.height

    DockLabelFace {
        id: face
        name: label.name
        maxWidth: label.maxWidth
        x: label.horizontal ? Math.max(0, Math.min(label.width - width, Math.round(label.along - width / 2)))
            : label.edge === "right" ? label.width - width : 0
        y: label.horizontal ? 0 : Math.max(0, Math.min(label.height - height, Math.round(label.along - height / 2)))
    }
}
