// What the approval surfaces decide, kept out of QML so it can be tested:
// which answers an approval offers and in what order, which approvals the
// pop-up may show yet, what the countdown says, and how a subject is drawn
// so no character in it can hide.

var order = ["deny", "once", "session", "always"];

// A new approval is kept back this long, so the frame that tells the
// Alt+Space bar about its own run's approval has arrived before the pop-up
// decides to show it.
var settleMs = 120;
// An approval the bar's run marks as its own waits this long for the bar to
// open and take it. After that the pop-up shows it, so it can never be lost.
var barGraceMs = 1500;

function choices(options) {
    var out = [];
    var count = options ? options.length : 0;
    for (var i = 0; i < order.length; i++) {
        for (var j = 0; j < count; j++) {
            if (options[j] === order[i]) {
                out.push(order[i]);
                break;
            }
        }
    }
    return out;
}

// The kinds onid sends and what each asks of the reader. A tool, an agent's
// permission and a question only the person may answer are about an exact
// command or path, and a plan is about its steps: each must be read to its
// end before it can be allowed. A use of a stored item or a site is short
// enough to answer at once.
function gated(kind) {
    return kind !== "use" && kind !== "site";
}

// A plan approval's detail is its numbered steps, then the notes under them.
// The apps it touches are named in its title ("... a plan of 3 steps in
// Calculator, Firefox."), which is the only place onid says them.
function planParts(approval) {
    var detail = approval && approval.detail ? approval.detail : [];
    var steps = [];
    var notes = [];
    for (var i = 0; i < detail.length; i++) {
        var step = /^(\d+)\. ([\s\S]*)$/.exec(String(detail[i]));
        if (step && notes.length === 0)
            steps.push({ number: Number(step[1]), words: step[2] });
        else
            notes.push(String(detail[i]));
    }
    var apps = [];
    var named = /\bsteps? in (.+)\.$/.exec(String(approval && approval.title ? approval.title : ""));
    if (named) {
        var parts = named[1].split(", ");
        for (var j = 0; j < parts.length; j++) {
            if (parts[j] !== "" && apps.indexOf(parts[j]) < 0)
                apps.push(parts[j]);
        }
    }
    return { steps: steps, notes: notes, apps: apps };
}

function heldBack(id, state, now) {
    if (state.sent[id] || state.holds[id] > 0 || (state.helper && state.helper[id]))
        return -1;
    var since = state.seen[id] === undefined ? 0 : now - state.seen[id];
    var need = id === state.marked ? barGraceMs : settleMs;
    return since >= need ? 0 : need - since;
}

// The approvals the pop-up shows, oldest first: everything pending except
// what was just answered here, what the bar is showing, what Oni Helper shows
// in its own window, and what is still settling.
function waiting(pending, state, now) {
    var out = [];
    for (var i = 0; i < pending.length; i++) {
        if (heldBack(String(pending[i].id), state, now) === 0)
            out.push(pending[i]);
    }
    return out;
}

// Milliseconds until the first settling approval may show; 0 when none is.
function nextWake(pending, state, now) {
    var soonest = 0;
    for (var i = 0; i < pending.length; i++) {
        var wait = heldBack(String(pending[i].id), state, now);
        if (wait > 0 && (soonest === 0 || wait < soonest))
            soonest = wait;
    }
    return soonest;
}

function secondsLeft(expires, now) {
    return Math.max(0, expires - now / 1000);
}

// The countdown is said in coarse steps, so a waiting approval redraws once
// a minute, then once every five seconds, and only its last ten seconds
// count one by one. Each step says the nearest figure, never more than half
// a step off. `wait` is how long this reading stays true.
function countdown(seconds) {
    if (seconds >= 57.5) {
        var minutes = Math.max(1, Math.round(seconds / 60));
        return { unit: "min", value: minutes, wait: (seconds - Math.max(57.5, (minutes - 0.5) * 60)) * 1000 };
    }
    if (seconds > 10) {
        var fives = Math.round(seconds / 5) * 5;
        return { unit: "s", value: fives, wait: (seconds - Math.max(10, fives - 2.5)) * 1000 };
    }
    var whole = Math.ceil(seconds);
    return { unit: "s", value: whole, wait: (seconds - (whole - 1)) * 1000 };
}

// Control characters and the marks that reorder text on screen are drawn as
// the replacement character, so a subject cannot look like a different one.
function plain(text) {
    return String(text === undefined || text === null ? "" : text)
        .replace(/\r\n?/g, "\n")
        .replace(/\t/g, "    ")
        .replace(/[\u0000-\u0009\u000b-\u001f\u007f-\u009f\u200b-\u200f\u2028-\u202e\u2060-\u2069\ufeff]/g, "\ufffd");
}

// The subject on one line, each line break shown as a mark, so every
// character of it passes through a strip that scrolls sideways.
function oneLine(text) {
    return plain(text).replace(/\n+$/, "").replace(/\n/g, " \u21b5 ");
}

if (typeof module !== 'undefined')
    module.exports = { gated, planParts, choices, waiting, nextWake, secondsLeft, countdown, plain, oneLine, settleMs, barGraceMs };
