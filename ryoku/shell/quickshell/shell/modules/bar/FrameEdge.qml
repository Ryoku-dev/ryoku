pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import shell.modules.stage.frame
import stage as Stage

// One of the four background reservation surfaces of the frame. It paints
// nothing and takes no input; its exclusive zone reserves the revealed bar's
// thickness plus the frame border so tiled windows clear the bar. A hidden or
// empty-collapsed bar reserves nothing, releasing the edge. Every bar and menu
// is content inside the single ryoku-frame overlay, never here. The four edges
// carry the whole screen reservation so the overlay can span the output with
// exclusiveZone -1 and still let a bar hide without unmapping the frame.
PanelWindow {
    id: frameEdge

    required property string edge          // "top" | "bottom" | "left" | "right"
    required property real reserve         // target exclusive zone in px, 0 = released
    readonly property bool horizontal: edge === "top" || edge === "bottom"

    // Reserve and surface size animate together, so a reveal slides the edge in
    // and a hide slides it out instead of snapping. It matches the measured
    // ease-out-cubic over 250 ms of the edge reservation reveal.
    property real zone: reserve
    Behavior on zone {
        NumberAnimation { duration: Motion.barReveal; easing.type: Motion.barRevealCurve }
    }

    color: "transparent"
    WlrLayershell.layer: WlrLayer.Background
    WlrLayershell.namespace: "ryoku-frame-edge"
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    exclusionMode: ExclusionMode.Normal
    exclusiveZone: Math.round(zone)

    // Publish the settled reservation (the target, not the animating zone) so
    // a layout keeping clear of the bar re-settles once per change.
    readonly property string screenName: frameEdge.screen?.name ?? ""
    readonly property int insetZone: Math.max(0, Math.round(frameEdge.reserve))
    function publishInset() {
        Stage.GlobalStates.setBarInset(frameEdge.screenName, "frame-" + frameEdge.edge,
            frameEdge.edge, frameEdge.insetZone);
    }
    onInsetZoneChanged: frameEdge.publishInset()
    Component.onCompleted: frameEdge.publishInset()
    Component.onDestruction: Stage.GlobalStates.setBarInset(frameEdge.screenName,
        "frame-" + frameEdge.edge, "", 0)

    // Anchor sets from contract 01 sec 1: horizontal edges span the full width
    // (both side anchors), vertical edges span the height left by the top and
    // bottom reservations. Each edge omits only its opposite edge.
    anchors {
        top: edge !== "bottom"
        bottom: edge !== "top"
        left: edge !== "right"
        right: edge !== "left"
    }
    // Keep the reservation scene mapped: layer order is fixed at map time, and
    // the exclusive-zone arrangement gives corners to the first mapped edge.
    // The fixed top, bottom, left, right order lets horizontal edges own the
    // shared corners while vertical edges inset between them.
    // Unmapping a collapsed edge and remapping it on reveal reorders the stack.
    // Keep the surface at a 1 px floor and drop only its exclusive zone when
    // the bar hides.
    implicitWidth: horizontal ? 0 : frameLayer.extent
    implicitHeight: horizontal ? frameLayer.extent : 0
    visible: true

    // Keep the reservation window's three-edge anchor contract while letting
    // its cross-edge extent follow the Stage card. The exclusive zone is still
    // `zone`, so clients never reflow when edit mode opens.
    StageFramedLayer {
        id: frameLayer
        screenName: frameEdge.screenName
        edge: frameEdge.edge
        restThickness: Math.max(1, Math.round(frameEdge.zone))
        screenWidth: frameEdge.screen?.width ?? 1920
        screenHeight: frameEdge.screen?.height ?? 1080
    }

    mask: Region {}
}
