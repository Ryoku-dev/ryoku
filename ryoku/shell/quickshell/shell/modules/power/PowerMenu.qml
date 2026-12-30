pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Quickshell
import Quickshell.Wayland
import Lithic
import Ryoku.Ui.Singletons
import shell.services
import "../ask/look"
import "../../components" as Shared

// Ryoku's own power menu, the built-in for kind `powerMenu`: Lock, Log out,
// Suspend, Reboot and Power off on one small slip over a dimmed desktop. Lock
// and Suspend run at once; the other three ask first through the shell's
// confirmation dialog. It follows the launcher's controller contract, and its
// window exists only while it is open or closing.
Scope {
    id: root

    property string openMon: ""
    property string drawMon: ""
    readonly property bool open: root.openMon !== ""
    AgentHold { name: "power"; held: root.open }
    readonly property bool shown: root.open || closing.running

    readonly property var actions: [
        { id: "lock", glyph: "lock", label: I18n.tr("Lock") },
        { id: "logout", glyph: "logout", label: I18n.tr("Log out") },
        { id: "suspend", glyph: "bedtime", label: I18n.tr("Suspend") },
        { id: "reboot", glyph: "restart_alt", label: I18n.tr("Reboot") },
        { id: "shutdown", glyph: "power_settings_new", label: I18n.tr("Power off") }
    ]
    property int selected: 0

    function focusedMonitor() {
        if (Wm.focusedOutput)
            return Wm.focusedOutput;
        return Quickshell.screens.length > 0 ? Quickshell.screens[0].name : "";
    }
    function show(mon) {
        closing.stop();
        root.selected = 0;
        root.drawMon = (mon && mon.length) ? mon : root.focusedMonitor();
        root.openMon = root.drawMon;
    }
    function hide() {
        if (!root.open)
            return;
        root.openMon = "";
        closing.restart();
    }
    function toggle(mon) {
        if (root.open)
            root.hide();
        else
            root.show(mon);
    }
    function stateDump() {
        return { open: root.open, monitor: root.openMon, selectedIndex: root.selected };
    }

    // The keyboard grab is released on hide, so the action waits a tick for it.
    function run(index) {
        const action = root.actions[index];
        if (!action)
            return;
        const mon = root.drawMon;
        root.hide();
        Qt.callLater(function () {
            if (action.id === "lock" || action.id === "suspend")
                SessionActions.run(action.id);
            else
                ShellState.askSessionAction(action.id, mon);
        });
    }
    function step(d) {
        const n = root.actions.length;
        root.selected = ((root.selected + d) % n + n) % n;
    }

    Timer {
        id: closing
        interval: Look.dur(Look.closeMs) + 60
    }

    LazyLoader {
        activeAsync: root.shown

        PanelWindow {
            id: win

            // born closed, so the first open plays its arrival
            property bool ready: false
            readonly property bool up: win.ready && root.open
            readonly property real s: Tokens.uiScaleFor(root.drawMon)

            screen: {
                const list = Quickshell.screens;
                for (let i = 0; i < list.length; i++)
                    if (list[i] && list[i].name === root.drawMon)
                        return list[i];
                return list.length > 0 ? list[0] : null;
            }
            color: "transparent"
            exclusionMode: ExclusionMode.Ignore
            exclusiveZone: 0
            anchors { top: true; bottom: true; left: true; right: true }
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.namespace: "ryoku-power"
            WlrLayershell.keyboardFocus: win.up ? focusGrab.keyboardFocus : WlrKeyboardFocus.None

            Component.onCompleted: Qt.callLater(function () { win.ready = true; })
            onUpChanged: if (win.up) keys.forceActiveFocus()

            property real reveal: win.up ? 1 : 0
            Behavior on reveal {
                NumberAnimation {
                    duration: Look.dur(win.up ? Look.openMs : Look.closeMs)
                    easing.type: Easing.BezierSpline
                    easing.bezierCurve: win.up ? Look.arrive : Look.leave
                }
            }
            readonly property real shownAmount: Math.max(0, Math.min(1, win.reveal))

            // The click-away area ends at this output; the grab hears a click on another.
            Shared.FocusGrab {
                id: focusGrab
                active: win.up && win.backingWindowVisible
                windows: [win]
                onCleared: root.hide()
            }

            Rectangle {
                anchors.fill: parent
                color: Lithic.alpha(Lithic.scrim, Look.dark ? 0.45 : 0.28)
                opacity: win.shownAmount
                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                    onPressed: root.hide()
                }
            }

            Item {
                id: keys
                anchors.fill: parent
                focus: win.up
                Keys.onPressed: event => {
                    if (event.key === Qt.Key_Escape) {
                        root.hide();
                    } else if (event.key === Qt.Key_Right || event.key === Qt.Key_Down
                            || (event.key === Qt.Key_Tab && !(event.modifiers & Qt.ShiftModifier))) {
                        root.step(1);
                    } else if (event.key === Qt.Key_Left || event.key === Qt.Key_Up || event.key === Qt.Key_Backtab
                            || (event.key === Qt.Key_Tab && (event.modifiers & Qt.ShiftModifier))) {
                        root.step(-1);
                    } else if (event.key === Qt.Key_Return || event.key === Qt.Key_Enter || event.key === Qt.Key_Space) {
                        root.run(root.selected);
                    } else {
                        return;
                    }
                    event.accepted = true;
                }
            }

            Item {
                id: holder
                readonly property real pad: Math.round(18 * win.s)
                width: Math.round(row.implicitWidth + holder.pad * 2)
                height: Math.round(head.implicitHeight + row.implicitHeight + holder.pad * 2 + Math.round(14 * win.s))
                anchors.centerIn: parent
                anchors.verticalCenterOffset: Look.fluent ? Math.round(12 * win.s) * (1 - win.shownAmount) : 0
                opacity: Math.min(1, win.shownAmount * (Look.lithic ? 3 : 1.5))
                scale: Look.material ? 0.9 + 0.1 * win.reveal : Look.adwaita ? 0.97 + 0.03 * win.shownAmount : 1

                // the slip swallows clicks, so only the dim dismisses
                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                    onPressed: event => event.accepted = true
                }

                RectangularShadow {
                    anchors.fill: slip
                    offset.y: Math.round((Look.lithic ? 5 : 10) * win.s)
                    blur: Math.round((Look.lithic ? 20 : 36) * win.s)
                    radius: Look.lithic ? 0 : Look.cornerAt(Look.cutFrame, slip.width, slip.height, win.s)
                    color: Look.shadow
                }

                // Lithic's slip wipes open from the top; the others fade and settle
                Item {
                    id: slip
                    width: holder.width
                    height: Look.lithic ? Math.ceil(holder.height * win.shownAmount) : holder.height
                    clip: Look.lithic && win.shownAmount < 0.999

                    Shape {
                        id: frame
                        width: holder.width
                        height: holder.height
                        s: win.s
                        cutSize: Look.cutFrame
                        fill: Look.frame
                        strokeColor: Look.frameStroke
                        strokeWidth: Qt.colorEqual(Look.frameStroke, "transparent") ? 0 : 1
                    }
                    Shape {
                        anchors.fill: frame
                        anchors.margins: 1
                        visible: Look.fluent
                        s: win.s
                        cutSize: Look.cutFrame
                        strokeColor: Look.frameInner
                        strokeWidth: 1
                    }

                    Micro {
                        id: head
                        x: holder.pad
                        y: holder.pad
                        width: row.implicitWidth
                        s: win.s
                        text: I18n.tr("Session")
                    }

                    Row {
                        id: row
                        x: holder.pad
                        y: head.y + head.implicitHeight + Math.round(14 * win.s)
                        spacing: Math.round(8 * win.s)

                        Repeater {
                            model: root.actions
                            delegate: PowerMenuButton {
                                required property var modelData
                                required property int index
                                s: win.s
                                order: index
                                up: win.up
                                selected: root.selected === index
                                glyph: modelData.glyph
                                label: modelData.label
                                onHovered: root.selected = index
                                onActivated: root.run(index)
                            }
                        }
                    }
                }
            }
        }
    }
}
