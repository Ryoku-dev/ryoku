function preferredPlaybackSink(music, calls, defaultSink, previous) {
    var candidates = music.length ? music : calls;
    if (candidates.indexOf(defaultSink) >= 0)
        return defaultSink;
    if (candidates.indexOf(previous) >= 0)
        return previous;
    return candidates[0] || "";
}

function chooseMusicSink(playbackSink, defaultSink, previousSink, previousDefaultSink, previousKnown) {
    var playback = playbackSink || "";
    var currentDefault = defaultSink || "";
    var previous = previousSink || "";
    var previousDefault = previousDefaultSink || "";

    if (playback) {
        var defaultChanged = currentDefault && previousDefault && currentDefault !== previousDefault;
        var staleDirectLink = playback === previous && previous === previousDefault;
        return defaultChanged && staleDirectLink ? currentDefault : playback;
    }
    if (previousKnown && previous && previous !== previousDefault)
        return previous;
    if (currentDefault)
        return currentDefault;
    return previousKnown ? previous : "";
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { chooseMusicSink, preferredPlaybackSink };
