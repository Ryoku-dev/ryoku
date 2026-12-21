import QtQuick
import QtMultimedia

// Loaded only by the picker after the local encoder has returned its private MP4.
VideoOutput {
    id: root
    fillMode: VideoOutput.PreserveAspectFit
    property alias player: media
    property bool initialized: false
    readonly property bool ready: initialized && player.seekable && player.hasVideo
    readonly property bool failed: player.error !== MediaPlayer.NoError
    readonly property bool ended: player.mediaStatus === MediaPlayer.EndOfMedia
    property int initialFrame: 0

    function prepare() {
        if (root.initialized)
            return;
        root.seek(root.initialFrame);
        root.initialized = true;
    }

    function seek(ms) {
        player.pause();
        player.position = ms;
    }

    MediaPlayer {
        id: media
        videoOutput: root
        // Qt can report a seekable stream before loading resets its clock.
        // Wait for that reset before restoring the saved frame.
        onMediaStatusChanged: if (mediaStatus === MediaPlayer.LoadedMedia) Qt.callLater(root.prepare)
        audioOutput: AudioOutput {
            volume: 0.5
            muted: !player.playing
        }
    }
}
