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
test('an unread browser says what may remain and reads itself again', () => {
    const page = readFileSync(new URL('./OniHelper.qml', import.meta.url), 'utf8');
    assert.match(page, /root\.unread \? Guidance\.unreadNote\(b, text => I18n\.tr\(text\)\)/,
        "the row falls back to an install sentence");
    assert.match(page, /root\.control === "check" \? root\.checkAgain\(\)/, "the control runs nothing");
    assert.doesNotMatch(page, /may still hold the extension/, "the old disconnect sentence is still there");
});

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
test('a leftover is shown one next step, not a sentence and a command', () => {
    const held = 'Firefox still holds the Ryoku extension that Ryoku\'s system setup added. '
        + 'Run ryoku browser remove firefox to take it back.';
    assert.equal(guidance.plainNote(held),
        'Firefox still holds the Ryoku extension that Ryoku\'s system setup added.');
    const refused = 'Zen is still connected to Oni. Press Disconnect again and allow the '
        + 'administrator prompt, or run ryoku browser remove zen.';
    assert.equal(guidance.plainNote(refused),
        'Zen is still connected to Oni. Press Disconnect again and allow the administrator prompt.');
    // Anything else the helper says is left as it is, and the tool line keeps its
    // command for whoever reads it in a terminal.
    assert.equal(guidance.plainNote('Restart Zen to load Ryoku.'), 'Restart Zen to load Ryoku.');
    assert.equal(guidance.plainNote(''), '');
    assert.match(held, /ryoku browser remove firefox/);
    const page = readFileSync(new URL('./OniHelper.qml', import.meta.url), 'utf8');
    assert.match(page, /Guidance\.plainNote\(data\.message/, "the row shows the tool's command");
    const dialog = readFileSync(new URL('./RyokuApps.qml', import.meta.url), 'utf8');
    assert.doesNotMatch(dialog, /ryoku browser remove/, "the removal dialog repeats a command");
});

// A row nobody could read is not an invitation to install: the guard is that every
// control a sentence names is one the same row really shows.
const kinds = {
    manual: { name: 'LibreWolf', family: 'firefox', reason: '', registered: true, installed: false, connected: false, automatic: false },
    system: { name: 'Firefox', family: 'firefox', reason: '', registered: false, installed: false, connected: false, automatic: true },
    unknown: { name: 'Firefox', family: 'firefox', reason: '', registered: true, installed: false, connected: false, automatic: true, unknown: true },
    installed: { name: 'Firefox', family: 'firefox', reason: '', registered: true, installed: true, connected: true, automatic: true },
    absent: { name: 'Zen', family: 'firefox', reason: '', registered: false, installed: false, connected: false, automatic: false }
};

test('an unread row shows a control and names it, never an install', () => {
    const tr = text => text;
    for (const [kind, row] of Object.entries(kinds)) {
        const word = guidance.controlWords[guidance.browserControl(row, false)];
        assert.ok(word, kind + ' has no control word');
        if (kind === 'unknown')
            assert.equal(word, 'Check again', 'an unread row still offers an install');
        // The sentences that page can show for this row, and every control in them.
        const notes = [guidance.unreadNote(row, tr), guidance.checkedNote(row, null, tr),
            guidance.checkedNote(row, { held: true }, tr), guidance.checkedNote(row, { foreign: '/x/policies.json' }, tr)];
        for (const note of notes) {
            for (const named of note.match(/Press ([A-Z][A-Za-z ]*?)(?: to |\.|,)/g) || []) {
                const label = named.replace(/^Press /, '').replace(/(?: to |\.|,)$/, '');
                assert.equal(word, label, kind + ': a notice names ' + label + ', the row shows ' + word);
            }
        }
    }
    // The unknown row is the one that reads again, with a plain user read.
    const page = readFileSync(new URL('./OniHelper.qml', import.meta.url), 'utf8');
    assert.match(page, /function checkAgain\(\)/, "no re-read at all");
    assert.match(page, /\["ryoku", "browser", "status", b\.id\]/, "the re-read is not the plain user read");
    assert.match(page, /Guidance\.controlWords\[root\.control\]/, "the plaque does not show the row's control");
    assert.match(page, /browser\.automatic && !browser\.installed && !live && !root\.unread/,
        "an unread row still counts as installable");
});

// The composer's own line names a cloud read-aloud, so the row cannot promise that
// nothing leaves until it says which voice reads the answer.
test('the Sends line names the chosen cloud voice', () => {
    const schema = {};
    runInNewContext(readFileSync(new URL('../schema/oni-helper.js', import.meta.url), 'utf8').replace(/^\.pragma .*$/m, ''), schema);
    const tr = text => text;
    assert.equal(schema.cloudVoice('elevenlabs:Bella'), 'ElevenLabs');
    assert.equal(schema.cloudVoice('OpenAI:alloy'), 'OpenAI');
    assert.equal(schema.cloudVoice('piper:someone'), '', 'a voice on this computer stays here');
    assert.equal(schema.cloudVoice(''), '');
    assert.equal(schema.cloudVoice(undefined), '');
    const line = schema.selectionsDetail('elevenlabs:Bella');
    assert.match(line, /read-aloud text to ElevenLabs/);
    assert.match(line, new RegExp(schema.carries.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')), 'the plain part went away');
    assert.match(line, new RegExp(schema.keeps.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')), 'the keeping part went away');
    // The row in the schema is the same sentence with no cloud voice named.
    const row = schema.rows.find(entry => entry.id === 'oni-selections');
    assert.equal(row.detail, schema.selectionsDetail(''));
    assert.doesNotMatch(schema.selectionsDetail('piper:x'), /ElevenLabs|OpenAI/);
    const page = readFileSync(new URL('./OniHelper.qml', import.meta.url), 'utf8');
    assert.match(page, /Schema\.selectionsDetail\(root\.readVoice\)/, "the row ignores the chosen voice");
    assert.match(page, /readVoice: prefs && prefs\.voice/, "the voice is not the one the helper reads aloud with");
    assert.doesNotMatch(page, /dictation/, "the voice-typing engine is not the read-aloud voice");
});
