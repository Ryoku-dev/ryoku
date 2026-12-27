import QtQuick
import Quickshell
import "components/updates"

ShellRoot {
    FloatingWindow {
        RunState { id: run; anchors.fill: parent }
    }
    Timer {
        interval: 2500
        running: true
        onTriggered: {
            console.log("PROBE", run.errorMsg, run.phase);
            Qt.quit();
        }
    }
}
