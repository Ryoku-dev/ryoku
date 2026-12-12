pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell
import Quickshell.Bluetooth
import shell.services
import "../../../modules/notifications" as Notifications

Item {
    id: root
    required property var scene
    property int tab: 0
    readonly property real desiredHeight: 74 + tabs.height + page.height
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
            model: ["Overview", "System", "Clips", "Time", "Notifications", "Apps", "Music", "⚙"]
            delegate: Chip {
                required property int index
                required property string modelData
                text: modelData
                selected: root.tab === index
                implicitHeight: 28
                onClicked: {
                    if (index === 7)
                        root.scene.overlay = "Settings";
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
            sourceComponent: [now, system, clips, timers, notifications][root.tab]
        }
    }
    Component {
        id: now
        Column {
            spacing: 12
            Flow {
                id: cards
                width: parent.width
                spacing: 8
                readonly property bool wide: width >= 650
                readonly property real unit: wide ? (width - 24) / 5 : (width - 8) / 2
                Repeater {
                    model: ["Music", "Weather", "Calendar", "Time"]
                    delegate: WidgetCard {
                        required property int index
                        required property string modelData
                        kind: modelData
                        owner: root.owner + "-overview-"
                        layout: root.scene.layout
                        clock: overviewClock
                        width: cards.wide && index === 0 ? cards.unit * 2 : cards.unit
                        height: 124
                        onOpenPage: name => root.scene.overlay = name
                        onRunGroup: Preferences.launchGroup(layout, root.scene.output)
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
