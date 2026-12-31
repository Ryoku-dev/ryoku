import QtQuick
import Quickshell
import stage.modules.ii.background.shortcuts

// Loads the real icon layer with two icons and presses where the desktop's
// click catcher would.
ShellRoot {
    FloatingWindow {
        implicitWidth: 800
        implicitHeight: 600
        DesktopShortcutsLayer {
            id: layer
            anchors.fill: parent
            screenName: "T"
        }
    }
    Timer {
        property int tries: 0
        interval: 100
        repeat: true
        running: true
        onTriggered: {
            if (layer.items.length === 0) {
                if (++tries < 80)
                    return;
                console.log("PROBE: FAIL: the icon never appeared");
                return Qt.quit();
            }
            if (!layer.covers(Qt.rect(0, 0, 800, 600)) && ++tries < 80)
                return;
            const id = layer.items[0].id;
            const at = layer.positionAt(layer.items[0].x, layer.items[0].y);
            const on = Qt.point(at.x + 30, at.y + 30);
            layer.selectedIds = [id];
            layer.clickAway(on.x, on.y);
            const kept = layer.selectedIds.length === 1;
            layer.clickAway(780, 580);
            const cleared = layer.selectedIds.length === 0;
            console.log(kept && cleared ? "PROBE: PASS:" : "PROBE: FAIL:",
                "kept on the icon", kept, "cleared on empty desktop", cleared);
            Qt.quit();
        }
    }
}
