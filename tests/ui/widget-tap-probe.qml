import QtQuick
import QtTest
import Quickshell
import "modules/desktop" as Desk

// A click on a desktop widget that no control took belongs to the widget; a
// drag, or a click on one of its own controls, does not.
ShellRoot {
    id: probe
    property bool ok: true
    function check(name, passed) {
        console.log((passed ? "ok  " : "FAIL ") + name);
        ok = ok && passed;
    }

    FloatingWindow {
        visible: true
        implicitWidth: 700
        implicitHeight: 500

        Item {
            id: stage
            anchors.fill: parent

            Desk.WidgetSlot {
                id: slot
                widget: "probe"
                anchor: "free"
                freeX: 64
                freeY: 64
                Item {
                    id: face
                    property var taps: []
                    property int presses: 0
                    function tapped(x, y) { taps = taps.concat([[Math.round(x), Math.round(y)]]); }
                    implicitWidth: 200
                    implicitHeight: 120
                    MouseArea { width: 40; height: 40; onClicked: ++face.presses }
                }
            }
        }

        TestEvent { id: events }
        Timer {
            interval: 500
            running: true
            onTriggered: {
                const at = face.mapToItem(stage, 100, 80);
                const button = face.mapToItem(stage, 20, 20);
                const click = (p, which) => events.mouseClick(stage, p.x, p.y, which, Qt.NoModifier, -1);

                click(at, Qt.LeftButton);
                probe.check("a click reaches the widget at its own place", JSON.stringify(face.taps) === "[[100,80]]");
                click(button, Qt.LeftButton);
                probe.check("the widget's own button works", face.presses === 1);
                probe.check("a click on a button is not also a tap", face.taps.length === 1);
                click(at, Qt.RightButton);
                probe.check("a right click is not a tap", face.taps.length === 1);

                events.mousePress(stage, at.x, at.y, Qt.LeftButton, Qt.NoModifier, -1);
                for (let i = 1; i <= 8; i++)
                    events.mouseMove(stage, at.x + i * 12, at.y + i * 8, -1, Qt.LeftButton, Qt.NoModifier);
                events.mouseRelease(stage, at.x + 96, at.y + 64, Qt.LeftButton, Qt.NoModifier, -1);
                probe.check("the drag moved the widget", slot.freeX !== 64 || slot.x !== 64);
                probe.check("a drag is not a tap", face.taps.length === 1);
                if (probe.ok)
                    console.log("WIDGET-TAP-PROBE-PASS");
                Qt.quit();
            }
        }
    }
}
