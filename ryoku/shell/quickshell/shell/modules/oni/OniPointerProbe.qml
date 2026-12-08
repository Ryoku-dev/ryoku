import QtQuick
import Quickshell
import Quickshell.Wayland

// Where the pointer is, when the compositor cannot say: one transparent layer
// on every output for at most 250 ms, and the first that the pointer enters
// answers. The layers exist only while it looks.
Scope {
    id: root
    property bool active: false
    signal finished(var screen, real x, real y)

    function start() {
        root.active = true;
        timeout.restart();
    }
    function stop() {
        root.active = false;
        timeout.stop();
    }
    function found(screen, x, y) {
        if (!root.active) return;
        root.stop();
        root.finished(screen, x, y);
    }

    Timer {
        id: timeout
        interval: 250
        onTriggered: {
            root.active = false;
            root.finished(null, 0, 0);
        }
    }
    LazyLoader {
        active: root.active
        Variants {
            model: Quickshell.screens
            delegate: PanelWindow {
                id: surface
                required property var modelData
                screen: modelData
                color: "transparent"
                anchors.top: true
                anchors.bottom: true
                anchors.left: true
                anchors.right: true
                exclusionMode: ExclusionMode.Ignore
                exclusiveZone: 0
                WlrLayershell.layer: WlrLayer.Overlay
                WlrLayershell.namespace: "oni-pointer-probe"
                WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
                MouseArea {
                    anchors.fill: parent
                    hoverEnabled: true
                    acceptedButtons: Qt.NoButton
                    onEntered: root.found(surface.modelData, mouseX, mouseY)
                }
            }
        }
    }
}
