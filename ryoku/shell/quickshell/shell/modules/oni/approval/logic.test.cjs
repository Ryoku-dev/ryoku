const test = require('node:test');
const assert = require('node:assert/strict');
const { choices, waiting, nextWake, secondsLeft, countdown, plain, oneLine, settleMs, barGraceMs } = require('./logic.js');

const state = over => Object.assign({ sent: {}, holds: {}, seen: {}, marked: "" }, over);
const ids = list => list.map(entry => entry.id);

test('lists the offered answers in one fixed order, denying first', () => {
    assert.deepEqual(choices(["always", "once", "deny", "session"]), ["deny", "once", "session", "always"]);
    assert.deepEqual(choices(["once", "deny"]), ["deny", "once"]);
    assert.deepEqual(choices(["once", "once", "launch"]), ["once"]);
    assert.deepEqual(choices(undefined), []);
});

test('keeps a new approval back until it has settled, oldest first after that', () => {
    const pending = [{ id: "a" }, { id: "b" }];
    const seen = { a: 1000, b: 1050 };
    assert.deepEqual(ids(waiting(pending, state({ seen }), 1000 + settleMs - 1)), []);
    assert.deepEqual(ids(waiting(pending, state({ seen }), 1000 + settleMs)), ["a"]);
    assert.deepEqual(ids(waiting(pending, state({ seen }), 1050 + settleMs)), ["a", "b"]);
});

test('leaves the bar its own approval, and never loses it when the bar does not take it', () => {
    const pending = [{ id: "a" }];
    const seen = { a: 1000 };
    assert.deepEqual(waiting(pending, state({ seen, marked: "a" }), 1000 + settleMs), []);
    assert.deepEqual(waiting(pending, state({ seen, marked: "a", holds: { a: 1 } }), 1000 + barGraceMs * 4), []);
    assert.deepEqual(ids(waiting(pending, state({ seen, marked: "a" }), 1000 + barGraceMs)), ["a"]);
    assert.deepEqual(ids(waiting(pending, state({ seen, holds: { a: 0 } }), 1000 + settleMs)), ["a"]);
});

test('hides an approval the moment it is answered here', () => {
    const pending = [{ id: "a" }, { id: "b" }];
    const seen = { a: 0, b: 0 };
    assert.deepEqual(ids(waiting(pending, state({ seen, sent: { a: true } }), 5000)), ["b"]);
});

test('wakes exactly when the next settling approval may show', () => {
    const pending = [{ id: "a" }, { id: "b" }, { id: "c" }];
    const now = 2000;
    const current = state({ seen: { a: now - 20, b: now - 500, c: now - 100 }, marked: "c" });
    assert.equal(nextWake(pending, current, now), settleMs - 20);
    assert.equal(nextWake(pending, current, now + settleMs - 20), barGraceMs - 100 - (settleMs - 20));
    assert.equal(nextWake(pending, current, now + barGraceMs), 0);
    assert.equal(nextWake(pending, state({ seen: { a: 0, b: 0, c: 0 }, sent: { a: true }, holds: { b: 1 } }), now), 0);
});

test('counts down in steps that say how long each reading holds', () => {
    assert.deepEqual(countdown(119.5), { unit: "min", value: 2, wait: 29500 });
    assert.deepEqual(countdown(301), { unit: "min", value: 5, wait: 31000 });
    assert.deepEqual(countdown(60), { unit: "min", value: 1, wait: 2500 });
    assert.deepEqual(countdown(44), { unit: "s", value: 45, wait: 1500 });
    assert.deepEqual(countdown(11), { unit: "s", value: 10, wait: 1000 });
    assert.deepEqual(countdown(10), { unit: "s", value: 10, wait: 1000 });
    assert.deepEqual(countdown(0.25), { unit: "s", value: 1, wait: 250 });
    assert.equal(countdown(0).value, 0);
    assert.equal(secondsLeft(1700000100, 1700000040000), 60);
    assert.equal(secondsLeft(1700000000, 1700000040000), 0);
});

test('never says more than half a step over what is left, and always moves on', () => {
    for (let tenths = 1; tenths <= 9000; tenths++) {
        const left = tenths / 10;
        const step = countdown(left);
        const said = step.unit === "min" ? step.value * 60 : step.value;
        assert.ok(said - left <= (step.unit === "min" ? 30 : left > 10 ? 2.5 : 1), "over at " + left);
        assert.ok(step.wait >= 0 && step.wait <= left * 1000 + 1e-6, "wait at " + left);
        if (step.wait > 1)
            assert.deepEqual([countdown(left - step.wait / 2000).unit, countdown(left - step.wait / 2000).value], [step.unit, step.value], "holds at " + left);
    }
});

test('shows every line break of a subject on its one line', () => {
    assert.equal(oneLine("cat <<EOF\nrm -rf ~\nEOF\n"), "cat <<EOF \u21b5 rm -rf ~ \u21b5 EOF");
    assert.equal(oneLine("a\r\nb\rc"), "a \u21b5 b \u21b5 c");
    assert.equal(oneLine("git status"), "git status");
    assert.equal(oneLine(undefined), "");
});

test('draws characters that hide or reorder text as visible marks', () => {
    assert.equal(plain("ls \u202e3pm.exe"), "ls \ufffd3pm.exe");
    assert.equal(plain("a\u0008b\u001b[2Kc\u200bd\u2066e"), "a\ufffdb\ufffd[2Kc\ufffdd\ufffde");
    assert.equal(plain("one\n\ttwo"), "one\n    two");
});
