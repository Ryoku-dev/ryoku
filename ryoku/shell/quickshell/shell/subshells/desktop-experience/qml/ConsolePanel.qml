pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Controls
import Quickshell.Bluetooth
import shell.services
import "../../../modules/notifications" as Notifications

Item {
    id: root
    required property var scene
    property int tab: 0
    readonly property real desiredHeight: 78 + tabs.height + page.height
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
            model: ["Now", "System", "Clips", "Time", "⚙"]
            delegate: Chip {
                required property int index
                required property string modelData
                text: modelData
                selected: root.tab === index
                onClicked: if (index === 4)
                    root.scene.overlay = "Settings"
                else
                    root.tab = index
            }
        }
    }
    Flickable {
        anchors {
            top: tabs.bottom
            topMargin: 12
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
            sourceComponent: [now, system, clips, timers][root.tab]
        }
    }
    Component {
        id: now
        Column {
            spacing: 10
            LabelText {
                width: parent.width
                text: Music.title || "No active player"
                font.pixelSize: Theme.fontLg
            }
            LabelText {
                width: parent.width
                text: Music.artist
                visible: !!text
            }
            Flow {
                width: parent.width
                spacing: 6
                Chip {
                    text: "‹"
                    enabled: !!Media.player?.canGoPrevious
                    onClicked: Media.player.previous()
                }
                Chip {
                    text: Media.playing ? "Pause" : "Play"
                    enabled: !!Media.player
                    onClicked: Media.toggle()
                }
                Chip {
                    text: "›"
                    enabled: !!Media.player?.canGoNext
                    onClicked: Media.player.next()
                }
                Chip {
                    text: "Player"
                    onClicked: root.scene.overlay = "Music"
                }
                Chip {
                    text: "Apps"
                    onClicked: if (root.scene.shellState)
                        root.scene.shellState.launcherOpen = true
                }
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
