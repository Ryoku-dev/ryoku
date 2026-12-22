// Which player the bar shows and the media keys drive. `players` are the ones
// worth showing, `current` is the one picked now and `preferred` the bus name of
// the local one that sounded last, or that the user chose since.

// KDE Connect lists the phone's players here too. They follow this machine's.
function isRemote(p) {
    return String(p.dbusName || "").indexOf(".MediaPlayer2.kdeconnect") !== -1;
}

function hasTrack(p) {
    return (p.trackTitle || "").length > 0;
}

function localFirst(players) {
    return players.find(p => !isRemote(p)) || players[0] || null;
}

// Sticky: a sounding pick stays, so a second player (a browser tab, a game
// bleep) cannot steal it and reload the cover and lyrics mid-song. With nothing
// sounding, the pick is the preferred one, even if that player restarted since.
function pick(players, current, preferred) {
    var held = players.indexOf(current) !== -1 ? current : null;
    if (held && held.isPlaying && !isRemote(held))
        return held;
    var playing = players.filter(p => p.isPlaying);
    if (playing.length > 0) {
        var next = localFirst(playing);
        return held && held.isPlaying && isRemote(next) ? held : next;
    }
    var loaded = players.filter(hasTrack);
    return loaded.find(p => p.dbusName === preferred)
        || (held && hasTrack(held) ? held : null)
        || localFirst(loaded)
        || held || localFirst(players);
}

// Runs a media key on `player`. Returns "ok", or why nothing happened.
function control(player, verb) {
    if (!player)
        return "none";
    switch (verb) {
    case "play":
        if (!player.canPlay)
            return "unsupported";
        player.play();
        return "ok";
    case "pause":
        if (!player.canPause)
            return "unsupported";
        player.pause();
        return "ok";
    case "play-pause":
        if (!player.canTogglePlaying)
            return "unsupported";
        player.togglePlaying();
        return "ok";
    case "next":
        if (!player.canGoNext)
            return "unsupported";
        player.next();
        return "ok";
    case "previous":
        if (!player.canGoPrevious)
            return "unsupported";
        player.previous();
        return "ok";
    }
    return "unknown";
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { isRemote, pick, control };
