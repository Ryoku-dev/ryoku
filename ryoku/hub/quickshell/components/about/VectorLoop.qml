pragma ComponentBehavior: Bound

import QtQuick
import Quickshell.Io
import "../../studio/editor" as Editor

// Play app-owned contours at the display refresh rate. The accompanying
// atlas still works on a reader missing the optional template. A sender
// can select one of two local drawings but cannot supply a path or script.
Item {
    id: root
    required property string kind
    property bool playing: false
    property int loopMs: 4000
    property real phase: 0
    readonly property bool ready: !!doc.data && plate.captureReady

    FileView {
        id: source
        path: root.kind === "puppet" ? Qt.resolvedUrl("../../studio/templates/puppet.json")
            : root.kind === "morph" ? Qt.resolvedUrl("../../studio/templates/morph.json") : ""
        blockLoading: true
        printErrors: false
    }
    QtObject {
        id: doc
        readonly property var data: {
            try {
                return JSON.parse(source.text());
            } catch (error) {
                return null;
            }
        }
    }
    NumberAnimation on phase {
        running: root.ready && root.visible
        paused: running && !root.playing
        from: 0
        to: 1
        duration: Math.max(1, root.loopMs)
        loops: Animation.Infinite
    }
    Editor.PlaneView {
        id: plate
        project: doc
        name: "background"
        transformOrigin: Item.TopLeft
        scale: root.width / width
        playing: root.playing
        time: root.phase * loop
    }
}
