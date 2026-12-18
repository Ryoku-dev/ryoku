pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Blobs
import shell.services
import Ryoku.Ui.Singletons
import "../../services/lib/screens.js" as Screens
import "../bar/popouts"

// Per-monitor overlay that hosts the built-in dock's window-preview strip. The
// dock surface is a thin edge strip, so the strip grows on its own transparent
// layer above the desktop; its input mask covers only the open body, letting
// every other pixel fall through to applications.
PanelWindow {
    id: overlay

    required property var monitorScreen
    // Whether this monitor's dock surface is loaded: the strip serves the dock
    // that writes it, so with the dock disabled, replaced or still loading it
    // closes instead of lingering over applications. A frame bar's rail dock
    // hosts its own strip in FrameMenuManager.
    required property bool dockLoaded

    readonly property string screenName: overlay.screen ? overlay.screen.name : ""
    readonly property real s: Screens.monitorScale(overlay.screen,
        Wm.outputScale(overlay.screenName))
        * Math.max(0.7, Math.min(1.6, Config.fontScale)) * Tokens.uiScaleFor(overlay.screenName)

    screen: overlay.monitorScreen
    color: "transparent"
    visible: preview.shouldOpen || preview.heldOpen || preview.prog > 0.004
    WlrLayershell.namespace: "ryoku-dock-preview"
    WlrLayershell.layer: WlrLayer.Overlay
    WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
    exclusionMode: ExclusionMode.Ignore
    anchors { top: true; bottom: true; left: true; right: true }

    mask: Region {
        x: Math.round(preview.maskX)
        y: Math.round(preview.maskY)
        width: Math.max(0, Math.round(preview.maskW))
        height: Math.max(0, Math.round(preview.maskH))
    }

    BlobGroup {
        id: blobGroup
        color: Theme.surface
        borderWidth: 0
        smoothing: 0
        shadowStrength: 0
        shadowSize: 0
    }

    DockPreviewPopout {
        id: preview
        group: blobGroup
        s: overlay.s
        active: overlay.dockLoaded && !Wm.outputHasFullscreen(overlay.screenName)
        frameThickness: 0
        monitorName: overlay.screenName
    }
}
