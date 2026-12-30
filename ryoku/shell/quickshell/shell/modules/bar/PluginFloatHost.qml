pragma ComponentBehavior: Bound

import QtQuick
import QtQuick.Effects
import Quickshell
import Quickshell.Io
import Quickshell.Wayland
import Lithic
import Ryoku.PluginKit
import Ryoku.Ui.Singletons
import shell.services
import "../ask/look"
import "../../components" as Shared

// A pop-out plugin's home when no frame menus are mounted (Orpheus, Kairos and
// most Store styles mount none). `ryoku-shell plugin <id>` then opens it in the
// middle of the focused screen; asking again, Escape or a click outside closes
// it. A style that mounts FrameMenuManager answers the request itself.
Scope {
    id: root

    property string openId: ""
    property string wantId: ""
    property string drawMon: ""
    property var entry: null
    readonly property bool open: root.openId !== ""
    readonly property bool shown: root.open || closing.running
    readonly property var place: root.entry ? (root.entry.placement || {}) : ({})
    readonly property var sObj: root.place.settings || ({})
    readonly property var fp: root.place.framePopout || ({})

    function toggle(id, mon) {
        if (id === "")
            return;
        if (root.openId === id) {
            root.hide();
            return;
        }
        root.wantId = id;
        root.drawMon = (mon && mon.length) ? mon
            : (Wm.focusedOutput || (Quickshell.screens.length > 0 ? Quickshell.screens[0].name : ""));
        discover.running = false;
        discover.running = true;
    }
    function hide() {
        if (!root.open)
            return;
        root.openId = "";
        closing.restart();
    }
    // only an enabled pop-out plugin opens; anything else stays shut
    function pick(all) {
        const id = root.wantId;
        root.wantId = "";
        const found = (all || []).find(p => p && p.id === id
            && p.placement && p.placement.host === "framePopout");
        if (!found)
            return;
        closing.stop();
        root.entry = found;
        root.openId = id;
    }

    Connections {
        target: ShellState
        function onSurfaceRequested(id, mon, ctx) {
            if (ShellState.surfaceHosts === 0 && String(id).indexOf("plugin:") === 0)
                root.toggle(String(id).slice(7), mon);
        }
        function onSurfaceClosed(id, mon) {
            if (id === "" || id === "plugin:" + root.openId)
                root.hide();
        }
    }

    Process {
        id: discover
        command: ["bash", (Quickshell.env("RYOKU_SHELL_DIR")
            ? Quickshell.env("RYOKU_SHELL_DIR") + "/quickshell"
            : (Quickshell.env("XDG_CONFIG_HOME") || Quickshell.env("HOME") + "/.config") + "/quickshell")
            + "/plugins/discover.sh"]
        stdout: StdioCollector {
            onStreamFinished: {
                let all = [];
                try { all = JSON.parse(text || "[]"); } catch (e) { all = []; }
                root.pick(all);
            }
        }
    }

    Timer {
        id: closing
        interval: Look.dur(Look.closeMs) + 60
    }

    // The service outlives a close, as it does under the frame host: a plugin
    // that closes itself and then acts (the emoji picker types after closing)
    // still has its timers.
    property var api: QtObject {
        property var mainInstance: root.service.item
        property var pluginSettings: root.sObj
        property string pluginDir: root.entry ? root.entry.dir : ""
        function saveSettings() {}
    }
    readonly property string versionQuery: root.entry && root.entry.version
        ? "?v=" + encodeURIComponent(root.entry.version) : ""
    property PluginObjectSlot service: PluginObjectSlot {
        source: root.entry ? "file://" + root.entry.dir + "/service/Main.qml" + root.versionQuery : ""
        configure: svc => { svc.pluginApi = root.api; }
    }

    LazyLoader {
        activeAsync: root.shown

        PanelWindow {
            id: win

            property bool ready: false
            readonly property bool up: win.ready && root.open
            readonly property real s: Tokens.uiScaleFor(root.drawMon)
            readonly property real pad: Math.round(16 * win.s)
            readonly property var item: content.item
            // the frame host's sizing: a set size, else the content's own, else 680 x 520
            readonly property real contentW: (Number(root.sObj.width) > 0 ? Number(root.sObj.width)
                : Number(root.fp.width) > 0 ? Number(root.fp.width)
                : win.item && win.item.implicitWidth > 0 ? win.item.implicitWidth / win.s : 680) * win.s
            readonly property real contentH: (Number(root.sObj.height) > 0 ? Number(root.sObj.height)
                : Number(root.fp.height) > 0 ? Number(root.fp.height)
                : win.item && win.item.implicitHeight > 0 ? win.item.implicitHeight / win.s : 520) * win.s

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
            WlrLayershell.namespace: "ryoku-plugin"
            AgentHold { name: "plugin"; held: win.up }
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
                opacity: win.reveal
                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                    onPressed: root.hide()
                }
            }

            // the plugin's own keys go first; an Escape it leaves closes the card
            FocusScope {
                id: keys
                anchors.fill: parent
                Keys.onEscapePressed: root.hide()

                Item {
                    id: card
                    width: Math.round(win.contentW + win.pad * 2)
                    height: Math.round(win.contentH + win.pad * 2)
                    anchors.centerIn: parent
                    opacity: Math.min(1, win.reveal * 1.5)
                    scale: 0.96 + 0.04 * win.reveal

                    MouseArea {
                        anchors.fill: parent
                        acceptedButtons: Qt.LeftButton | Qt.RightButton | Qt.MiddleButton
                        onPressed: event => event.accepted = true
                    }
                    RectangularShadow {
                        anchors.fill: frame
                        offset.y: Math.round((Look.lithic ? 5 : 10) * win.s)
                        blur: Math.round((Look.lithic ? 20 : 36) * win.s)
                        radius: Look.lithic ? 0 : Look.cornerAt(Look.cutFrame, frame.width, frame.height, win.s)
                        color: Look.shadow
                    }
                    Shape {
                        id: frame
                        anchors.fill: parent
                        s: win.s
                        cutSize: Look.cutFrame
                        fill: Look.frame
                        strokeColor: Look.frameStroke
                        strokeWidth: Qt.colorEqual(Look.frameStroke, "transparent") ? 0 : 1
                    }
                    PluginObjectSlot {
                        id: content
                        anchors.fill: parent
                        anchors.margins: win.pad
                        fill: true
                        source: root.entry ? "file://" + root.entry.dir + "/content/Widget.qml" + root.versionQuery : ""
                        configure: c => {
                            c.pluginApi = root.api;
                            c.density = "full";
                            c.s = win.s;
                            c.widthBudget = win.contentW;
                            c.active = Qt.binding(() => win.up);
                        }
                    }
                }
            }
        }
    }
}
