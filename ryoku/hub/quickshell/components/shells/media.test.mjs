import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
const source = readFileSync(new URL('./media.js', import.meta.url), 'utf8').replace('.pragma library', '');
const media = vm.createContext({});
vm.runInContext(source, media);
const plain = x => JSON.parse(JSON.stringify(x));
const item = {id:'demo',screenshots:['full.png'],previews:[{kind:'bar',id:'demo',screenshots:['bar.png']},{kind:'dock',id:'demo-dock',screenshots:['dock.png']}]};
test('full and bar galleries select their own real screenshots', () => {
    assert.deepEqual(plain(media.screenshots(item, 'subshells')), ['full.png']);
    assert.deepEqual(plain(media.screenshots(item, 'bar')), ['bar.png']);
});
test('component galleries match both the kind and design identity', () => {
    const groups = media.groups([item]);
    assert.deepEqual(plain(media.component(groups, 'dock', 'demo-dock')), ['dock.png']);
    assert.deepEqual(plain(media.component(groups, 'launcher', 'demo-dock')), []);
    assert.deepEqual(plain(media.screenshots(null, 'bar')), []);
});
