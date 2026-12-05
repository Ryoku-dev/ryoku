pragma Singleton

import QtQuick
import Quickshell
import Ryoku.Ui

// The Alt+Ctrl hold voice-command session, mirrored from the daemon's
// `oni_voice` topic: whether a command capture is live, its phase, and the
// transcript once the engine finishes. The bottom waveform surface renders it.
Singleton {
    id: root

    property var frame: ({})

    readonly property bool active: frame.active === true
    readonly property string state: String(frame.state || "idle")
    readonly property string text: String(frame.text || "")
    readonly property bool listening: root.active && root.state === "listening"
    readonly property bool final: root.active && root.state === "final"

    BusTopic {
        topic: "oni_voice"
        active: true
        onUpdated: if (data) root.frame = data
    }
}
