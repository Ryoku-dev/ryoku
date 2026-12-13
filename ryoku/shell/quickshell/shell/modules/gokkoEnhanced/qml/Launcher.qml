pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui.Singletons
import shell.services

Scope {
    id: root
    property bool reserveCorner: false
    property bool openRequested: false
    readonly property bool shown: openRequested || closing.running
    property string monitor: ""
    function show(mon) {
        closing.stop();
        monitor = mon || Wm.focusedOutput || Quickshell.screens[0]?.name || "";
        openRequested = true;
    }
    function hide() {
        if (!openRequested)
            return;
        closing.restart();
        openRequested = false;
    }
    function toggle(mon) {
        if (openRequested)
            hide();
        else
            show(mon);
    }
    function stateDump() {
        const desk = loader.item as Desktop;
        return {
            open: openRequested,
            query: desk?.query || "",
            selectedIndex: desk?.selection ?? 0,
            selectedId: desk?.selected?.id || "",
            resultCount: desk?.cells.length ?? 0,
            suggestedCount: 0,
            showHidden: desk?.hiddenMode || false
        };
    }
    Timer {
        id: closing
        interval: Math.max(1, Preferences.ms(460))
    }
    PanelWindow {
        id: panel
        screen: Quickshell.screens.find(s => s.name === root.monitor) || Quickshell.screens[0]
        visible: root.shown
        color: "transparent"
        anchors {
            top: true
            bottom: true
            left: true
            right: true
        }
        exclusionMode: ExclusionMode.Ignore
        mask: Region {
            width: panel.width
            height: panel.height
            Region {
                intersection: Intersection.Subtract
                y: panel.height - 8
                width: root.reserveCorner ? 8 : 0
                height: root.reserveCorner ? 8 : 0
            }
        }
        WlrLayershell.namespace: "gokko-launchpad"
        WlrLayershell.layer: WlrLayer.Overlay
        WlrLayershell.keyboardFocus: root.openRequested ? WlrKeyboardFocus.Exclusive : WlrKeyboardFocus.None
        Loader {
            id: loader
            anchors.fill: parent
            active: root.shown
            sourceComponent: Desktop {
                output: root.monitor
                opened: root.openRequested
                onDismiss: root.hide()
            }
        }
    }
}
