pragma ComponentBehavior: Bound
import QtQuick
import Quickshell
import Quickshell.Wayland
import Ryoku.Ui as Ui
import Ryoku.Ui.Singletons
import stage as Stage
import shell.services
import "../../../modules/dock" as DockViews
import "Layouts.js" as L

Item {
    id: root
    property var modelData: null
    readonly property string output: modelData?.name || ""
    readonly property bool primary: Quickshell.screens[0]?.name === output
    readonly property bool focused: Wm.focusedOutput ? Wm.focusedOutput === output : primary
    readonly property var shellState: modelData ? ShellState.forScreen(modelData) : null
    property bool expanded: false
    property string overlay: ""
    property string selectionId: ""
    onOverlayChanged: if (overlay)
        expanded = false
    property var events: []
    property var seen: []
    readonly property string notice: events[0]?.text || ""
    function enqueue(kind, text, priority, level = -1) {
        if (!focused)
            return;
        events = L.queue(events, {
            kind,
            text,
            priority,
            level
        });
        if (events[0].kind === kind)
            timeout.restart();
    }
    Timer {
        id: timeout
        interval: 2600
        onTriggered: {
            root.events = root.events.slice(1);
            if (root.events.length)
                restart();
        }
    }
    Connections {
        target: OsdFeed
        function onVolumeRequested() {
            root.enqueue("volume", OsdFeed.muted ? "Muted" : "Volume   " + Math.round(OsdFeed.volume * 100) + "%", 3, OsdFeed.volume);
        }
        function onBrightnessRequested() {
            root.enqueue("brightness", "Brightness   " + Math.round(OsdFeed.brightness * 100) + "%", 3, OsdFeed.brightness);
        }
        function onMicRequested() {
            root.enqueue("mic", OsdFeed.micMuted ? "Microphone off" : "Microphone   " + Math.round(OsdFeed.micVolume * 100) + "%", 3, OsdFeed.micVolume);
        }
        function onKeyboardRequested() {
            if (KeyboardLayout.variant)
                root.enqueue("keyboard", KeyboardLayout.variant, 2);
        }
        function onHideRequested() {
            root.events = [];
            timeout.stop();
        }
        function onMediaRequested(action) {
            root.enqueue("media", Music.title || action, 1);
        }
    }
    Connections {
        target: Notifs
        function onPopupsChanged() {
            const n = Notifs.popups[0];
            if (n && !root.seen.includes(n.id) && !Notifs.heldByDnd(n))
                root.enqueue("notification", n.summary || n.appName, 2);
            root.seen = Notifs.popups.map(entry => entry.id);
            if (!n)
                root.events = root.events.filter(e => e.kind !== "notification");
        }
    }
    Connections {
        target: Chronometer
        function onExpired() {
            root.enqueue("timer", "Timer finished", 5);
        }
    }
    Connections {
        target: Battery
        function onChargingChanged() {
            if (Battery.present)
                root.enqueue("power", Battery.stateLabel + "   " + Battery.pct + "%", 2);
        }
    }
    Loader {
        active: root.primary
        sourceComponent: Ui.BusIpcHandler {
            target: "desktopExperience"
            function settings(): void {
                root.overlay = "Settings";
            }
            function music(): void {
                root.overlay = "Music";
            }
            function island(): void {
                root.expanded = !root.expanded;
            }
        }
    }
    readonly property string page: overlay
    readonly property var editing: null
    function update(changes) {
        const next = profile.layouts.slice();
        next[profile.index] = Object.assign({}, layout, changes);
        Preferences.setScreen(output, {
            index: profile.index,
            layouts: next
        });
    }
    readonly property var profile: Preferences.screen(output)
    readonly property var layout: profile.layouts[profile.index]
    readonly property string pinNames: layout.widgets.filter(k => !!layout.pins?.[k]).join(",")
    readonly property var pinned: pinNames ? pinNames.split(",") : []
    Loader {
        active: !!root.modelData && root.pinned.length > 0
        sourceComponent: DesktopWidgets {
            scene: root
        }
    }
    readonly property bool ownShelf: Shells.selected("dock") === null
    Loader {
        active: root.ownShelf && !!root.modelData && !!Preferences.get("shelf")
        sourceComponent: Shelf {
            screen: root.modelData
            layout: root.layout
            onOpenMusic: root.overlay = "Music"
            onEditModules: root.overlay = "Dock modules"
            onInspect: uid => {root.selectionId=uid;root.overlay="Dock inspector"}
            onOpenModule: name => root.overlay = name === "Music" ? name : "Dock modules"
        }
        onActiveChanged: if (!active && Dock.menuScreen === root.output)
            Dock.closeMenu()
    }
    Loader {
        active: root.ownShelf && Dock.menuOpen && Dock.menuScreen === root.output
        sourceComponent: DockViews.DockMenuOverlay {
            screen: root.modelData
        }
    }
    Component.onDestruction: {
        if (Dock.menuScreen === output)
            Dock.closeMenu();
        if (primary)
            Chronometer.stop();
    }
    SystemClock {
        id: clock
        precision: SystemClock.Minutes
    }
    PanelWindow {
        id: win
        screen: root.modelData
        color: "transparent"
        anchors {
            top: true
            left: true
            right: true
        }
        implicitHeight: Math.min(screen?.height || 560, 560)
        exclusionMode: ExclusionMode.Normal
        exclusiveZone: 44 + Preferences.get("inset") * 2
        WlrLayershell.namespace: "ryoku-bar"
        WlrLayershell.layer: WlrLayer.Top
        WlrLayershell.keyboardFocus: root.expanded ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
        function publish() {
            if (root.output)
                Stage.GlobalStates.setBarInset(root.output, "desktop-experience", "top", exclusiveZone);
        }
        onExclusiveZoneChanged: publish()
        Component.onCompleted: publish()
        Component.onDestruction: Stage.GlobalStates.setBarInset(root.output, "desktop-experience", "", 0)
        mask: Region {
            item: island
        }
        Plate {
            id: island
            readonly property bool live: !!root.notice || Media.present || !!Chronometer.finish
            readonly property real density: Math.max(0.8, Math.min(win.width / 1440, (win.screen?.height || 900) / 850))
            readonly property real expandedWidth: Math.max(1, Math.min(win.width - 20, 1060 * density, win.width * 0.82))
            width: root.expanded ? expandedWidth : Math.max(1, Math.min(win.width - 20, Preferences.get("island") + (live ? 98 : 0)))
            height: root.expanded ? Math.min(win.height - y - 10, Math.max(120, (controls.item as ConsolePanel)?.desiredHeight || 120)) : 36
            x: 10 + (win.width - width - 20) * Preferences.get("position") / 2
            y: Preferences.get("inset")
            color: "#ff080809"
            cut: 18 * density
            sheen: false
            border.width: 0
            clip: true
            HoverHandler {
                id: islandHover
                blocking: false
                onHoveredChanged: {
                    if (hovered) {
                        leaveDelay.stop();
                        if (!root.overlay && !root.shellState?.launcherOpen)
                            root.expanded = true;
                    } else if (root.expanded)
                        leaveDelay.restart();
                }
            }
            Timer {
                id: leaveDelay
                interval: 100
                onTriggered: if (!islandHover.hovered)
                    root.expanded = false
            }
            Connections {
                target: root
                function onExpandedChanged() {
                    if (root.expanded) {
                        closingContent.stop();
                    } else {
                        leaveDelay.stop();
                        closingContent.restart();
                    }
                }
            }
            Timer {
                id: closingContent
                interval: Math.max(1, Preferences.ms(460) + 20)
            }
            Behavior on width {
                NumberAnimation {
                    duration: Preferences.ms(460)
                    easing.type: Easing.OutCubic
                }
            }
            Behavior on height {
                NumberAnimation {
                    duration: Preferences.ms(460)
                    easing.type: Easing.OutCubic
                }
            }
            Item {
                width: parent.width
                height: 36
                opacity: root.expanded ? 0 : 1
                visible: opacity > 0
                enabled: !root.expanded
                Behavior on opacity {
                    NumberAnimation { duration: Preferences.ms(220); easing.type: Easing.InOutQuad }
                }
                Image {
                    id: art
                    x: 14
                    y: 5
                    source: Music.coverFor(Media.player)
                    width: status === Image.Ready ? 28 : 0
                    height: 28
                    sourceSize: Qt.size(56, 56)
                    asynchronous: true
                    fillMode: Image.PreserveAspectCrop
                }
                LabelText {
                    anchors {
                        left: art.right
                        leftMargin: art.width ? 10 : 4
                        right: time.left
                        rightMargin: 10
                    }
                    height: parent.height
                    text: root.notice || (Chronometer.finish ? Chronometer.remaining : Music.title || Qt.formatDateTime(clock.date, "ddd, d MMM"))
                    color: root.notice ? "#a8c6ff" : "#f5f5f7"
                    font.weight: Font.Medium
                }
                LabelText {
                    id: time
                    anchors {
                        right: parent.right
                        rightMargin: 18
                    }
                    height: parent.height
                    text: Qt.formatDateTime(clock.date, "HH:mm")
                    font.weight: Font.DemiBold
                }
                Rectangle {
                    readonly property real level: root.events[0]?.level ?? -1
                    visible: level >= 0
                    x: 20
                    y: parent.height - 6
                    width: Math.max(0, parent.width - 40)
                    height: 3
                    radius: height / 2
                    color: Theme.surfaceContainerHighest
                    Rectangle {
                        width: parent.width * Math.min(1, Math.max(0, parent.level))
                        height: parent.height
                        color: Theme.primary
                        radius: height / 2
                        Behavior on width {
                            NumberAnimation {
                                duration: Preferences.ms(140)
                                easing.type: Easing.OutCubic
                            }
                        }
                    }
                }
                MouseArea {
                    anchors.fill: parent
                    acceptedButtons: Qt.RightButton
                    onClicked: root.overlay = "Settings"
                }
            }
            Loader {
                id: controls
                anchors {
                    top: parent.top
                    bottom: parent.bottom
                    horizontalCenter: parent.horizontalCenter
                    topMargin: 8
                    bottomMargin: 10
                }
                width: Math.max(1, island.expandedWidth - 20)
                active: root.expanded || closingContent.running
                opacity: root.expanded ? 1 : 0
                enabled: root.expanded
                Behavior on opacity {
                    NumberAnimation { duration: Preferences.ms(250); easing.type: Easing.InOutQuad }
                }
                sourceComponent: ConsolePanel {
                    scene: root
                    density: island.density
                }
            }
        }
    }
    Connections {
        target: root.shellState
        function onLauncherOpenChanged() {
            if (root.shellState?.launcherOpen)
                root.expanded = false;
        }
    }
    Loader {
        active: root.overlay !== ""
        sourceComponent: PanelWindow {
            screen: root.modelData
            color: "transparent"
            exclusionMode: ExclusionMode.Ignore
            anchors {
                top: true
                left: true
                right: true
                bottom: true
            }
            WlrLayershell.layer: WlrLayer.Overlay
            WlrLayershell.keyboardFocus: WlrKeyboardFocus.Exclusive
            Shortcut {
                sequence: "Escape"
                onActivated: root.overlay = ""
            }
            Loader {
                anchors.fill: parent
                sourceComponent: root.overlay === "Music" ? record : settings
                Component {
                    id: record
                    Player {
                        owner: "desktop-island-" + root.output
                        onClose: root.overlay = ""
                    }
                }
                Component {
                    id: settings
                    Editor {
                        desk: root
                        onClose: root.overlay = ""
                    }
                }
            }
        }
    }
}
