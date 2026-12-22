pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Services.Mpris
import Ryoku.Ui
import "lib/mediapick.js" as MediaPick

// the one now-playing pick every surface shares: prefers a sounding player,
// falls back to the first real one. the live wallpaper (mpvpaper) registers
// on MPRIS too; a bare video filename is scenery, not music, so it never
// counts as a player here.
Singleton {
    id: root

    function isWallpaper(p) {
        return /\.(mp4|webm|mkv|gif)$/i.test(p.trackTitle || "");
    }
    // the ryoku live radio (launcher "@"): an mpv whose forced title carries
    // the LIVE prefix. Same signature the launcher matches on - a broadcast
    // gets a tally lamp instead of a seek bar (it has no position to show).
    function isRadio(p) {
        return !!p && String(p.dbusName || "").indexOf(".mpv") !== -1
            && String(p.trackTitle || "").indexOf("LIVE · ") === 0;
    }

    // A name left on the bus by a player that already quit answers no property
    // reads, so its Identity (which MPRIS requires) never arrives: no player.
    function isCandidate(p) {
        return !!p && (p.identity || "").length > 0 && !root.isWallpaper(p);
    }

    property var player: null
    // bus name of the player to come back to once nothing sounds, kept while it restarts.
    // Until one has sounded, a paused Ryotunes comes before a paused browser tab.
    property string preferred: "org.mpris.MediaPlayer2.ryotunes"
    function choose(p) {
        root.preferred = p.dbusName;
        root.player = p;
    }
    // Store parts call this too, so its two arguments stay
    function pick(players, cur) {
        return MediaPick.pick(players.filter(root.isCandidate), cur, root.preferred);
    }
    function repick() {
        var next = root.pick(root.playerSet, root.player);
        if (next && next.isPlaying && !MediaPick.isRemote(next))
            root.preferred = next.dbusName;
        if (next !== root.player)
            root.player = next;
    }

    // The media keys: ryoku-media calls this, so a key acts on the player on screen.
    BusIpcHandler {
        target: "media"
        function control(verb: string): string { return MediaPick.control(root.player, verb); }
    }

    readonly property var playerSet: Mpris.players ? Mpris.players.values : []
    readonly property int candidateCount: root.playerSet.filter(root.isCandidate).length
    onPlayerSetChanged: root.repick()

    Instantiator {
        model: root.playerSet
        delegate: Connections {
            required property var modelData
            target: modelData
            function onIsPlayingChanged() { root.repick(); }
            function onMetadataChanged() { root.repick(); }
            function onIdentityChanged() { root.repick(); }
        }
    }

    Timer {
        interval: 5000
        repeat: true
        running: root.candidateCount > 1
        onTriggered: root.repick()
    }
    Component.onCompleted: root.repick()
    readonly property bool playing: player !== null && player.isPlaying
    readonly property bool present: player !== null && (player.trackTitle || "").length > 0
    readonly property bool radio: player !== null && isRadio(player)
    readonly property string line: {
        if (!player)
            return "";
        var t = player.trackTitle || "";
        var a = Theme.joinArtists(player.trackArtists, player.trackArtist);
        return a.length > 0 ? t + " · " + a : t;
    }

    function toggle() {
        if (player && player.canTogglePlaying)
            player.togglePlaying();
    }
}
