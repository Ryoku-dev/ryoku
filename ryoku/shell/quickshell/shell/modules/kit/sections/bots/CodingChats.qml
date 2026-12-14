import QtQuick
import Quickshell.Io
import Ryoku.Ui.Singletons
import "bots.js" as Bots

// Ryoni's coding chats and which of them are working or waiting. Both answers
// carry the whole workspace, so they are asked for rarely.
Item {
    id: root

    property bool wanted: false
    property var hidden: []
    property var list: []
    property var activity: ({})
    readonly property var chats: Bots.chats(list, activity, hidden)

    Timer {
        interval: 15000
        running: root.wanted
        repeat: true
        triggeredOnStart: true
        onTriggered: if (!reader.running) reader.running = true
    }

    Process {
        id: reader
        command: ["sh", "-c", "for op in omp-chats omp-chat-activity; do printf '{\"op\":\"%s\"}' $op | ryoku-ryoni-engine rpc || exit; echo; done"]
        environment: Spawn.env
        stdout: StdioCollector { id: reading }
        onExited: code => {
            if (code !== 0)
                return;
            const answers = reading.text.trim().split("\n").map(line => JSON.parse(line));
            root.list = answers[0]?.ompChats ?? [];
            root.activity = answers[1]?.ompChatActivity ?? {};
        }
    }
}
