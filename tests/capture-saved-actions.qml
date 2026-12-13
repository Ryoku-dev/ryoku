import QtQuick
import Quickshell
import shell.services as Shell
import shell.services

// A saved screenshot's notification must carry the file's actions.
//
// The toast is the only place the shot can be opened from, and the saved-file
// path used to send a bare notify-send, so it offered nothing. The probe runs
// Capture's finish for a saved file, checks the three actions, and invokes the
// one named by PROBE_ACTION, so the detached waiter
// (tests/capture-saved-actions.sh, with xdg-open and wl-copy shims) proves the
// click reaches the file.
ShellRoot {
    id: probe

    readonly property string dir: Quickshell.env("PROBE_SHOT_DIR") || "/tmp"
    readonly property string file: dir + "/2026_12_01_12_00_00_screenshot.png"
    readonly property string wanted: Quickshell.env("PROBE_ACTION") || "open"
    readonly property var labels: ["Open", "Show in folder", "Copy path"]

    property var actions: []
    property int waited: 0
    property int tries: 0
    property bool found: false

    function log(message) { console.log("PROBE: " + message) }

    Timer {
        interval: 700
        repeat: true
        running: !probe.found
        onTriggered: {
            probe.waited += 700;
            if (probe.waited > 20000) {
                probe.log("FAIL: the notification never arrived");
                Qt.quit();
                return;
            }
            // The server takes the bus name a moment after load, so a post in
            // the first second can be lost; keep asking until one lands.
            const notification = Shell.Notifs.history.find(entry => entry.summary === "Screenshot saved");
            if (!notification) {
                if (probe.tries < 12) {
                    probe.tries += 1;
                    // The same call a finished file capture makes: the toast the
                    // user sees after Print, Super+Shift+S or the bar popout.
                    Shell.Capture._finishCapture("file", probe.file, probe.file, false, true, "");
                }
                return;
            }
            probe.found = true;
            probe.actions = notification.actions.filter(action => action.identifier !== "default");
            const found = probe.actions.map(action => String(action.text));
            probe.log("actions: " + probe.actions.map(action => action.identifier + "=" + action.text).join(", "));
            probe.log((JSON.stringify(found) === JSON.stringify(probe.labels) ? "PASS" : "FAIL")
                + ": the saved shot offers " + found.join(" / "));
            const action = probe.actions.find(entry => entry.identifier === probe.wanted);
            if (!action) {
                probe.log("FAIL: no " + probe.wanted + " action");
                Qt.quit();
                return;
            }
            action.invoke();
            wait.start();
        }
    }

    Timer {
        id: wait
        interval: 1500
        onTriggered: {
            probe.log("PASS: invoked " + probe.wanted);
            Qt.quit();
        }
    }
}
