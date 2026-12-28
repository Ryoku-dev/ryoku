pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui.Singletons
import shell.services
import "../../services/lib/dock.js" as DockList
import stage
import shell.modules.stage.frame

// The Ryoku dock: a first-class shell surface (namespace ryoku-dock), one per
// monitor and style-agnostic -- it no longer belongs to any bar. A frosted
// island row (DockBand) on the screen edge OPPOSITE the bar, revealed by a peek
// strip when autohide is on.
//
// Reveal is the point of this surface. The band shows when the dock is not
// autohiding, or the pointer is on it, or its workspace is empty, or nothing is
// focused, or a pin is being dragged -- and is forced away under a fullscreen
// window unless the pointer is in the peek strip. Hiding slides the band out by
// its own depth, leaving a 3 px peek inside the input mask; the empty margins
// stay click-through because the mask is only the band rect unioned with that
// strip.
//
// While the Stage Editor frames this monitor the dock is part of the desktop
// preview, so it holds revealed and rises above the lifted desktop.
PanelWindow {
    id: dock

    // ── edge: explicit, or auto (opposite the bar) ───────────────────────────
    readonly property string edge: Dock.resolvedEdge()
    readonly property bool horizontal: dock.edge === "top" || dock.edge === "bottom"

    // ── sizing ────────────────────────────────────────────────────────────────
    readonly property bool autohide: Dock.cfg("autohide", false)
    readonly property real configuredEdgeGap: Math.max(-24, Math.min(64, Number(Dock.cfg("edgeGap", 0))))
    readonly property real edgeGap: Math.max(0, 8 + dock.configuredEdgeGap)
    readonly property real peek: 3
    readonly property real depth: band.baseSize
    // Inner clearance for an icon's shadow and launch bounce, and more for a
    // magnified icon to rise into; it grows into the desktop, never off the
    // screen edge. The hover label is a surface of its own and needs none.
    readonly property real headroom: 30 + ((Dock.cfg("magnify", true) && !Perf.reduceMotion) ? 22 : 0)

    // The dock band's along-edge size and centre in screen coordinates (0 size
    // while the dock is off), so a neighbour -- the record island -- can park flush
    // beside the band instead of drifting into a corner. Uses the band's resting
    // geometry, independent of reveal, so an autohiding dock still defines a stable
    // lane. The band is centred on the edge, so the centre is the surface midpoint.
    readonly property real bandSize: dock.visible ? (dock.horizontal ? band.implicitWidth : band.implicitHeight) : 0
    readonly property real bandCenter: dock.horizontal ? (dock.width / 2) : (dock.height / 2)

    // Set by the host: the Stage Editor is framing this monitor.
    property bool stageEditing: false

    color: "transparent"
    visible: Dock.cfg("enabled", false)
    // `screen` is PanelWindow's own property, set per monitor from shell.qml.
    WlrLayershell.namespace: "ryoku-dock"
    // Lift along with the desktop while it is raised for text entry. The drop is
    // held back a beat: the desktop returns to Bottom in the same tick and nothing
    // orders the two surface commits, so dropping at once can re-map the dock first
    // and let the desktop land over it again (see dropDelay).
    WlrLayershell.layer: (dock.stageEditing || dock.desktopLiftHeld)
        ? WlrLayer.Overlay : (dock.autohide ? WlrLayer.Top : WlrLayer.Bottom)
    // True while the desktop is lifted, and for a short grace after it drops.
    property bool desktopLiftHeld: false
    readonly property bool desktopLifted: GlobalStates.desktopLifted[dock.screenName] === true
    onDesktopLiftedChanged: {
        if (desktopLifted) {
            dropDelay.stop();
            dock.desktopLiftHeld = true;
        } else {
            dropDelay.restart();
        }
    }
    // The desktop's layer change must reach the compositor before the dock's, or
    // the desktop re-maps above the dock. No cheap signal reports that commit, so
    // wait a beat longer than a frame before dropping back.
    Timer {
        id: dropDelay
        interval: 250
        onTriggered: dock.desktopLiftHeld = false
    }
    exclusionMode: ExclusionMode.Normal
    // A pinned (non-autohide) dock reserves its depth; an autohiding one floats
    // over the desktop and reserves nothing.
    exclusiveZone: (!dock.autohide && dock.visible) ? Math.max(0, dock.depth + dock.edgeGap) : 0

    anchors {
        left: dock.horizontal || dock.edge === "left"
        right: dock.horizontal || dock.edge === "right"
        top: !dock.horizontal || dock.edge === "top"
        bottom: !dock.horizontal || dock.edge === "bottom"
    }
    implicitHeight: dock.horizontal ? frameLayer.extent : 0
    implicitWidth: dock.horizontal ? 0 : frameLayer.extent

    // ── reveal state machine ──────────────────────────────────────────────────
    readonly property bool monFullscreen: Wm.outputHasFullscreen(dock.screen ? dock.screen.name : "")
    readonly property bool pointerInside: band.hovered || peekHover.hovered
    readonly property string screenName: dock.screen ? dock.screen.name : ""
    readonly property bool workspaceEmpty: {
        if (!Dock.cfg("revealOnEmpty", true)) return false;
        const active = (Wm.workspaces ?? []).find(ws => ws.active && ws.output === dock.screenName);
        return active !== undefined && !(Wm.windows ?? []).some(w => w.workspace === active.id);
    }
    readonly property bool menuHere: Dock.menuOpen && Dock.menuScreen === dock.screenName
    readonly property bool popoutHeld: DockPreview.holds.has(dock.screenName)
        || MusicPreview.holds.has(dock.screenName)
    readonly property bool revealed: DockList.dockRevealed({
        stageEditing: dock.stageEditing,
        autohide: dock.autohide,
        fullscreen: dock.monFullscreen,
        pointerInside: dock.pointerInside,
        workspaceEmpty: dock.workspaceEmpty,
        anyFocused: Dock.anyFocused,
        dragging: band.dragging,
        menuHere: dock.menuHere,
        popoutHeld: dock.popoutHeld
    })

    // Publish exactly what the dock reserves, so a layout keeping clear of it
    // sees the same edge in and out of the Stage Editor. The zone is the
    // resting depth; reveal and hover animation never move it.
    function publishInset() {
        GlobalStates.setDockInset(dock.screenName,
            dock.exclusiveZone > 0 ? dock.edge : "", dock.exclusiveZone);
    }
    onExclusiveZoneChanged: dock.publishInset()
    onEdgeChanged: dock.publishInset()
    Component.onCompleted: {
        dock.publishInset();
        dock.desktopLiftHeld = dock.desktopLifted;
    }
    Component.onDestruction: GlobalStates.setDockInset(dock.screenName, "", 0)

    // Perp offset (the axis pointing away from the screen edge) of the band's
    // resting outer corner, and the direction it slides to hide. The far edges
    // (bottom, right) keep headroom before the band; the near edges (top, left)
    // keep the gap.
    readonly property real slideDist: dock.depth + dock.edgeGap - dock.peek
    readonly property real perpRest: (dock.edge === "bottom" || dock.edge === "right") ? dock.headroom : dock.edgeGap
    readonly property int perpSign: (dock.edge === "bottom" || dock.edge === "right") ? 1 : -1
    // Only the slide animates: perpRest follows the headroom, which resizes the
    // surface at once, so easing it would make a right dock jump inward.
    property real perpSlide: dock.revealed ? 0 : dock.perpSign * dock.slideDist
    Behavior on perpSlide { enabled: !Perf.reduceMotion; NumberAnimation { duration: Motion.menuSlide; easing.type: Motion.menuSlideCurve } }
    readonly property real perpPos: dock.perpRest + dock.perpSlide
    // Draw the dock with the desktop when Stage shrinks this output.

    StageFramedLayer {
        id: frameLayer
        screenName: dock.screenName
        edge: dock.edge
        restThickness: dock.depth + dock.edgeGap + dock.headroom
        screenWidth: dock.screen?.width ?? 1920
        screenHeight: dock.screen?.height ?? 1080
        originX: dock.anchors.left ? 0 : screenWidth - dock.width
        originY: dock.anchors.top ? 0 : screenHeight - dock.height

        DockBand {
            id: band
            edge: dock.edge
            screenName: dock.screenName
            reservedDepth: dock.depth + dock.edgeGap

            // Centre along the band's own axis; slide along the perpendicular one.
            x: dock.horizontal ? Math.round((parent.width - band.implicitWidth) / 2) : dock.perpPos
            y: dock.horizontal ? dock.perpPos : Math.round((parent.height - band.implicitHeight) / 2)
            Behavior on x { enabled: dock.horizontal && !Perf.reduceMotion; NumberAnimation { duration: Motion.menuSlide; easing.type: Motion.menuSlideCurve } }
            Behavior on y { enabled: !dock.horizontal && !Perf.reduceMotion; NumberAnimation { duration: Motion.menuSlide; easing.type: Motion.menuSlideCurve } }
        }

        // The peek strip: a thin always-masked band at the very screen edge, so a
        // hidden dock can still be revealed by pointer proximity. It tracks the band
        // along the axis but stays pinned to the edge across it.
        Item {
            id: peekStrip
            x: dock.horizontal ? band.x : (dock.edge === "left" ? 0 : parent.width - dock.edgeGap)
            y: dock.horizontal ? (dock.edge === "top" ? 0 : parent.height - dock.edgeGap) : band.y
            width: dock.horizontal ? band.width : dock.edgeGap
            height: dock.horizontal ? dock.edgeGap : band.height
            HoverHandler { id: peekHover }
        }
    }
    LazyLoader {
        active: Wm.caps.popupsAboveWindows !== true
        DockLabelLayer {
            // Where the hovered island is on the dock's surface, also in the editor's card.
            readonly property rect at: dock.horizontal
                ? frameLayer.maskRect(band.x + band.labelAlong, band.y, 0, band.height)
                : frameLayer.maskRect(band.x, band.y + band.labelAlong, band.width, 0)
            screen: dock.screen
            visible: dock.visible && band.labelShown
            // Over the dock too, while the editor or the lifted desktop holds it up there.
            WlrLayershell.layer: dock.WlrLayershell.layer === WlrLayer.Overlay ? WlrLayer.Overlay : WlrLayer.Top
            edge: dock.edge
            name: band.labelName
            along: dock.horizontal ? at.x : at.y
            off: 8 - dock.exclusiveZone + (dock.edge === "bottom" ? dock.height - at.y
                : dock.edge === "top" ? at.y + at.height
                : dock.edge === "right" ? dock.width - at.x : at.x + at.width)
        }
    }

    readonly property rect bandInputRect: frameLayer.maskRect(band.x, band.y, band.width, band.height)
    readonly property rect peekInputRect: frameLayer.maskRect(peekStrip.x, peekStrip.y,
        peekStrip.width, peekStrip.height)
    // Input mask = band rect ∪ peek strip, so the empty margins and the magnify
    // headroom stay click-through.
    mask: Region {
        Region {
            x: Math.round(dock.bandInputRect.x)
            y: Math.round(dock.bandInputRect.y)
            width: Math.round(dock.bandInputRect.width)
            height: Math.round(dock.bandInputRect.height)
        }
        Region {
            x: Math.round(dock.peekInputRect.x)
            y: Math.round(dock.peekInputRect.y)
            width: Math.round(dock.peekInputRect.width)
            height: Math.round(dock.peekInputRect.height)
        }
    }
}
