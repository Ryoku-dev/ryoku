import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "../../Singletons"

// Home and the expanded reader use the worn project's own track. Binder
// requests a decoded WAV only for the selected, verified print, on demand.
Plaque {
    id: root
    required property bool activeView
    property bool owner: false
    property var entry: null
    property string cacheRoot: ""
    property bool compact: false
    property bool scenePaused: false
    readonly property bool focused: root.Window.window !== null && root.Window.window.active && root.Window.window.visible
    readonly property var card: root.activeView ? (root.owner ? Badge.live : root.entry) : null
    readonly property var current: root.focused ? root.card : null
    readonly property bool verified: !!root.card && root.card.sceneOriginal === true
        && /^[0-9a-f]{16}$/.test(root.card.id) && /^[0-9a-f]{12}$/.test(root.card.musicRev)

    property int request: 0
    property string ownTrack: ""
    property bool listening: false
    property bool unavailable: false
    readonly property bool mediaMissing: player.status === Loader.Error
    readonly property bool failed: root.unavailable || root.mediaMissing || !!player.item?.failed
    readonly property bool ended: !!player.item?.ended

    visible: root.owner ? root.ownTrack !== "" : root.verified
    enabled: !root.scenePaused && !root.busy
    part: root.compact ? "iconButton" : "button"
    small: true
    width: root.compact ? implicitHeight : implicitWidth
    leftPadding: root.compact ? 0 : sideInset
    rightPadding: leftPadding
    kind: root.listening && !root.failed ? "tonal" : "quiet"
    glyph: root.failed ? "error" : root.ended ? "replay" : root.listening ? "volume_up" : "music_note"
    accessibleName: root.failed ? I18n.tr("Retry music") : root.ended ? I18n.tr("Replay music")
        : root.listening ? I18n.tr("Pause music") : I18n.tr("Play music")
    text: root.compact ? "" : accessibleName
    onClicked: root.toggleAudio()

    function reset() {
        root.request++;
        root.busy = false;
        root.listening = false;
        root.unavailable = false;
        if (player.item)
            player.item.stop();
        player.active = false;
    }
    function sourcePath(ok, out) {
        if (ok) {
            try {
                const path = JSON.parse(out).source;
                if (typeof path === "string" && path.startsWith("/") && !path.startsWith("//"))
                    return path;
            } catch (_) {}
        }
        return "";
    }
    onCardChanged: if (root.owner) root.ownTrack = ""
    onCurrentChanged: {
        root.reset();
        if (!root.current)
            return;
        if (!root.owner || !/^[0-9a-f]{12}$/.test(root.card.id))
            return;
        const ticket = root.request;
        const expected = root.card.dir + "/music.opus";
        Changes.run(["ryoku-hub", "studio", "music", "get", root.card.id], (ok, out) => {
            if (root && root.request === ticket)
                root.ownTrack = root.sourcePath(ok, out) === expected ? expected : "";
        }, { timeout: 10000 });
    }
    function start(path) {
        player.active = true;
        if (!player.item)
            return;
        root.listening = true;
        player.item.source = "file://" + path.split("/").map(encodeURIComponent).join("/");
        player.item.play();
    }
    function toggleAudio() {
        if (!root.visible || !root.enabled || !root.current)
            return;
        if (root.failed)
            root.reset();
        if (player.item) {
            if (root.listening) {
                root.listening = false;
                player.item.pause();
            } else {
                root.listening = true;
                if (root.ended)
                    player.item.position = 0;
                player.item.play();
            }
        } else if (root.owner) {
            root.start(root.ownTrack);
        } else if (root.verified) {
            root.busy = true;
            const ticket = ++root.request;
            const expected = root.cacheRoot + "/ryoku/team/card-audio-" + root.card.id + "-" + root.card.musicRev + ".wav";
            Changes.run(["ryoku-hub", "cards", "music", root.card.id, root.card.musicRev], (ok, out) => {
                if (!root || root.request !== ticket)
                    return;
                root.busy = false;
                const path = root.sourcePath(ok, out);
                if (root.cacheRoot !== "" && path === expected)
                    root.start(path);
                else
                    root.unavailable = true;
            }, { timeout: 15000 });
        }
    }
    onScenePausedChanged: {
        if (root.scenePaused && root.busy)
            root.reset();
        if (root.listening && player.item && !root.failed)
            root.scenePaused ? player.item.pause() : player.item.play();
    }
    onEndedChanged: if (root.ended) root.listening = false
    function replay() {
        if (player.item && !root.failed)
            player.item.position = 0;
    }
    Loader {
        id: player
        active: false
        source: Qt.resolvedUrl("CardMusicPlayer.qml")
    }
}
