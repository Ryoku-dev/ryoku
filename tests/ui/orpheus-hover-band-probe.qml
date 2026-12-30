import QtQuick
import QtTest
import Quickshell
import "subshells/orpheus/qml/kit" as K

// The auto-hide hover band, cut from the real Scene.qml, runs over real
// kit/Press slots in the real strip shape: islands when shown, the top pixels
// when hidden, and nothing over the bar's own mouse areas. The scene text is
// injected below; stubs keep its names alive.
ShellRoot {
    id: probe
    property bool ok: true
    function check(name, passed) {
        console.log((passed ? "ok  " : "FAIL ") + name);
        ok = ok && passed;
    }

    FloatingWindow {
        id: window
        visible: true
        implicitWidth: 900
        implicitHeight: 300

        readonly property real barH: K.Style.barH
        function move(x, y) {
            events.mouseMove(rest, x, y, Qt.NoButton, Qt.NoModifier, -1);
        }
        function hovered() {
            return window.slots().filter(s => s.press.hovered)
                .map(s => s.modelData).join(",");
        }

        Item {
            id: scene
            anchors.fill: parent
            property bool autoHidden: false
            property QtObject prefs: QtObject { property string autoHide: "smart" }
            property QtObject recordBubble: QtObject {
                property real x: 0
                property real w: 0
            }
        }
        QtObject {
            id: win
            property bool full: false
            property var rows: ["Workspace 1", "Workspace 2", "Workspace 3"]
        }
        QtObject { id: leftGeom; property real x: 20; property real width: 260 }
        QtObject { id: voiceGeom; property real x: 380; property real width: 140 }
        QtObject { id: rightGeom; property real x: 700; property real width: 180 }

        Item {
            id: frameLayer
            anchors.fill: parent
            readonly property Item rest: rest

            Item {
                id: rest
                anchors.fill: parent
                //@BAND_BOUND@

                Item {
                    id: rail
                    z: 1
                    anchors.fill: parent

                    Item {
                        id: strip
                        x: leftGeom.x
                        y: 4
                        width: leftGeom.width
                        height: K.Style.barH

                        Repeater {
                            model: win.rows
                            Item {
                                required property string modelData
                                required property int index
                                x: 4 + index * 78
                                width: 70
                                height: K.Style.barH - 12
                                property Item press
                                K.Press {
                                    Component.onCompleted: parent.press = this
                                    onClicked: win.rows
                                        = win.rows.filter(r => r !== modelData)
                                }
                            }
                        }
                    }
                }

                //@BAND_BLOCK@
            }
        }

        function slots() {
            const out = [];
            for (const cell of strip.children)
                if (cell && cell.press && typeof cell.press.hovered === "boolean")
                    out.push(cell);
            out.sort((a, b) => a.x - b.x);
            return out;
        }

        TestEvent { id: events }
        // one step per event-loop turn; the moves land with the delivery
        Timer {
            interval: 60
            repeat: true
            running: true
            property int step: 0
            readonly property var steps: [
                function () { window.move(500, 250); },
                function () {
                    scene.autoHidden = true;
                    window.move(100, 2);
                    probe.check("hidden: true on the top pixels", rest.bandHovered);
                },
                function () {
                    window.move(100, 20);
                    probe.check("hidden: false below the top pixels", !rest.bandHovered);
                },
                function () {
                    scene.autoHidden = false;
                    window.move(59, 18);
                    probe.check("shown: true over an island", rest.bandHovered);
                    probe.check("no item lies over the bar's mouse areas: the slot "
                        + "under the band is hovered", window.hovered() === "Workspace 1");
                },
                function () {
                    window.move(330, 18);
                    probe.check("shown: false between islands", !rest.bandHovered);
                },
                function () {
                    window.move(59, window.barH + 10);
                    probe.check("shown: false below the bar", !rest.bandHovered);
                },
                // the issue's steps: a click on the second slot drops the first
                // row, the strip shrinks under the pointer, and the pointer
                // then leaves; nothing may stay hovered behind it
                function () {
                    window.move(137, 18);
                    probe.check("the pointer sits on the slot it clicks",
                        window.hovered() === "Workspace 2");
                },
                function () {
                    events.mousePress(rest, 137, 18, Qt.LeftButton, Qt.NoModifier, -1);
                    events.mouseRelease(rest, 137, 18, Qt.LeftButton, Qt.NoModifier, -1);
                },
                function () {
                    probe.check("the click removed a row", win.rows.length === 2);
                    window.move(500, 250);
                },
                function () {
                    probe.check("no slot keeps the hover after the pointer left",
                        window.hovered() === "");
                    window.move(31, 18);
                },
                function () {
                    probe.check("the next visit hovers the surviving slot alone",
                        window.hovered() === "Workspace 1");
                    window.move(500, 250);
                },
                // full span: the whole bar width is the band
                function () {
                    win.full = true;
                    window.move(500, 18);
                    probe.check("full: true over the middle of the bar", rest.bandHovered);
                },
                function () {
                    window.move(500, 250);
                    probe.check("false after the pointer left", !rest.bandHovered);
                },
                // auto-hide off: no band, hover untouched
                function () {
                    win.full = false;
                    scene.prefs.autoHide = "off";
                    window.move(59, 18);
                    probe.check("off: no band", !rest.bandHovered);
                    probe.check("off: the slot is hovered", window.hovered() === "Workspace 1");
                },
                function () {
                    window.move(500, 250);
                    console.log(probe.ok ? "ORPHEUS-HOVER-BAND-PROBE-PASS"
                        : "ORPHEUS-HOVER-BAND-PROBE-FAILED");
                    Qt.quit();
                }
            ]
            onTriggered: {
                if (step >= steps.length) {
                    stop();
                    return;
                }
                steps[step++]();
            }
        }
    }
}
