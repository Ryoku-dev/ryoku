.pragma library

// Where the band of light is across a card at `time` seconds, or -1 while it rests.
// On screen it crosses slowly, once per slot at an uneven moment, so it never reads as a
// beat; `seed` keeps two cards from sharing one rhythm. A shared moving card is a short
// loop, so it crosses right away instead.
function at(time, seed, looped) {
    if (looped)
        return time < 1.2 ? -0.4 + 1.8 * (time / 1.2) : -1;
    var slot = Math.floor(time / 12);
    var h = Math.sin((slot + seed) * 127.1) * 43758.5453;
    var p = (time - slot * 12 - 1.5 - (h - Math.floor(h)) * 7.5) / 2.6;
    return p >= 0 && p <= 1 ? -0.4 + 1.8 * p : -1;
}
