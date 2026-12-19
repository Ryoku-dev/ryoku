import QtQuick
import Quickshell
import "menu"

// Desktop right-click "Add app" (#1164): the menu closes, then its dialog
// opens. The surface is mapped only while `showing` is true, and an unmapped
// layer surface loses its window, so `showing` must not dip in between.
ShellRoot {
    id: root

    property bool armed: false
    property bool dipped: false

    function fail(msg) { console.log("DESKTOP-MENU-DIALOG-PROBE-FAIL: " + msg); Qt.quit(); }

    Component { id: body; Item { implicitHeight: 40 } }

    FloatingWindow {
        id: win
        implicitWidth: 600
        implicitHeight: 500
        visible: true

        DesktopPopupMenu {
            id: menu
            onShowingChanged: if (root.armed && !menu.showing) root.dipped = true
        }
    }

    Timer {
        id: step
        property int phase: 0
        property int ticks: 0
        interval: 100; running: true; repeat: true
        onTriggered: {
            ticks += 1;
            if (phase === 0) {
                menu.openAt([{ label: "Add app", dialog: { title: "Add app", body: body } }], 10, 10);
                phase = 1; ticks = 0;
            } else if (phase === 1) {
                if (menu.showing && !menu._opening) {
                    root.armed = true;
                    menu._activate(0, false);
                    phase = 2; ticks = 0;
                } else if (ticks > 30) {
                    root.fail("the menu never opened");
                }
            } else if (phase === 2 && ticks > 15) {
                if (root.dipped)
                    return root.fail("showing dipped between the menu closing and the dialog opening");
                if (!menu.showing)
                    return root.fail("nothing is showing after the hand-off");
                if (menu._handoff)
                    return root.fail("the hand-off never finished, so the dialog did not open");
                console.log("DESKTOP-MENU-DIALOG-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
