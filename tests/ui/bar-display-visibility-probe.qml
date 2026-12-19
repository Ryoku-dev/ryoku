import QtQuick
import Quickshell
import Ryoku.Ui.Singletons
import shell.services
import "frame"

// Ryoku Settings > Bar > "Show the bar on" must reach every bar style. The
// Frame hosts the active style once per screen, so it is where the per-display
// toggle has to apply. A primary-hosted style filters screens itself and must
// keep its host on the primary screen even when that screen's bar is off.
ShellRoot {
    id: root

    function fail(msg) { console.log("BAR-DISPLAY-VISIBILITY-PROBE-FAIL: " + msg); Qt.quit(); }
    function scenesOn(name) { return Shells.scenes.filter(s => s === name).length; }

    Frame { id: dp1; modelData: ShellState.screens[0] }
    Frame { id: dp2; modelData: ShellState.screens[1] }

    Timer {
        interval: 200; running: true
        onTriggered: {
            // a style hosted on each screen, with DP-2's bar off
            if (!dp1.shouldHost || root.scenesOn("DP-1") !== 1)
                return root.fail("each-hosted style missing on DP-1, where its bar is on");
            if (dp2.shouldHost || root.scenesOn("DP-2") !== 0)
                return root.fail("each-hosted style drawn on DP-2, where its bar is off");

            // turning DP-2 back on brings its bar back without a restart
            Tokens.barVisibility = {};
            if (!dp2.shouldHost || root.scenesOn("DP-2") !== 1)
                return root.fail("DP-2 bar did not come back when turned on");

            // a primary-hosted style keeps its host on the primary even when off
            Tokens.barVisibility = { "DP-1": false };
            Shells.primaryHosted = true;
            if (!dp1.shouldHost)
                return root.fail("primary-hosted style lost its host on the primary screen");
            if (dp2.shouldHost)
                return root.fail("primary-hosted style hosted on a second screen");

            console.log("BAR-DISPLAY-VISIBILITY-PROBE-PASS");
            Qt.quit();
        }
    }
}
