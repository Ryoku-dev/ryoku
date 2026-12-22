import QtQuick
import Quickshell
import shell.services

// A new account's dock: with nothing pinned yet it shows one installed app per job.
ShellRoot {
    Timer {
        property int tries: 0
        interval: 200
        running: true
        repeat: true
        onTriggered: {
            const got = JSON.stringify(Dock.starterPins());
            if (got === Quickshell.env("DOCK_STARTER_WANT"))
                console.log("DOCK-STARTER-APPS-PROBE-PASS");
            else if (++tries < 25)
                return;
            else
                console.log("DOCK-STARTER-APPS-PROBE-FAIL got " + got);
            running = false;
            Qt.quit();
        }
    }
}
