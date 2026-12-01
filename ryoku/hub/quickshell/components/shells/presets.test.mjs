import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
const source = readFileSync(new URL('./presets.js', import.meta.url), 'utf8').replace('.pragma library', '');
const presets = vm.createContext({});
vm.runInContext(source, presets);
const plain = x => JSON.parse(JSON.stringify(x));
const tr = s => s;

test('a card names what the preset changes past the shell, in the store order', () => {
    const p = { id: 'a', data: { system: { wallpaper: 'data/wallpapers/a.png', mode: 'dark', windows: {}, colorscheme: 'a', fonts: {} } } };
    assert.deepEqual(plain(presets.systemParts(p)), ['windows', 'fonts', 'mode', 'colorscheme', 'wallpaper']);
    assert.equal(presets.systemLine(p, tr), 'Also changes your windows, fonts, light/dark, colours, wallpaper.');
});

test('the index systemParts field wins over the preset data', () => {
    const p = { id: 'a', systemParts: ['mode', 'windows'], data: { system: { fonts: {} } } };
    assert.deepEqual(plain(presets.systemParts(p)), ['windows', 'mode']);
    assert.equal(presets.systemLine(p, tr), 'Also changes your windows, light/dark.');
});

test('a shell-only preset has no system line, and unknown keys are not named', () => {
    assert.equal(presets.systemLine({ id: 'a', data: { components: {}, settings: {} } }, tr), '');
    assert.equal(presets.systemLine({ id: 'a', data: { system: { sounds: 1 } } }, tr), '');
    assert.equal(presets.systemLine({ id: 'a', data: { system: [] } }, tr), '');
    assert.equal(presets.systemLine(null, tr), '');
});

test('the card line goes through tr', () => {
    const upper = s => s.toUpperCase();
    assert.equal(presets.systemLine({ systemParts: ['colorscheme'] }, upper), 'ALSO CHANGES YOUR COLOURS.');
});

test('restore shows only while a snapshot exists', () => {
    assert.equal(presets.restoreShown(presets.snapshot('')), false);
    assert.equal(presets.restoreShown(presets.snapshot('   \n')), false);
    assert.equal(presets.restoreShown(presets.snapshot(undefined)), false);
    assert.equal(presets.restoreShown(null), false);
    const snap = presets.snapshot('{"takenAt":"2026-12-01T10:00:00Z","item":"ambxst","preset":"ambxst-nord","values":{}}');
    assert.equal(presets.restoreShown(snap), true);
    assert.equal(snap.preset, 'ambxst-nord');
    // a snapshot file that cannot be read still holds the user's look; the restore decides
    assert.equal(presets.restoreShown(presets.snapshot('{broken')), true);
    assert.equal(presets.restoreShown(presets.snapshot('[1]')), true);
});

test('the restore detail names the preset the look was kept before', () => {
    const record = { id: 'ambxst', provides: { preset: [{ id: 'ambxst-nord', name: 'Nord' }, { id: 'ambxst-default' }] } };
    assert.equal(presets.presetName(record, 'ambxst-nord'), 'Nord');
    assert.equal(presets.presetName(record, 'ambxst-default'), 'ambxst-default');
    assert.equal(presets.presetName(record, 'gone'), '');
    assert.equal(presets.presetName(null, 'ambxst-nord'), '');
    assert.match(presets.restoreDetail({ item: 'ambxst', preset: 'ambxst-nord' }, record, tr), /^Nord changed your look\./);
    assert.match(presets.restoreDetail({ item: 'ambxst', preset: 'gone' }, null, tr), /^gone changed your look\./);
    assert.match(presets.restoreDetail({}, null, tr), /^A theme changed your look\./);
});

const schema = name => {
    const ctx = vm.createContext({});
    vm.runInContext(readFileSync(new URL(`../../schema/${name}.js`, import.meta.url), 'utf8').replace('.pragma library', '') + '\n;this.rows = rows;', ctx);
    return ctx.rows;
};
// Changes.keyOf
const keyOf = b => b.store === 'command' ? 'command:' + (b.get || []).join(' ') : b.store + ':' + b.key;
const rowKey = (rows, id) => keyOf(rows.find(r => r.id === id).bind);

test('choosing colours, light or dark, or fonts by hand in Appearance forgets the kept look', () => {
    const style = schema('style');
    const fonts = schema('fonts-icons');
    for (const id of ['colours', 'mode'])
        assert.equal(presets.takesOver('style', rowKey(style, id)), true, id);
    for (const id of ['interface-font', 'monospace-font', 'text-size'])
        assert.equal(presets.takesOver('fonts-icons', rowKey(fonts, id)), true, id);
    // a reset writes several settings in one change; one of them is enough
    assert.equal(presets.takesOver('style', [rowKey(style, 'contrast'), rowKey(style, 'colours')]), true);
});

test('other choices, other pages and a theme apply keep it', () => {
    const style = schema('style');
    const fonts = schema('fonts-icons');
    assert.equal(presets.takesOver('style', rowKey(style, 'contrast')), false);
    assert.equal(presets.takesOver('style', rowKey(style, 'design')), false);
    assert.equal(presets.takesOver('fonts-icons', rowKey(fonts, 'pointer-size')), false);
    // a preset apply writes from the Subshells page, never from Appearance
    assert.equal(presets.takesOver('subshells', rowKey(style, 'colours')), false);
    assert.equal(presets.takesOver('subshells', rowKey(fonts, 'interface-font')), false);
    assert.equal(presets.takesOver('', ''), false);
});
