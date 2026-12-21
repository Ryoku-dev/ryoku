import QtMultimedia

// Loaded only after a deliberate Play. Missing Qt Multimedia must not
// prevent a still or an interactive card from opening.
MediaPlayer {
    audioOutput: AudioOutput { volume: 0.5 }
    readonly property bool failed: error !== MediaPlayer.NoError
    readonly property bool ended: mediaStatus === MediaPlayer.EndOfMedia
}
