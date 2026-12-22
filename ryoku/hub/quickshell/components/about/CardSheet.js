.pragma library

// The warning sheet for a received card file. The sheet draws; this file decides when Add works.
// Add is off for WAIT ms, and the wait starts again whenever the sheet loses focus. Then the
// person holds for HOLD ms, with the pointer or with Space or Enter. A key held down repeats
// its press, and a repeat is never a new press. A failed check removes Add, and an older version
// needs its own tick first. Every time is passed in, so nothing here reads a clock.
var WAIT = 5000;
var HOLD = 1500;

// older: the card is older than the one in the binder; fail: some check failed
function make(older, fail) {
    return { needOlder: older === true, older: false, fail: fail === true, focused: false,
        waitFrom: -1, holdFrom: -1, holdBy: "", done: false };
}

function setFocus(s, focused, now) {
    if (s.focused === focused)
        return;
    s.focused = focused;
    s.holdFrom = -1;
    s.holdBy = "";
    s.waitFrom = focused ? now : -1;
}

function waitLeft(s, now) {
    return s.waitFrom < 0 ? WAIT : Math.max(0, WAIT - (now - s.waitFrom));
}

function ready(s, now) {
    return !s.fail && !s.done && waitLeft(s, now) === 0 && (!s.needOlder || s.older);
}

// what the Add button says: failed, wait, older, hold
function phase(s, now) {
    if (s.fail)
        return "failed";
    if (waitLeft(s, now) > 0)
        return "wait";
    return s.needOlder && !s.older ? "older" : "hold";
}

function tickOlder(s, on) {
    s.older = on === true;
    if (!s.older && s.needOlder) {
        s.holdFrom = -1;
        s.holdBy = "";
    }
}

// by is "pointer" or "key:<code>"; repeat is the event's isAutoRepeat
function press(s, now, by, repeat) {
    if (repeat === true || s.holdFrom >= 0 || !ready(s, now))
        return false;
    s.holdFrom = now;
    s.holdBy = by;
    return true;
}

function release(s, by, repeat) {
    if (repeat === true || s.holdBy !== by)
        return;
    s.holdFrom = -1;
    s.holdBy = "";
}

function progress(s, now) {
    return s.holdFrom < 0 ? 0 : Math.min(1, (now - s.holdFrom) / HOLD);
}

// true once, when the hold has run its full length
function complete(s, now) {
    if (s.holdFrom < 0 || s.done || now - s.holdFrom < HOLD)
        return false;
    s.done = true;
    s.holdFrom = -1;
    s.holdBy = "";
    return true;
}

// Failures first, then warnings, then passes; the order inside each kind is kept. The badge line
// shows only when it verified: a badge that did not verify is not mentioned.
function rows(checks) {
    var rank = { fail: 0, warn: 1, pass: 2 };
    var list = [];
    for (var i = 0; i < checks.length; ++i)
        if (checks[i].id !== "badge" || checks[i].state === "pass")
            list.push({ at: i, check: checks[i] });
    list.sort(function (a, b) {
        var d = (rank[a.check.state] === undefined ? 1 : rank[a.check.state]) - (rank[b.check.state] === undefined ? 1 : rank[b.check.state]);
        return d !== 0 ? d : a.at - b.at;
    });
    return list.map(function (e) { return e.check; });
}

function has(checks, id) {
    for (var i = 0; i < checks.length; ++i)
        if (checks[i].id === id)
            return checks[i];
    return null;
}

function failed(checks) {
    return checks.some(function (c) { return c.state === "fail"; });
}
