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

// One sound card names all its ports "<card> <port>". When a list holds several
// of them the port goes first, or the names all look the same once cut off.
function portFirst(name, port, sharesCard) {
    if (!sharesCard || !port || !name.endsWith(" " + port))
        return name;
    return port + " · " + name.slice(0, -port.length - 1);
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { chooseMusicSink, portFirst };
