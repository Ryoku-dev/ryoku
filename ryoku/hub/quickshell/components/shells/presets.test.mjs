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
    for (const id of ['colours', 'fixed-scheme', 'mode'])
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

const base = { components: { dock: 'shima', launcher: 'spotlight' }, settings: {} };
const many = [
    { id: 'iris-aurora', name: 'Aurora', data: { components: { dock: 'shima' }, settings: { 'iris.bar.height': 30 } } },
    { id: 'iris-angel', name: 'Angel', data: { components: { dock: 'shima' }, settings: {}, system: { mode: 'dark', colorscheme: 'iris-angel' } } },
    { id: 'iris-default', name: 'Shima', data: base },
    { id: 'iris-angel-light', name: 'Angel light', description: 'Warm paper', data: { components: { dock: 'shima', launcher: 'spotlight' }, system: { mode: 'light', colorscheme: 'iris-angel-light' } } },
    // a theme that chooses a part the complete desktop does not is a look
    { id: 'iris-odd', name: 'Odd', data: { components: { dock: 'other' }, system: { colorscheme: 'iris-angel' } } },
    // fonts or windows make a look too
    { id: 'iris-type', name: 'Type', data: { system: { mode: 'dark', fonts: { ui: 'Inter' } } } },
];

test('presets group into looks and colour themes, each in the item\'s order', () => {
    const g = presets.grouped(many, 'iris');
    assert.deepEqual(plain(g.looks.map(p => p.id)), ['iris-aurora', 'iris-default', 'iris-odd', 'iris-type']);
    assert.deepEqual(plain(g.themes.map(p => p.id)), ['iris-angel', 'iris-angel-light']);
    // an item with no complete desktop: a theme may choose no part at all
    const bare = presets.grouped([{ id: 'x-a', data: { system: { mode: 'dark' } } }, { id: 'x-b', data: { components: { dock: 'd' }, system: { mode: 'dark' } } }], 'x');
    assert.deepEqual(plain(bare.themes.map(p => p.id)), ['x-a']);
    assert.deepEqual(plain(bare.looks.map(p => p.id)), ['x-b']);
    assert.deepEqual(plain(presets.grouped(null, 'x')), { looks: [], themes: [] });
});

test('the filter matches every word in the name, id or description', () => {
    const angel = many[3];
    assert.equal(presets.matches(angel, ''), true);
    assert.equal(presets.matches(angel, 'angel'), true);
    assert.equal(presets.matches(angel, 'LIGHT angel'), true);
    assert.equal(presets.matches(angel, 'paper'), true);
    assert.equal(presets.matches(angel, 'angel dark'), false);
    assert.equal(presets.matches(null, 'x'), false);
});

test('a colour theme shows its scheme\'s surface and accents in its light or dark', () => {
    const record = { provides: { colorscheme: [
        { id: 'iris-angel', data: { dark: { mPrimary: '#e8b882', mSecondary: '#d4c4aa', mTertiary: '#b8c4d8', mError: '#f0a090', mSurface: '#08070a', mOnSurface: '#ffffff' },
                                    light: { mPrimary: '#111111', mSurface: '#fafafa' } } },
        { id: 'flat', data: { primary: '#123456', surface: '#abcdef', secondary: 'red' } }
    ] } };
    assert.deepEqual(plain(presets.swatches(record, many[1])), ['#08070a', '#e8b882', '#d4c4aa', '#b8c4d8', '#f0a090']);
    assert.deepEqual(plain(presets.swatches(record, { data: { system: { mode: 'light', colorscheme: 'iris-angel' } } })), ['#fafafa', '#111111']);
    // a scheme without that side falls back to the other, then to plain role names
    assert.deepEqual(plain(presets.swatches(record, { data: { system: { colorscheme: 'flat' } } })), ['#abcdef', '#123456']);
    assert.deepEqual(plain(presets.swatches(record, { data: { system: { colorscheme: 'gone' } } })), []);
    assert.deepEqual(plain(presets.swatches(record, many[0])), []);
    assert.deepEqual(plain(presets.swatches(null, many[1])), []);
});

test('the colour themes group names what its themes change once', () => {
    assert.equal(presets.themesLine([many[1], many[3]], tr), 'Each changes your light/dark, colours.');
    assert.equal(presets.themesLine([{ systemParts: ['colorscheme'] }], tr), 'Each changes your colours.');
    assert.equal(presets.themesLine([], tr), '');
});

test('the preset in use is the one a theme apply put on last', () => {
    const index = { lookApplied: { item: 'iris', category: 'subshells', preset: 'iris-angel' } };
    assert.equal(presets.appliedMatches(index, 'iris', 'iris-angel'), true);
    assert.equal(presets.appliedMatches(index, 'iris', 'iris-angel-light'), false);
    assert.equal(presets.appliedMatches(index, 'imi', 'iris-angel'), false);
    // an older index cannot say: the kept look alone counts
    assert.equal(presets.appliedMatches({}, 'iris', 'iris-angel'), true);
});

test('lists that came through a view model (array-likes) still read as lists', () => {
    const like = { length: 2, 0: 'mode', 1: 'colorscheme' };
    assert.deepEqual(plain(presets.list(like)), ['mode', 'colorscheme']);
    assert.deepEqual(plain(presets.list(null)), []);
    assert.deepEqual(plain(presets.systemParts({ systemParts: like })), ['mode', 'colorscheme']);
    const presetsLike = { length: 1, 0: { id: 'a-x', data: { system: { mode: 'dark' } } } };
    assert.deepEqual(plain(presets.grouped(presetsLike, 'a').themes.map(p => p.id)), ['a-x']);
    const record = { provides: { colorscheme: { length: 1, 0: { id: 's', data: { dark: { mPrimary: '#112233' } } } } } };
    assert.deepEqual(plain(presets.swatches(record, { data: { system: { colorscheme: 's' } } })), ['#112233']);
});

test('a complete subshell hands back what another store subshell left chosen, and nothing else', () => {
    const kinds = [
        { id: 'bar', family: 'bar', select: { file: 'shell', key: 'barStyle' }, builtin: 'orpheus' },
        { id: 'dock', family: 'surface', select: { file: 'shell', key: 'dock.design' }, builtin: 'ryoku' },
        { id: 'launcher', family: 'controller', select: { file: 'launcher', key: 'variant' }, builtin: '' },
        { id: 'clipboard', family: 'controller', select: { file: 'shell', key: 'designs.clipboard' }, builtin: 'ryoku' },
        { id: 'recording', family: 'surface', select: { file: 'shell', key: 'designs.recording' }, builtin: 'ryoku' },
        { id: 'osd', family: 'surface', select: { file: 'shell', key: 'designs.osd' }, builtin: 'ryoku' },
        { id: 'notification', family: 'surface', select: { file: 'shell', key: 'designs.notification' }, builtin: 'ryoku' },
        { id: 'polkit', family: 'surface', select: { file: 'shell', key: 'designs.polkit' }, builtin: 'ryoku' },
        { id: 'desktopWidgets', family: 'widgets', select: { file: 'widgets', key: '' } },
    ];
    const items = [
        { id: 'end-4-pc', category: 'subshells', source: 'store', provides: { clipboard: [{ id: 'end-4-pc-clipboard' }] } },
        { id: 'oxta', category: 'subshells', source: 'store', provides: {
            bar: [{ id: 'oxta' }], dock: [{ id: 'oxta-dock' }], launcher: [{ id: 'oxta-launcher' }],
            clipboard: [{ id: 'oxta-clipboard' }], recording: [{ id: 'oxta-recording' }] } },
        { id: 'kit', category: 'subshells', source: 'store', componentsOnly: true, provides: { osd: [{ id: 'kit-osd' }] } },
        { id: 'kairos', category: 'subshells', source: 'shipped', provides: { launcher: [{ id: 'kairos' }], notification: [{ id: 'kairos-card' }] } },
    ];
    const now = { barStyle: 'oxta', 'dock.design': 'oxta-dock', variant: 'oxta-launcher', 'designs.clipboard': 'oxta-clipboard',
                  'designs.recording': 'oxta-recording', 'designs.osd': 'kit-osd', 'designs.notification': 'kairos-card', 'designs.polkit': 'glass' };
    const ids = (components, current) => plain(presets.leftoverKinds({ kinds, items }, 'end-4-pc', components, k => current[k.select.key])).map(k => k.id);
    // the preset names the clipboard; the bar is the subshell's own; osd, notification and polkit are not a subshell's
    assert.deepEqual(ids({ clipboard: 'end-4-pc-clipboard' }, now), ['dock', 'launcher', 'recording']);
    // a kind on Ryoku's own, or on nothing, has nothing to hand back
    assert.deepEqual(ids({}, { 'designs.recording': 'ryoku', variant: '', 'dock.design': undefined }), []);
    // a part the subshell itself brings is its own, not a leftover
    assert.deepEqual(ids({}, { 'designs.clipboard': 'end-4-pc-clipboard' }), []);
    assert.deepEqual(plain(presets.leftoverKinds(null, 'end-4-pc', null, () => 'x')), []);
});

test('only a whole desktop card switches subshells, so its Undo is not the only way back', () => {
    // a subshell whose bar also stands alone is still a complete desktop
    assert.equal(presets.isWhole({ id: 'stoa', standaloneBar: true }, { id: 'stoa-default' }), true);
    assert.equal(presets.isWhole({ id: 'obi', standaloneBar: true, componentsOnly: true }, { id: 'obi-default' }), false);
    assert.equal(presets.isWhole({ id: 'stoa', standaloneBar: true }, { id: 'stoa-ink' }), false);
    assert.equal(presets.switchesSubshell(true, 'orpheus', 'demo'), true);
    assert.equal(presets.switchesSubshell(true, 'demo', 'demo'), false);
    assert.equal(presets.switchesSubshell(false, 'orpheus', 'stoa'), false);
});
