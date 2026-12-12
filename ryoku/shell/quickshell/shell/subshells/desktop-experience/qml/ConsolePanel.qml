pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Bluetooth
import shell.services
import "Layouts.js" as L
import "../../../modules/notifications" as Notifications

Item {
    id: root
    required property var scene
    property real density: 1
    property int tab: 0
    readonly property real desiredHeight: 26 + tabs.height + page.height
    SystemClock { id: overviewClock; precision: SystemClock.Minutes }
    readonly property var sink: Audio.sink?.audio || null
    readonly property var mic: Audio.source?.audio || null
    readonly property string owner: "desktop-console-" + scene.output
    onTabChanged: {
        Sysinfo.setActive(owner, tab === 1);
        if (tab === 2)
            Clipboard.wake();
    }
    Component.onDestruction: Sysinfo.setActive(owner, false)
    Flow {
        id: tabs
        width: parent.width
        spacing: 5
        Repeater {
            model: ["⌂", "◉", "▤", "◷", "♧", "⌕", "♫", "+", "⚙", "×", "▱"]
            delegate: Chip {
                required property int index
                required property string modelData
                text: modelData
                selected: root.tab === index && index < 5
                implicitHeight: Math.max(22, 24 * root.density)
                implicitWidth: implicitHeight
                width: implicitHeight
                padding: 0
                ToolTip.visible: hovered
                ToolTip.text: ["Home", "System", "Clipboard", "Timer", "Notifications", "Search apps", "Music", "Add widgets", "Settings", "Close", "Pocket"][index]
                onClicked: {
                    if(index===10)root.tab=5;
                    else if (index === 9)
                        root.scene.expanded = false;
                    else if (index === 8)
                        root.scene.overlay = "Notch settings";
                    else if (index === 7)
                        root.scene.overlay = "Island modules";
                    else if (index === 6)
                        root.scene.overlay = "Music";
                    else if (index === 5) {
                        if (root.scene.shellState)
                            root.scene.shellState.launcherOpen = true;
                    } else
                        root.tab = index;
                }
            }
        }
    }
    Flickable {
        anchors {
            top: tabs.bottom
            topMargin: 8
            bottom: parent.bottom
            left: parent.left
            right: parent.right
        }
        clip: true
        contentHeight: page.height
        boundsBehavior: Flickable.StopAtBounds
        Loader {
            id: page
            width: parent.width
            sourceComponent: [now, system, clips, timers, notifications, pocket][root.tab]
        }
    }
    Component {id:pocket; Pocket {scene:root.scene}}
    Component {
        id: now
        Column {
            spacing: 12
            Flow {
                id: cards
                width: parent.width
                spacing: 8
                readonly property bool wide: width >= 650
                readonly property var widgets: L.notchWidgets(root.scene.layout)
                readonly property int units: widgets.reduce((n,k) => n + L.moduleSize(root.scene.layout, "notch", k), 0)
                readonly property real unit: wide ? Math.max(80, Math.min((width - 32) / 6, (width - 8 * (Math.min(6, Math.max(1, units)) - 1)) / Math.min(6, Math.max(1, units)))) : (width - 8) / 2
                Repeater {
                    id: notchCards
                    model: cards.widgets
                    delegate: WidgetCard {
                        id: tile
                        required property int index
                        required property string modelData
                        kind: modelData === "Month" ? "Calendar" : modelData
                        owner: root.owner + "-overview-" + index
                        layout: root.scene.layout
                        clock: overviewClock
                        width: Math.min(cards.width, cards.unit * L.moduleSize(root.scene.layout, "notch", modelData) + 8 * (L.moduleSize(root.scene.layout, "notch", modelData) - 1))
                        height: Math.max(100, cards.unit * 0.93)
                        presentation: modelData === "Month" ? "dots" : kind === "Calendar" ? "agenda" : kind === "Time" ? "analog" : "cover"
                        onOpenPage: name => {
                            if (kind === "System") root.tab = 1;
                            else if (name === "Widgets") root.scene.overlay = "Island modules";
                            else root.scene.overlay = name;
                        }
                        onRunGroup: Preferences.launchGroup(layout, root.scene.output)
                        TapHandler {
                            acceptedButtons:Qt.RightButton
                            onTapped:{
                                const sizes=Object.assign({},root.scene.layout.moduleSizes)
                                sizes["notch:"+tile.modelData]=L.moduleSize(root.scene.layout,"notch",tile.modelData)===1?2:1
                                root.scene.update({moduleSizes:sizes})
                            }
                        }
                        HoverHandler { id: tileHover }
                        ModuleGrip {
                            anchors.top: parent.top
                            anchors.right: parent.right
                            anchors.margins: 4
                            show: tileHover.hovered
                            onDropped: delta => {
                                const point = tile.mapToItem(cards, tile.width / 2 + delta.x, tile.height / 2 + delta.y);
                                let best = tile.index, distance = Infinity;
                                for (let i = 0; i < notchCards.count; i++) {
                                    const item = notchCards.itemAt(i);
                                    if (!item) continue;
                                    const dx = point.x - item.x - item.width / 2;
                                    const dy = point.y - item.y - item.height / 2;
                                    const d = dx * dx + dy * dy;
                                    if (d < distance) { distance = d; best = i; }
                                }
                                root.scene.update({notchWidgets: L.move(cards.widgets, tile.index, best)});
                            }
                        }
                    }
                }
            }

        }
    }
    Component {
        id: notifications
        Column {
            spacing: 8
            LabelText {
                text: "No notifications"
                visible: !Notifs.history.length
            }
            Repeater {
                model: Notifs.history.slice(0, 5)
                delegate: Notifications.NotificationCard {
                    required property var modelData
                    width: parent.width
                    notif: modelData
                    compact: true
                    onActionInvoked: root.scene.expanded = false
                }
            }
        }
    }
    Component {
        id: system
        Column {
            spacing: 9
            LabelText {
                width: parent.width
                text: (Network.activeSsid || Network.kind || Network.connectivity) + (Battery.present ? "    " + Battery.pct + "%  " + Battery.stateLabel : "")
            }
            LabelText {
                width: parent.width
                text: Math.round(Sysinfo.cpu * 100) + "% CPU     " + Math.round(Sysinfo.mem * 100) + "% memory"
            }
            RangeControl {
                width: parent.width
                from: 0
                to: 1
                value: root.sink?.volume || 0
                enabled: !!root.sink
                onMoved: root.sink.volume = value
            }
            Flow {
                width: parent.width
                spacing: 6
                Chip {
                    text: root.sink?.muted ? "Unmute" : "Mute"
                    enabled: !!root.sink
                    onClicked: root.sink.muted = !root.sink.muted
                }
                Chip {
                    text: root.mic?.muted ? "Mic off" : "Mic on"
                    enabled: !!root.mic
                    onClicked: root.mic.muted = !root.mic.muted
                }
                Chip {
                    text: "Bluetooth"
                    enabled: !!Bluetooth.defaultAdapter
                    selected: !!Bluetooth.defaultAdapter?.enabled
                    onClicked: Bluetooth.defaultAdapter.enabled = !selected
                }
            }
            Repeater {
                model: Bluetooth.devices.values.filter(d => d.paired)
                delegate: Chip {
                    required property var modelData
                    text: modelData.name
                    width: parent.width
                    selected: modelData.connected
                    onClicked: if (selected)
                        modelData.disconnect()
                    else
                        modelData.connect()
                }
            }
        }
    }
    Component {
        id: clips
        Column {
            spacing: 5
            LabelText {
                text: "Clipboard is empty"
                visible: !Clipboard.entries.length
            }
            Repeater {
                model: Clipboard.entries.slice(0, 24)
                delegate: Chip {
                    required property var modelData
                    width: parent.width
                    text: modelData.preview || modelData.kind
                    onClicked: {
                        Clipboard.copy(modelData.id);
                        root.scene.expanded = false;
                    }
                }
            }
        }
    }
    Component {
        id: timers
        Column {
            LabelText {text:(Chronometer.breakStage?"Break   ":"Focus   ")+Chronometer.format(Chronometer.focusRemaining*1000)+"     "+Chronometer.sessions+" sessions today"}
            Flow {
                width:parent.width;spacing:6
                Chip{text:Chronometer.focusRunning?"Pause":"Start";onClicked:Chronometer.focusToggle()}
                Chip{text:"Skip";onClicked:Chronometer.skip()}
                Chip{text:"Restart";onClicked:{Chronometer.focusLeft=0;Chronometer.focusRunning=false;Chronometer.focusToggle()}}
                Chip{text:"Stop";onClicked:Chronometer.focusReset()}
            }
            spacing: 12
            LabelText {
                text: Chronometer.remaining
                font.pixelSize: Theme.fontXl
            }
            Chip {
                text: Chronometer.finish ? "Cancel timer" : "Start timer"
                onClicked: Chronometer.toggle()
            }
            LabelText {
                text: Chronometer.elapsed
                font.pixelSize: Theme.fontXl
            }
            Row {
                spacing: 8
                Chip {
                    text: Chronometer.started ? "Stop" : "Start stopwatch"
                    onClicked: Chronometer.watch()
                }
                Chip {
                    text: "Reset"
                    onClicked: {
                        Chronometer.started = 0;
                        Chronometer.saved = 0;
                    }
                }
            }
        }
    }
}
