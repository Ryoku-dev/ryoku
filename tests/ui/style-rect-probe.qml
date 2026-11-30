import QtQuick
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import Lithic
import shell.barkit as Bar

Scope {
    id: root
    property string design: "lithic"
    property bool failed: false
    function check(ok, message) {
        if (!ok) { failed = true; console.error("STYLE_RECT_FAIL " + message); }
    }
    IpcHandler {
        target: "style-rect-test"
        function style(value: string): void { root.design = value; }
        function quit(): void { Qt.quit(); }
    }
    PanelWindow {
        anchors { top: true; left: true }
        implicitWidth: 900
        implicitHeight: 300
        color: "#242424"
        WlrLayershell.namespace: "style-rect-test"
        Row {
            x: 30; y: 30; spacing: 30
            Bar.StyleRect {
                id: plain
                width: 200; height: 230
                design: root.design
                color: "#cc6655"
                radius: 24
                border.width: 3
                border.color: "#ffffff"
                Text {
                    id: child
                    anchors.centerIn: parent
                    text: root.design
                    color: parent.border.color
                }
            }
            Bar.StyleRect {
                id: gradient
                width: 200; height: 230
                design: root.design
                cut: 24
                topLeftRadius: 0
                bottomRightRadius: 0
                border.width: 3
                border.color: "#ffffff"
                gradient: Gradient {
                    GradientStop { position: 0; color: "#d77a65" }
                    GradientStop { position: 1; color: "#537eb9" }
                }
            }
            Bar.StyleRect {
                width: 200; height: 230
                design: root.design
                color: "transparent"
                cut: 24
                border { width: 3; color: "#ffffff" }
                Bar.StyleRect {
                    anchors.centerIn: parent
                    width: 100; height: 100
                    design: root.design
                    color: plain.color
                    radius: parent.radius
                }
            }
        }
        Bar.StyleRect {
            id: clipped
            x: 740; y: 30
            width: 120; height: 230
            cut: 24
            design: root.design
            clipContent: true
            Rectangle {
                id: overflowing
                x: -30; y: -10
                width: 180; height: 260
                color: "#ddbb55"
            }
        }
    }
    Timer {
        interval: 1000; running: true
        onTriggered: {
            root.check(child.parent === plain, "Children lost their public parent");
            root.check(child.color === plain.border.color, "Grouped border reference failed");
            root.check(gradient.gradient !== null, "Gradient property was lost");
            root.check(plain.radius === 24, "Logical radius changed");
            root.check(overflowing.parent === clipped, "Clipping moved the public children");
            if (!root.failed) console.log("STYLE_RECT_READY");
        }
    }
}
