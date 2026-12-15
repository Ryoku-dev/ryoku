pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Wayland
import Lithic as L
import Ryoku.Ui
import Ryoku.Ui.Singletons

// Voice Control's "show numbers" and "show grid". `ryoku agent voice` sends
// the marks in output-local logical pixels; each is drawn as a keycap, on the
// control or in the middle of its grid cell. The window takes no input, so the
// pointer and keyboard still reach the app underneath.
Scope {
    id: root

    property var marks: null

    BusIpcHandler {
        target: "voicemarks"
        function show(json: string): void { root.marks = JSON.parse(json); }
        function hide(): void { root.marks = null; }
    }

    LazyLoader {
        active: root.marks !== null
        PanelWindow {
            id: win

            readonly property real s: Tokens.uiScaleFor(screen ? screen.name : "")
            readonly property bool grid: root.marks?.grid ?? false

            screen: Quickshell.screens.find(scr => scr.name === root.marks?.output) || Quickshell.screens[0]
            color: "transparent"
            anchors { top: true; bottom: true; left: true; right: true }
            exclusionMode: ExclusionMode.Ignore
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-voice-marks"
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.None
            mask: Region {}

            Repeater {
                model: root.marks?.marks ?? []
                delegate: Item {
                    id: mark
                    required property var modelData
                    x: modelData.x
                    y: modelData.y
                    width: modelData.w
                    height: modelData.h

                    Rectangle {
                        visible: win.grid
                        anchors.fill: parent
                        color: "transparent"
                        border.width: 1
                        border.color: L.Lithic.paint("keyStroke")
                    }
                    // a control's number sits at its start, a cell's in its middle
                    L.CutRect {
                        x: win.grid ? (mark.width - width) / 2 : Math.max(0, Math.min(2, mark.width - width))
                        y: (mark.height - height) / 2
                        width: Math.max(height, capLabel.implicitWidth + L.LithicTokens.space.s2 * 2)
                        height: capLabel.implicitHeight + L.LithicTokens.space.s1 * 2
                        scale: win.s
                        part: "key"
                        fill: L.Lithic.paint("key")
                        strokeColor: L.Lithic.paint("keyStroke")
                        strokeWidth: 1

                        L.Label {
                            id: capLabel
                            anchors.centerIn: parent
                            text: mark.modelData.n
                            typeRole: "label"
                            inkRole: "fg"
                        }
                    }
                }
            }
        }
    }
}
