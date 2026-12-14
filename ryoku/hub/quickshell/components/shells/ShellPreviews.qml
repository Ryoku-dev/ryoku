import QtQuick
import Quickshell.Io
import "media.js" as Media

Item {
    id: root
    property var subshells: []
    readonly property var groups: Media.groups(root.subshells)

    function screenshots(kind, id) { return Media.component(root.groups, kind, id); }
    function parse(text) {
        try { return JSON.parse(text || "{}").items || []; }
        catch (error) { return []; }
    }

    Process {
        command: ["ryostore", "catalog", "--category", "subshells", "--installed"]
        running: true
        stdout: StdioCollector { onStreamFinished: root.subshells = root.parse(this.text) }
    }

}
