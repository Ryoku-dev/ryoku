import QtQuick
import QtMultimedia
import "ReloadAudio.js" as ReloadAudio

Item {
    id: root

    property string path: ""
    property bool active: true
    property bool audioOwner: false
    property var descriptor
    readonly property bool soundEnabled: active && audioOwner && descriptor?.kind === "video"
        && descriptor.enabled !== false && descriptor.audioEnabled === true
    readonly property bool ready: player.playbackState === MediaPlayer.PlayingState && player.hasVideo
    readonly property bool failed: player.error !== MediaPlayer.NoError || player.mediaStatus === MediaPlayer.InvalidMedia
    readonly property string errorText: player.errorString

    MediaPlayer {
        id: player
        source: root.path === "" ? "" : (root.path.indexOf("://") >= 0 ? root.path : "file://" + root.path)
        loops: MediaPlayer.Infinite
        videoOutput: output
        audioOutput: AudioOutput {
            objectName: "reloadAudio"
            muted: !root.soundEnabled || volume === 0
            volume: ReloadAudio.volumePercent(root.descriptor) / 100
        }
        onSourceChanged: root.active && source.toString() !== "" ? play() : stop()
    }

    onActiveChanged: {
        if (active && path !== "")
            player.play()
        else
            player.stop()
    }

    VideoOutput {
        id: output
        anchors.fill: parent
        fillMode: VideoOutput.PreserveAspectFit
    }
}
