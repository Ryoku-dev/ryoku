import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons

// The reply a bot is writing right now. The engine streams it many times a
// second; only the latest line is read, a few times a second. An engine that
// cannot stream leaves this empty and the reply arrives whole.
Item {
    id: root

    property string threadId: ""
    property bool live: false
    property var state: ({})
    property string line: ""
    signal finished()

    onLiveChanged: if (!live) state = ({})

    Timer {
        interval: 150
        repeat: true
        running: root.line.length > 0
        onTriggered: {
            const next = JSON.parse(root.line);
            root.line = "";
            if (root.state.busy && !next.busy)
                root.finished();
            else if (next.busy)
                root.state = next;
        }
    }

    Variants {
        model: root.live && root.threadId ? [root.threadId] : []

        Process {
            required property string modelData

            command: ["ryoku-ryoni-engine", "watch-chat", modelData, "bot"]
            environment: Spawn.env
            running: true
            stdout: SplitParser { onRead: data => root.line = data }
        }
    }
}
