import QtQuick
import Quickshell
import FakeMpris

// Drives the shipped MprisSelect.qml (copied next to this shell with its MPRIS
// import redirected to the fake module) through a browser track change.
ShellRoot {
    id: root

    MprisSelect { id: sel }

    function player(state, title) {
        return {
            dbusName: "chromium",
            identity: "Chromium",
            playbackState: state === "playing" ? FakeState.playing : FakeState.stopped,
            trackTitle: title,
            trackArtist: "Artist"
        }
    }

    function fail(msg) { console.error("FAIL: " + msg); Qt.quit() }
    function check(ok, msg) { if (!ok) fail(msg); else console.log("PASS: " + msg) }

    property int phase: 0
    property int ticks: 0

    Timer {
        interval: 50
        repeat: true
        running: true
        onTriggered: {
            root.ticks += 1
            switch (root.phase) {
            case 0:
                Mpris.players.values = [root.player("playing", "Song A")]
                root.phase = 1
                root.ticks = 0
                break
            case 1:
                root.check(sel.player !== null && sel.active && sel.player.trackTitle === "Song A",
                           "a playing browser is selected immediately")
                Mpris.players.values = [root.player("stopped", "")]
                root.phase = 2
                root.ticks = 0
                break
            case 2:
                root.check(sel.active && sel.player !== null,
                           "the widget stays active through a stopped/empty-metadata gap")
                Mpris.players.values = [root.player("playing", "Song B")]
                root.phase = 3
                root.ticks = 0
                break
            case 3:
                root.check(sel.active && sel.player.trackTitle === "Song B",
                           "the next track takes over without waiting for the grace")
                Mpris.players.values = []
                root.phase = 4
                root.ticks = 0
                break
            case 4:
                if (root.ticks === 1)
                    root.check(sel.active, "a player is still held just after it disappears")
                if (root.ticks > 42) { root.phase = 5; root.ticks = 0 }
                break
            case 5:
                root.check(!sel.active && sel.player === null,
                           "a player that stays gone is dropped after the grace")
                console.log("PASS: mpris widget no longer collapses on a browser track change")
                Qt.quit()
                break
            }
        }
    }
}
