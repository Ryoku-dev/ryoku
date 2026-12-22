import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const { pick, control } = require("./mediapick.js");

let failed = 0;
function eq(actual, expected, message) {
    if (actual === expected) console.log("PASS " + message);
    else { failed++; console.log("FAIL " + message + "\n  expected " + expected + "\n  got      " + actual); }
}

const BUS = "org.mpris.MediaPlayer2.";
const player = (name, isPlaying, trackTitle = "song") => ({ dbusName: BUS + name, isPlaying, trackTitle });
const name = p => p ? p.dbusName.slice(BUS.length) : null;
const choose = (players, current = null, preferred = "") => name(pick(players, current, preferred && BUS + preferred));

const zen = player("firefox.instance_1_44", false);
const zenPlaying = player("firefox.instance_1_44", true);
const tunes = player("ryotunes", false);
const tunesPlaying = player("ryotunes", true);
const phone = player("kdeconnect.mpris_1", false);
const phonePlaying = player("kdeconnect.mpris_1", true);

eq(choose([]), null, "no players, no pick");
eq(choose([zen, tunesPlaying]), "ryotunes", "the sounding player wins over the first on the bus");
eq(choose([zenPlaying, tunesPlaying], tunesPlaying), "ryotunes", "a second sounding player does not steal the pick");
eq(choose([zenPlaying, tunes], tunes), "firefox.instance_1_44", "the pick moves when only another player sounds");
eq(choose([zen, tunes], tunes), "ryotunes", "a paused pick stays");
eq(choose([zen, tunes], zen, "ryotunes"), "ryotunes", "a player that restarted while paused gets the pick back");
eq(choose([zen, player("ryotunes", false, "")], zen, "ryotunes"), "firefox.instance_1_44", "a restarted player with no song does not");
eq(choose([phonePlaying, tunesPlaying]), "ryotunes", "this machine's sound comes before the phone's");
eq(choose([phonePlaying, tunesPlaying], phonePlaying), "ryotunes", "a local player takes over from the phone");
eq(choose([phonePlaying, tunes], tunes), "kdeconnect.mpris_1", "the phone is picked while only it sounds");
const other = player("kdeconnect.mpris_2", true);
eq(choose([phonePlaying, other], other), "kdeconnect.mpris_2", "a sounding phone player keeps the pick from another");
eq(choose([phone, zen]), "firefox.instance_1_44", "a paused local player comes before a paused phone");
eq(choose([phone, tunes], phone, "ryotunes"), "ryotunes", "the pick comes back from a phone that paused");
eq(choose([phone]), "kdeconnect.mpris_1", "the phone is picked when it is alone");
eq(choose([phone, player("mpv", false, "")]), "kdeconnect.mpris_1", "a player with a song comes before an empty one");

const calls = [];
const able = {
    canPlay: true, canPause: true, canTogglePlaying: true, canGoNext: true, canGoPrevious: true,
    play: () => calls.push("play"), pause: () => calls.push("pause"), togglePlaying: () => calls.push("play-pause"),
    next: () => calls.push("next"), previous: () => calls.push("previous"),
};
const verbs = ["play", "pause", "play-pause", "next", "previous"];
eq(verbs.map(v => control(able, v)).join(), "ok,ok,ok,ok,ok", "every key runs");
eq(calls.join(), verbs.join(), "each key runs its own action");
eq(verbs.map(v => control({}, v)).join(), "unsupported,unsupported,unsupported,unsupported,unsupported", "a player that cannot do it is left alone");
eq(control(null, "next"), "none", "no player is reported");
eq(control(able, "stop"), "unknown", "another verb is refused");

if (failed > 0) process.exit(1);
