import QtQuick
import QtMultimedia

// Loaded only after verification, so systems without multimedia can still view the print.
VideoOutput {
    id: root
    fillMode: VideoOutput.PreserveAspectFit
    endOfStreamPolicy: VideoOutput.KeepLastFrame
    property alias position: media.position
    property alias duration: media.duration
    property alias muted: sound.muted
    property alias hasAudio: media.hasAudio
    property alias seekable: media.seekable
    property alias playing: media.playing
    readonly property bool ended: media.mediaStatus === MediaPlayer.EndOfMedia
    readonly property bool failed: media.error !== MediaPlayer.NoError || media.mediaStatus === MediaPlayer.InvalidMedia
    readonly property bool ready: media.hasVideo && media.duration > 0

    function start(url) {
        media.source = url;
        media.play();
    }
    function toggle() {
        if (root.ended)
            media.position = 0;
        media.playing ? media.pause() : media.play();
    }
    function stop() {
        media.stop();
    }
    MediaPlayer {
        id: media
        videoOutput: root
        audioOutput: AudioOutput { id: sound; volume: 0.6 }
    }
}
