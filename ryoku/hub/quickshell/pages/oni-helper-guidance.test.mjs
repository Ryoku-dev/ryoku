import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { runInNewContext } from 'node:vm';

const guidance = {};
runInNewContext(readFileSync(new URL('./oni-helper-guidance.js', import.meta.url), 'utf8').replace(/^\.pragma .*$/m, ''), guidance);
const zen = { name: 'Zen', family: 'firefox', available: true, registered: true, signed: true };
const tr = text => text;

test('Zen gets a signed or unsigned Gecko step and never a Chromium restart', () => {
    assert.equal(guidance.browserStep(zen, '', tr), 'Open Ryoku in Zen and choose Add. Sends: your selected text · site name.');
    assert.equal(guidance.browserStep({ ...zen, pending: true }, '', tr), 'Restart Zen to load Ryoku.');
    assert.match(guidance.browserStep({ ...zen, signed: false }, '', tr), /Load Temporary Add-on/);
});

test('palette, consent and real selection are different states', () => {
    assert.match(guidance.browserStep(zen, 'palette-only', tr), /Open the Ryoku menu in Zen and turn on Help with selections/);
    assert.match(guidance.browserStep(zen, 'helper-off', tr), /^Helper off/);
    assert.match(guidance.browserStep(zen, 'awaiting-selection', tr), /^Connected\. Select text/);
    assert.match(guidance.browserStep(zen, 'ready', tr), /^Ready\. Oni received a selection/);
});

test('a sandboxed browser says why it cannot connect', () => {
    const flatpak = { name: 'Zen', family: 'firefox', available: true, reason: 'Zen runs as a Flatpak, whose sandbox does not read this account\'s extension registration.' };
    assert.equal(guidance.browserStep(flatpak, '', tr), flatpak.reason);
    assert.doesNotMatch(guidance.browserStep(flatpak, '', tr), /Load Temporary|manifest/);
});

test('built-in Oni models have readable names', () => {
    assert.equal(guidance.modelName({ configured: true, harness: 'ryoni', provider: 'ember', model: 'ember' }, tr), 'Ryoku Ember');
    assert.equal(guidance.modelName({ configured: true, harness: 'ryoni', provider: 'pool', model: 'auto' }, tr), 'Ryoni Auto');
});

// The pill sends the selection on the click, so the row may not promise a Send gate.
test('the selections row says when text leaves this computer', () => {
    const schema = {};
    runInNewContext(readFileSync(new URL('../schema/oni-helper.js', import.meta.url), 'utf8').replace(/^\.pragma .*$/m, ''), schema);
    const row = schema.rows.find(entry => entry.id === 'oni-selections');
    assert.match(row.detail, /Nothing leaves this computer until you press Send or pick an action\./);
    assert.doesNotMatch(row.detail, /only when you ask/);
});

test('the selections row says how long answers stay', () => {
    const schema = {};
    runInNewContext(readFileSync(new URL('../schema/oni-helper.js', import.meta.url), 'utf8').replace(/^\.pragma .*$/m, ''), schema);
    const row = schema.rows.find(entry => entry.id === 'oni-selections');
    // One sentence pair, word for word with the helper's payload.js and Ryoni.
    assert.equal(schema.keeps, "Answers stay in memory: the newest 32, each until two hours after its last use, dropped the next time you ask, so an answer can wait there until Oni Helper restarts. Text you keep is saved on this computer with its page title and address, the newest 500, until you remove it.");
    assert.match(row.detail, /the newest 32/, "the store holds 32 threads and drops the oldest");
    assert.match(row.detail, /until Oni Helper restarts/, "an idle thread stays until the daemon restarts");
    assert.match(row.detail, /newest 500/);
});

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

// A pending admin prompt must not be killed on the read bound, and the row must
// fall back to what the browser really holds when the call does not finish.
test('the browser page waits on the prompt and re-reads the browser', () => {
    const page = readFileSync(new URL('./OniHelper.qml', import.meta.url), 'utf8');
    assert.match(page, /action === "install" \|\| action === "remove"/);
    assert.match(page, /timeout: root\.privileged\(action\) \? 120000 : 15000/);
    assert.match(page, /if \(root\.privileged\(action\)\)\s*\n\s*root\.refresh\(\)/);
    assert.match(page, /Ryoku's system setup added the extension here/);
});
