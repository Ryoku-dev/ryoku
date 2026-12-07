import QtQuick
import Ryoku.Ui.Singletons
import "logic.js" as Logic

// How long an approval still waits, in words. It wakes only when the words
// change (once a minute, then every five seconds, then each of the last ten),
// so a waiting approval draws nothing in between.
QtObject {
    id: root

    // unix seconds, as onid sends it
    property real expires: 0
    property bool running: true
    property real now: Date.now()

    readonly property real left: Logic.secondsLeft(root.expires, root.now)
    readonly property var step: Logic.countdown(root.left)
    readonly property bool closing: root.expires > 0 && root.left <= 10
    readonly property string text: root.expires <= 0 ? ""
        : root.step.value <= 0 ? I18n.tr("Expires now")
        : root.step.unit === "min" ? I18n.tr("%1 min left").arg(root.step.value)
        : I18n.tr("%1 s left").arg(root.step.value)

    onExpiresChanged: if (root.running) root.now = Date.now()
    onRunningChanged: if (root.running) root.now = Date.now()

    property Timer wake: Timer {
        // a changed interval restarts the timer, so each reading waits out
        // its own step
        interval: Math.max(50, Math.ceil(root.step.wait))
        repeat: true
        running: root.running && root.expires > 0 && root.left > 0
        onTriggered: root.now = Date.now()
    }
}
