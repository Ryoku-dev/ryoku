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
    readonly property bool primary: Quickshell.screens[0]?.name===output
    readonly property bool focused: Wm.focusedOutput ? Wm.focusedOutput===output : primary
    readonly property var state: modelData ? ShellState.forScreen(modelData) : null
    property bool expanded:false
    property string overlay:""
    property var events:[]
    property var seen:null
    readonly property string notice:events[0]?.text || ""
    function enqueue(kind,text,priority) {
        if (!focused) return
        events=L.queue(events,{kind,text,priority})
        if (events[0].kind===kind) timeout.restart()
    }
    Timer {
        id:timeout
        interval:2600
        onTriggered: { root.events=root.events.slice(1); if(root.events.length) restart() }
    }
    Connections {
        target:OsdFeed
        function onVolumeRequested() { root.enqueue("volume",OsdFeed.muted ? "Muted" : "Volume   "+Math.round(OsdFeed.volume*100)+"%",3) }
        function onBrightnessRequested() { root.enqueue("brightness","Brightness   "+Math.round(OsdFeed.brightness*100)+"%",3) }
        function onMicRequested() { root.enqueue("mic",OsdFeed.micMuted ? "Microphone off" : "Microphone   "+Math.round(OsdFeed.micVolume*100)+"%",3) }
        function onHideRequested() { root.events=[]; timeout.stop() }
        function onMediaRequested(action) { root.enqueue("media",Music.title || action,1) }
    }
    Connections {
        target:Notifs
        function onPopupsChanged() {
            const n=Notifs.popups[0]
            if (n && n!==root.seen && !Notifs.dnd) root.enqueue("notification",n.summary || n.appName,2)
            root.seen=n || null
        }
    }
    Connections {
        target:Chronometer
        function onExpired() {root.enqueue("timer","Timer finished",5)}
    }
    Connections {
        target:Battery
        function onChargingChanged() {if (Battery.present) root.enqueue("power",Battery.stateLabel+"   "+Battery.pct+"%",2)}
    }
    Loader {
        active:root.primary
        sourceComponent: Ui.BusIpcHandler {
            target:"desktopExperience"
            function settings():void {root.overlay="Settings"}
            function music():void {root.overlay="Music"}
            function island():void {root.expanded=!root.expanded}
        }
    }
    readonly property bool ownShelf: Shells.selected("dock") === null
    Loader {
        active:root.ownShelf && !!root.modelData && !!Preferences.get("shelf")
        sourceComponent:Shelf { screen:root.modelData }
        onActiveChanged:if (!active && Dock.menuScreen===root.output) Dock.closeMenu()
    }
    Loader {
        active:root.ownShelf && Dock.menuOpen && Dock.menuScreen===root.output
        sourceComponent:DockViews.DockMenuOverlay { screen:root.modelData }
    }
    Component.onDestruction: {
        if (Dock.menuScreen===output) Dock.closeMenu()
        if (primary) Chronometer.stop()
    }
    SystemClock {id:clock;precision:SystemClock.Minutes}
    PanelWindow {
        id:win
        screen:root.modelData
        color:"transparent"
        anchors { top:true; left:true; right:true }
        implicitHeight:Math.min(screen?.height || 560,560)
        exclusionMode:ExclusionMode.Normal
        exclusiveZone:44+Preferences.get("inset")*2
        WlrLayershell.namespace:"ryoku-bar"
        WlrLayershell.layer:WlrLayer.Top
        WlrLayershell.keyboardFocus:root.expanded ? WlrKeyboardFocus.OnDemand : WlrKeyboardFocus.None
        function publish() {if (root.output) Stage.GlobalStates.setBarInset(root.output,"desktop-experience","top",exclusiveZone)}
        onExclusiveZoneChanged: publish()
        Component.onCompleted:publish()
        Component.onDestruction:Stage.GlobalStates.setBarInset(root.output,"desktop-experience","",0)
        mask:Region {item:island}
        Plate {
            id:island
            readonly property bool live:!!root.notice || Media.present || !!Chronometer.finish
            width: Math.max(1,Math.min(win.width-20,root.expanded ? 456 : Preferences.get("island")+(live ? 98 : 0)))
            height: root.expanded ? Math.min(win.height-y-10,Math.max(186,controls.item?.desiredHeight || 186)) : 44
            x: 10+(win.width-width-20)*Preferences.get("position")/2
            y:Preferences.get("inset")
            color:Qt.alpha(Theme.surfaceContainerLowest,Math.max(0.86,Preferences.get("opacity")/100))
            clip:true
            Behavior on width { NumberAnimation { duration:Preferences.ms(410); easing.type:Easing.OutBack; easing.overshoot:0.65 } }
            Behavior on height { NumberAnimation { duration:Preferences.ms(370); easing.type:Easing.OutCubic } }
            Item {
                width:parent.width
                height:44
                Image {
                    id:art
                    x:14; y:8
                    source:Music.coverFor(Media.player)
                    width:status===Image.Ready ? 28 : 0
                    height:28
                    sourceSize:Qt.size(56,56)
                    asynchronous:true
                    fillMode:Image.PreserveAspectCrop
                }
                LabelText {
                    anchors {left:art.right;leftMargin:art.width ? 10 : 4;right:time.left;rightMargin:10}
                    height:parent.height
                    text:root.notice || (Chronometer.finish ? Chronometer.remaining : Music.title || Qt.formatDateTime(clock.date,"ddd, d MMM"))
                    color:root.notice ? Theme.primary : Theme.onSurface
                    font.weight:Font.Medium
                }
                LabelText {
                    id:time
                    anchors {right:parent.right;rightMargin:18}
                    height:parent.height
                    text:Qt.formatDateTime(clock.date,"HH:mm")
                    font.weight:Font.DemiBold
                }
                MouseArea {
                    anchors.fill:parent
                    acceptedButtons:Qt.LeftButton | Qt.RightButton
                    onClicked: mouse => {
                        if (mouse.button===Qt.RightButton) root.overlay="Settings"
                        else root.expanded=!root.expanded
                    }
                }
            }
            Loader {
                id:controls
                anchors {fill:parent;topMargin:48;leftMargin:16;rightMargin:16;bottomMargin:14}
                active:root.expanded
                sourceComponent: ConsolePanel { scene:root }
            }
        }
    }
    Connections {
        target:root.state
        function onLauncherOpenChanged() {if (root.state?.launcherOpen) root.expanded=false}
    }
    Loader {
        active:root.overlay!==""
        sourceComponent: PanelWindow {
            screen:root.modelData
            color:"transparent"
            exclusionMode:ExclusionMode.Ignore
            anchors {top:true;left:true;right:true;bottom:true}
            WlrLayershell.layer:WlrLayer.Overlay
            WlrLayershell.keyboardFocus:WlrKeyboardFocus.Exclusive
            Shortcut { sequence:"Escape"; onActivated:root.overlay="" }
            Loader {
                anchors.fill: parent
                sourceComponent: root.overlay==="Music" ? record : settings
                Component {id:record; Player { onClose:root.overlay="" } }
                Component {id:settings; Editor {desk:({page:"Settings",layout:{},editing:null});onClose:root.overlay=""} }
            }
        }
    }
}
