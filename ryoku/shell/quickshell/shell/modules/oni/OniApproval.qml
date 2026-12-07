pragma ComponentBehavior: Bound

import QtQuick
import Quickshell
import "approval/state"

// The pop-up for an approval onid is waiting on, for the moments the
// Alt+Space bar is not showing it. This is only its switch: the window
// (approval/ApprovalWindow.qml) is built and mapped when the first approval
// waits, and dropped again once its exit has finished, so with nothing
// pending no surface, item or timer of it exists.
Scope {
    id: host

    readonly property bool wanted: Approvals.waiting.length > 0
    property bool up: false

    // Built for the first approval; dropped once none waits and the card has
    // finished leaving.
    function sync() {
        if (host.wanted)
            host.up = true;
        else if (loader.item === null || !loader.item.lingering)
            host.up = false;
    }
    onWantedChanged: host.sync()
    Component.onCompleted: host.sync()

    Connections {
        target: loader.item
        // after the signal has returned, since the answer may drop its sender
        function onLingeringChanged() {
            Qt.callLater(host.sync);
        }
    }

    LazyLoader {
        id: loader
        active: host.up
        source: Qt.resolvedUrl("approval/ApprovalWindow.qml")
    }
}
