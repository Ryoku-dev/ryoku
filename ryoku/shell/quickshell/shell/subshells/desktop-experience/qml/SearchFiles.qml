import QtQuick
import Quickshell
import Quickshell.Io

Item {
    id: root
    required property string query
    property var matches: []
    property string requested: ""
    property string error: ""
    onQueryChanged: {
        search.running = false;
        matches = [];
        error = "";
        delay.stop();
        if (query.length > 1)
            delay.restart();
    }
    Timer {
        id: delay
        interval: 280
        onTriggered: {
            root.requested = root.query;
            search.command = ["find", Quickshell.env("HOME"), "-maxdepth", "6", "-name", ".*", "-prune", "-o", "-iname", "*" + root.query.replace(/[\\*?\[]/g, "\\$&") + "*", "-print0"];
            search.running = true;
        }
    }
    Process {
        id: search
        stdout: SplitParser {
            splitMarker: "\u0000"
            onRead: path => {
                if (root.query !== root.requested || !path)
                    return;
                if (root.matches.length >= 60) {
                    search.running = false;
                    return;
                }
                root.matches = root.matches.concat({
                    id: path,
                    name: path.split("/").pop(),
                    file: path,
                    icon: "text-x-generic"
                });
            }
        }
        onExited: code => {
            if (code && root.matches.length === 0 && root.query === root.requested)
                root.error = "Search unavailable or incomplete";
        }
    }
}
