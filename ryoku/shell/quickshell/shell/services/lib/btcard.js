// The Bluetooth audio source of truth: a bluez sink node carries its codec and
// profile in its own Pipewire properties, so the audio surfaces read the node
// instead of parsing `pactl list cards`. Only the profile write still needs the
// card's profile list, which is read on demand when the chip is pressed.

var ADDRESS = /^([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}$/;

function codecOf(props) {
    return String((props && props["api.bluez5.codec"]) || "").toUpperCase();
}

function profileOf(props) {
    return String((props && props["api.bluez5.profile"]) || "").toLowerCase();
}

// bluez_card.<MAC with underscores>; "" when the address is not a MAC.
function cardFor(address) {
    var a = String(address || "").trim();
    if (!ADDRESS.test(a))
        return "";
    return "bluez_card." + a.toUpperCase().replace(/[:-]/g, "_");
}

function isHeadsetProfile(profile) {
    var p = String(profile || "").toLowerCase();
    return p.indexOf("headset") >= 0 || p.indexOf("hfp") >= 0 || p.indexOf("hsp") >= 0;
}

// The `Profiles:` map of one card from `pactl list cards`, as
// { "a2dp-sink": "yes" | "no" | "unknown", ... }. A card that is absent reads
// as {}. `unknown` is a real state (the card cannot tell yet) and is kept so
// the selector can still use a profile the card does not mark usable.
function profilesOf(text, card) {
    var map = {};
    var lines = String(text || "").split("\n");
    var inCard = false;
    var inProfiles = false;
    for (var i = 0; i < lines.length; i++) {
        var line = lines[i];
        if (/^Card #\d+/.test(line)) {
            inCard = false;
            inProfiles = false;
            continue;
        }
        var nm = /^\tName:\s*(\S+)/.exec(line);
        if (nm) {
            inCard = !card || nm[1] === card;
            inProfiles = false;
            continue;
        }
        if (!inCard)
            continue;
        if (/^\tProfiles:\s*$/.test(line)) {
            inProfiles = true;
            continue;
        }
        if (!inProfiles)
            continue;
        if (!/^\t\t/.test(line)) {
            inProfiles = false;
            continue;
        }
        var p = /^\t\t([A-Za-z0-9._-]+):.*\bavailable:\s*(yes|no|unknown)/.exec(line);
        if (p)
            map[p[1]] = p[2];
    }
    return map;
}

// The profile name to switch to for "a2dp" or "headset": a usable entry, the
// plain name first, then the mSBC variant, then whatever matches. A profile
// `pactl` reports as `unknown` is still selectable and is the fallback when no
// entry is explicitly `yes`; a `no` entry is never chosen. "" when the card
// offers none.
function profileTarget(profiles, wanted) {
    if (!profiles)
        return "";
    var prefix = String(wanted || "").toLowerCase() === "headset" ? "headset-head-unit" : "a2dp-sink";
    var names = Object.keys(profiles);
    var usable = [];
    var unknown = [];
    for (var i = 0; i < names.length; i++) {
        var n = names[i];
        if (n.indexOf(prefix) !== 0)
            continue;
        var availability = String(profiles[n] || "").toLowerCase();
        if (availability === "yes")
            usable.push(n);
        else if (availability === "unknown")
            unknown.push(n);
    }
    var matches = usable.length > 0 ? usable : unknown;
    if (matches.length === 0)
        return "";
    if (matches.indexOf(prefix) >= 0)
        return prefix;
    var msbc = prefix + "-msbc";
    if (matches.indexOf(msbc) >= 0)
        return msbc;
    return matches[0];
}

if (typeof module !== "undefined" && module && module.exports)
    module.exports = { codecOf, profileOf, cardFor, isHeadsetProfile, profilesOf, profileTarget };
