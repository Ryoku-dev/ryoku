import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { runInNewContext } from 'node:vm';

const guidance = {};
runInNewContext(readFileSync(new URL('./oni-helper-guidance.js', import.meta.url), 'utf8').replace(/^\.pragma .*$/m, ''), guidance);

// The pill sends the selection on the click, so the row may not promise a Send gate.
// The uninstaller's own line is a tool message. The owner gets a sentence and the
// one control that finishes the removal.
test('a failed Oni removal is said in plain words with one way on', () => {
    const note = guidance.removalNote(text => text);
    assert.equal(typeof note, 'string');
    assert.match(note, /Oni Helper was not removed/);
    assert.match(note, /Remove Ryoni anyway/);
    assert.doesNotMatch(note, /\//, "the note must not name a path");
    assert.doesNotMatch(note, /Traceback|non-zero|\bCommand \['/, "the note must not carry tool output");
});
// A successful uninstall can leave a system policy behind, and it exits 0. The
// dialog reads each browser itself, because that is the only answer that tells a
// policy of ours from one Ryoku never wrote.
test('the removal dialog builds its rows from the read', () => {
    const page = readFileSync(new URL('./RyokuApps.qml', import.meta.url), 'utf8');
    assert.match(page, /root\.readLeftovers\(\["firefox", "zen"\], \[\]\)/, "the rows do not come from the read");
    assert.match(page, /\["ryoku", "browser", "status", id\]/, "the answer comes from the read after it");
    assert.match(page, /Guidance\.leftBusy\(root\.removalLeft, id\)/, "the row is not marked by its id");
    assert.match(page, /Guidance\.leftAnswer\(root\.removalLeft, id,/, "the answer is not written by id");
    assert.match(page, /root\.takeBack\(modelData\.id\)/, "a take-back is answered by a stale index");
    assert.doesNotMatch(page, /root\.takeBack\(index\)/, "the row still answers by index");
    assert.match(page, /visible: !modelData\.plain/, "a file Ryoku did not write still offers a button");
    assert.match(page, /\["ryoku", "browser", "remove", id\]/, "the row runs the privileged verb");
    assert.match(page, /timeout: 120000/, "the password prompt is not cut short");
    assert.match(page, /Take the Ryoku extension out of %1/, "each browser gets its own control");
    // Every leftover answered: the control reads Remove again and removes Ryoni only.
    assert.match(page, /Guidance\.removalLabel\(\{ error: root\.removalError, left: root\.removalLeft \}/);
    assert.match(page, /Guidance\.removalStep\(\{[\s\S]*?ran: root\.removalRan,[\s\S]*?\}\) === "ryoni"\)/);
    assert.match(page, /root\.removalRan = true/);
});

// A system browser the read could not answer for is never called clear, and it is
// never offered an install either.
// Two take-backs started together, and the list shrinks as their answers land. A
// row written by the index it had when the prompt opened marks the wrong row and
// leaves the other saying "Taking it back" forever.
test('a take-back answers the row by its browser id', () => {
    const rows = [{ id: 'firefox', text: '' }, { id: 'zen', text: '' }];
    // The rows come back from another realm, so they are compared by value.
    const shape = rows => JSON.parse(JSON.stringify(rows));
    const busy = shape(guidance.leftBusy(rows, 'firefox'));
    assert.deepEqual(busy.map(row => [row.id, row.busy === true]), [['firefox', true], ['zen', false]]);
    // The Firefox row cleared itself while Zen's prompt was still open.
    const after = shape(guidance.leftAnswer(busy, 'firefox', { text: 'gone', done: true }));
    assert.deepEqual(after.map(row => row.id), ['zen']);
    // Zen answers late, by its own id, and never lands on a row that is not there.
    assert.deepEqual(shape(guidance.leftAnswer(after, 'zen', { text: 'no longer holds', done: true })), []);
    const kept = shape(guidance.leftAnswer(busy, 'zen', { text: 'still holds' }));
    assert.deepEqual(kept.map(row => [row.id, row.text, row.busy === true]),
        [['firefox', '', true], ['zen', 'still holds', false]]);
});

// The read after Ryoku's verb answers three different things, and only two of them
// are something a password can change.
test('the read after a take-back says what the row does next', () => {
    const tr = text => text;
    assert.equal(guidance.leftoverRead(null), 'unread');
    assert.equal(guidance.leftoverRead({ available: true, held: true }), 'held');
    assert.equal(guidance.leftoverRead({ available: true, installed: true }), 'held');
    assert.equal(guidance.leftoverRead({ available: true, held: false, installed: false }), 'clear');
    assert.equal(guidance.leftoverRead({ available: true, installed: true, held: false, foreign: '/etc/firefox/policies/policies.json' }), 'foreign');
    assert.equal(guidance.leftoverRead({ available: false, held: false, foreign: '/usr/lib/firefox/distribution/policies.json' }), 'foreign');
    const clear = guidance.leftoverRow('clear', 'Firefox', '', tr);
    assert.equal(clear.done, true);
    // A file Ryoku did not write stays, as a line with no button on it.
    const path = '/usr/lib/firefox/distribution/policies.json';
    const foreign = guidance.leftoverRow('foreign', 'Firefox', path, tr);
    assert.equal(foreign.done, false);
    assert.equal(foreign.plain, true);
    assert.match(foreign.text, new RegExp(path.replace(/\//g, '\\/')));
    assert.match(foreign.text, /Ryoku did not write/);
    assert.match(foreign.text, /administrator/);
    assert.doesNotMatch(foreign.text, /browser remove/, "a line that names no button must not name a command");
    const held = guidance.leftoverRow('held', 'Firefox', '', tr);
    assert.equal(held.done, false);
    assert.equal(held.plain, undefined);
});

// The uninstaller runs once per dialog. A second press finishes the Ryoni removal
// instead of running a removal that already happened.
test('the danger control runs the uninstaller once per dialog', () => {
    assert.equal(guidance.removalStep({ ran: false, check: true }), 'uninstaller');
    assert.equal(guidance.removalStep({ ran: true, check: true }), 'ryoni');
    assert.equal(guidance.removalStep({ ran: false, error: 'failed', check: true }), 'ryoni');
    assert.equal(guidance.removalStep({ ran: false, left: ['firefox'], check: true }), 'ryoni');
    assert.equal(guidance.removalStep({ ran: false, check: false }), 'ryoni');
    // Every leftover answered: the control reads Remove again, and it removes
    // Ryoni only.
    assert.equal(guidance.removalLabel({ left: [], error: '' }, text => text), 'Remove');
    assert.equal(guidance.removalLabel({ left: ['firefox'], error: '' }, text => text), 'Remove Ryoni anyway');
    assert.equal(guidance.removalLabel({ left: [], error: 'failed' }, text => text), 'Remove Ryoni anyway');
});

// The uninstaller and the hub verb both end their line with the terminal command.
// Where the page shows the control that does the same thing, that is one step twice.
// The composer's own line names a cloud read-aloud, so the row cannot promise that
// nothing leaves until it says which voice reads the answer.
