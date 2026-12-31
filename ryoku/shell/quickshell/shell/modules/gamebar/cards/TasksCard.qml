pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import Quickshell.Io
import shell.services
import ".."
import Ryoku.Ui.Singletons
import Lithic
import "../look"
import "../../../utils/tasks.js" as Tasks

GameBarCard {
    id: card

    property var rows: []
    property string rawText: ""
    readonly property string user: Quickshell.env("USER") || Quickshell.env("LOGNAME") || ""
    readonly property int maxRows: Math.max(1, Math.min(10, Math.floor((listHost.height - Math.round(22 * card.s)) / Math.round(38 * card.s))))

    title: I18n.tr("Tasks")
    ordinal: "04"
    gloss: "任務"
    resizable: true

    function recompute() {
        if (card.rawText.length > 0)
            card.rows = Tasks.top(card.rawText, card.maxRows, card.user, Date.now());
    }

    onMaxRowsChanged: card.recompute()

    function refresh() {
        if (card.polling && !scan.running)
            scan.running = true;
    }

    Component.onCompleted: card.refresh()

    readonly property bool saverIdle: Perf.saver && card.pinned && !GameBarStore.open
    readonly property bool polling: (!card.host || (card.host.live && !card.host.suppressed))
        && !Presence.dark && !card.saverIdle

    Timer {
        interval: 2000
        repeat: true
        running: card.polling
        onRunningChanged: if (running) card.refresh()
        onTriggered: card.refresh()
    }

    Process {
        id: scan
        command: ["python3", Quickshell.shellPath("modules/gamebar/list_tasks.py")]
        stdout: StdioCollector {
            onStreamFinished: {
                card.rawText = text;
                card.recompute();
            }
        }
    }

    Process {
        id: ender
        onExited: (code, status) => {
            if (code === 0)
                settle.restart();
        }
    }

    Timer {
        id: settle
        interval: 700
        onTriggered: card.refresh()
    }

    Item {
        id: listHost
        anchors.fill: parent
        clip: true

        Item {
            id: headRow
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: parent.top
            height: Math.round(18 * card.s)

            Label {
                anchors.left: parent.left
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("Top processes")
                typeRole: "monoSm"
                font.capitalization: Font.AllUppercase
                font.letterSpacing: 1.0
                inkRole: "fg3"
            }

            Label {
                anchors.right: parent.right
                anchors.rightMargin: Math.round(52 * card.s)
                anchors.verticalCenter: parent.verticalCenter
                text: I18n.tr("CPU") + "    " + I18n.tr("Mem")
                typeRole: "monoSm"
                font.capitalization: Font.AllUppercase
                font.letterSpacing: 1.0
                inkRole: "fg3"
            }
        }

        Column {
            anchors.left: parent.left
            anchors.right: parent.right
            anchors.top: headRow.bottom
            anchors.topMargin: Math.round(4 * card.s)
            spacing: Math.round(4 * card.s)

            Repeater {
                model: card.rows

                delegate: GameBarTaskRow {
                    required property var modelData
                    required property int index
                    width: parent.width
                    rank: index + 1
                    task: modelData
                    protectedName: Tasks.isProtected(modelData.name)
                    onEndRequested: (pid, started) => {
                        if (pid <= 0 || ender.running)
                            return;
                        ender.command = ["python3",
                            Quickshell.shellPath("modules/gamebar/end_process.py"),
                            String(pid), String(started)];
                        ender.running = true;
                    }
                }
            }
        }

        Label {
            visible: card.rows.length === 0
            anchors.centerIn: parent
            text: I18n.tr("Reading processes")
            typeRole: "detail"
            inkRole: "fg3"
        }
    }
}
