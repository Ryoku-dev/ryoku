pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import shell.services
import Ryoku.Ui.Singletons

// One passive overlay per output and kind (volume, mic, brightness, keyboard).
// Ryoku's own look (OsdLook) follows the desktop's design and names its edge,
// its gap from that edge and its reveal; a store design names its edge and
// reveal the same way. The window is built on a trigger and kept mapped until
// the look's exit has finished, so an idle desktop holds none of them.
// a store design keeps its window since it loads async and owns its reveal
Scope {
    id: host

    required property var modelData
    required property string kind

    // A selected osd contribution draws in this window, in place of Ryoku's
    // look; the keyboard-layout readout stays Ryoku's own. A lock readout is a
    // produced line too, so a store design that only knows levels never sees it.
    readonly property bool ownLine: host.kind === "keyboard" || host.kind === "lock"
    readonly property var selection: !host.ownLine ? Shells.selected("osd") : null
    readonly property bool storeChosen: !host.ownLine && (host.selection !== null
        || (Designs.osd !== Designs.shipped && Designs.osdUrl !== ""))
    // Kairos and Orpheus draw their own volume and brightness feedback; the
    // keyboard layout is still the shell's to show. A selection makes the
    // style own the OSD too, but its drawing is this window's.
    readonly property bool styleOwns: !host.ownLine && Config.styleOwnsFeedback
        && host.selection === null
    // mirrored here so the loader never reads its own item
    property bool lingering: false

    OsdSource {
        id: feed
        kind: host.kind
    }

    LazyLoader {
        id: windowLoader
        active: !host.styleOwns && (host.storeChosen || feed.flashing || host.lingering)

        PanelWindow {
            id: win

            // Logical sizes follow this output's UI scale; the active item's OSD
            // scale (Shells.osdScale) sizes only Ryoku's own look.
            readonly property real us: Tokens.uiScaleFor(host.modelData ? host.modelData.name : "")
            readonly property bool storeRuns: host.storeChosen && designLoader.storeRuns
            readonly property bool stockRuns: Designs.osdReady && !win.storeRuns
            readonly property bool lingering: (win.storeRuns ? designLoader.reveal : look.reveal) > 0.01
            onLingeringChanged: host.lingering = win.lingering
            Component.onDestruction: host.lingering = false

            // A single edge anchor lets layer shell centre the other axis, and none
            // centres both. The gap is kept from that edge, outside any bar's or
            // dock's exclusive zone, so a look anchored with no gap sits right
            // against the system's chrome.
            readonly property string placement: win.storeRuns ? designLoader.placement : look.placement
            readonly property real gap: win.storeRuns ? 24 * win.us : look.gap

            screen: host.modelData
            visible: Designs.osdReady && (feed.flashing || win.lingering)
            color: "transparent"
            exclusionMode: ExclusionMode.Normal
            exclusiveZone: 0
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            WlrLayershell.namespace: host.ownLine
                ? (host.kind === "keyboard" ? "ryoku-keyboard-osd" : "ryoku-lock-osd")
                : "ryoku-osd"

            anchors.top: win.placement === "top"
            anchors.bottom: win.placement === "bottom"
            anchors.left: win.placement === "left"
            anchors.right: win.placement === "right"
            margins.top: win.placement === "top" ? win.gap : 0
            margins.bottom: win.placement === "bottom" ? win.gap : 0
            margins.left: win.placement === "left" ? win.gap : 0
            margins.right: win.placement === "right" ? win.gap : 0

            implicitWidth: win.storeRuns
                ? (designLoader.item ? designLoader.item.implicitWidth : 0) : look.implicitWidth
            implicitHeight: win.storeRuns
                ? (designLoader.item ? designLoader.item.implicitHeight : 0) : look.implicitHeight

            OsdLook {
                id: look
                anchors.fill: parent
                active: win.stockRuns
                kind: host.kind
                u: win.us * Shells.osdScale
                shown: feed.flashing
                value: feed.value
                maxValue: feed.maxValue
                muted: feed.muted
                iconName: feed.iconName
                label: feed.label
            }

            OsdDesignLoader {
                id: designLoader
                anchors.fill: parent
                kind: host.kind
                selection: host.selection
                allowStore: !host.ownLine
                screen: host.modelData
                us: win.us
                shown: feed.flashing
                value: feed.value
                maxValue: feed.maxValue
                muted: feed.muted
                icon: feed.iconName
                iconSource: Qt.resolvedUrl("../../components/icons/"
                    + feed.iconName + "-symbolic.svg")
                label: feed.label
            }

            // This readout is passive and must never consume a pointer press.
            mask: Region {}
        }
    }
}
