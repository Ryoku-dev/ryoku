import QtQuick
import Quickshell
import shell.services
import Ryoku.Ui.Singletons
import "subshells/orpheus/qml" as Orpheus
import "subshells/kairos/qml" as Kairos
import "subshells/kairos/qml/settings" as KairosSettings

// A screen whose bar is off hosts no Scene, so an IPC request aimed at the
// focused screen must land on the first bar-on screen instead of being lost.
// Loads the real shipped Scenes on the two weston outputs.
ShellRoot {
    id: root

    property var orpheus: []
    property var kairos: []

    function fail(msg) { console.log("BAR-DISPLAY-VISIBILITY-PROBE-FAIL: " + msg); Qt.quit(); }

    Component { id: orpheusScene; Orpheus.Scene {} }
    Component { id: kairosScene; Kairos.Scene {} }

    Component.onCompleted: {
        for (let i = 0; i < Quickshell.screens.length; ++i) {
            const s = Quickshell.screens[i];
            root.orpheus.push(orpheusScene.createObject(root, { modelData: s }));
            root.kairos.push(kairosScene.createObject(root, { modelData: s }));
        }
    }

    Timer {
        interval: 500; running: true
        onTriggered: {
            if (Quickshell.screens.length < 2 || root.orpheus.length < 2 || root.kairos.length < 2)
                return root.fail("the probe needs two screens");
            const a = String(Quickshell.screens[0].name);
            const b = String(Quickshell.screens[1].name);

            // bars on: the focused screen takes the request
            Wm._focusedOutput = a;
            Tokens.barVisibility = {};
            if (root.orpheus[0].requestOutput() !== a)
                return root.fail("orpheus did not pick the focused bar-on screen");
            KairosSettings.SettingsState.quickSettingsRequested();
            if (!root.kairos[0].quickOpen || root.kairos[1].quickOpen)
                return root.fail("kairos quick settings did not open on the focused screen only");
            root.kairos[0].toggleQuickSettings();

            // focused screen's bar off: the first bar-on screen takes over
            const off = {};
            off[a] = false;
            Tokens.barVisibility = off;
            if (root.orpheus[1].requestOutput() !== b)
                return root.fail("orpheus dropped the request instead of routing to the bar-on screen");
            KairosSettings.SettingsState.quickSettingsRequested();
            if (root.kairos[0].quickOpen)
                return root.fail("kairos opened quick settings on the bar-off screen");
            if (!root.kairos[1].quickOpen)
                return root.fail("kairos did not open quick settings on the bar-on screen");

            console.log("BAR-DISPLAY-VISIBILITY-PROBE-PASS");
            Qt.quit();
        }
    }
}