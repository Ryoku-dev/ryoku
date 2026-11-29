import QtQuick
import Quickshell
import Ryoku.Ui

// An account with no face icon reaches AvatarImage from several surfaces. Reloads
// from candidates/revision/visibility must never hand a missing path to Qt's
// Image, which logs one "Cannot open" warning per probe (#977).
ShellRoot {
    id: root
    property int phase: 0
    property int ticks: 0
    property string emptyHome: "EMPTY_HOME"
    property string filledHome: "FILLED_HOME"

    function fail(msg) { console.error("FAIL: " + msg); Qt.quit(); }

    AvatarImage {
        id: avatar
        userName: "no-such-ryoku-user"
        home: root.emptyHome
        width: 64
        height: 64
    }

    Timer {
        interval: 120
        running: true
        repeat: true
        onTriggered: {
            root.ticks += 1;
            if (root.phase === 0) {
                if (avatar.hasImage) root.fail("fallback rendered an image with no icon files");
                else if (root.ticks > 10) { root.phase = 1; root.ticks = 0; }
            } else if (root.phase === 1) {
                avatar.revision += 1;
                avatar.visible = false;
                avatar.visible = true;
                if (avatar.hasImage) root.fail("reload rendered an image with no icon files");
                else if (root.ticks > 10) {
                    root.phase = 2;
                    root.ticks = 0;
                    avatar.home = root.filledHome;
                }
            } else if (root.phase === 2) {
                if (avatar.hasImage) {
                    console.log("PASS: missing avatars stay silent and a real icon still loads");
                    Qt.quit();
                } else if (root.ticks > 25) {
                    root.fail("a real icon did not load");
                }
            }
        }
    }
}
