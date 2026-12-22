import test from 'node:test';
import assert from 'node:assert/strict';
import { verifyCode } from '../src/codec.js';
import { call, code, setup } from './helpers.js';

function countReads(bucket) {
  const counts = { list: 0 };
  const list = bucket.list.bind(bucket);
  bucket.list = async options => { counts.list++; return list(options); };
  return counts;
}

async function publish(state) {
  const text = await code('RYB', state.owner, { device: state.device });
  assert.equal((await call(state.env, 'POST', '/v1/badges', text)).status, 200);
  return text;
}

test('initial concurrent reads share one in-flight inventory load', async () => {
  const state = await setup(), counts = countReads(state.env.BUCKET);
  const responses = await Promise.all(Array.from({ length: 12 }, () => call(state.env, 'GET', '/v1/list')));
  assert.ok(responses.every(response => response.status === 200));
  assert.equal(counts.list, 2);
});

test('per-client rate limits use separate read and write bindings and return JSON 429', async () => {
  const state = await setup(), seen = [];
  function limiter(limit, name) {
    const counts = new Map();
    return { async limit({ key }) {
      seen.push([name, key]);
      const count = (counts.get(key) || 0) + 1;
      counts.set(key, count);
      return { success: count <= limit };
    } };
  }
  state.env.READ_LIMITER = limiter(120, 'read');
  state.env.WRITE_LIMITER = limiter(20, 'write');
  const headers = { 'CF-Connecting-IP': '192.0.2.7' };
  for (let i = 0; i < 120; i++) assert.equal((await call(state.env, 'GET', '/missing', undefined, headers)).status, 404);
  const blocked = await call(state.env, 'GET', '/missing', undefined, headers);
  assert.equal(blocked.status, 429);
  assert.deepEqual(await blocked.json(), { error: 'Rate limit exceeded' });
  assert.equal(blocked.headers.get('Retry-After'), '60');
  for (let i = 0; i < 20; i++) assert.equal((await call(state.env, 'POST', '/missing', undefined, headers)).status, 404);
  assert.equal((await call(state.env, 'POST', '/missing', undefined, headers)).status, 429);
  assert.equal((await call(state.env, 'GET', '/missing', undefined, { 'CF-Connecting-IP': '192.0.2.8' })).status, 404);
  assert.equal((await call(state.env, 'GET', '/missing')).status, 404);
  assert.deepEqual(seen.at(-1), ['read', 'unknown']);
  assert.ok(seen.some(([name, key]) => name === 'write' && key === '192.0.2.7'));
});

test('accepted badge and revocation writes refresh inventory and invalidate public caches', async () => {
  const state = await setup(), original = globalThis.caches, saved = new Map();
  globalThis.caches = { default: {
    async match(request) { return saved.get(request.url)?.clone(); },
    async put(request, response) { saved.set(request.url, response); },
    async delete(request) { return saved.delete(request.url); },
  } };
  const list = async () => (await call(state.env, 'GET', '/v1/list?fresh=1')).json();
  try {
    assert.deepEqual((await list()).badges, []);
    const badgeCode = await publish(state);
    const badge = await verifyCode('RYB', badgeCode, state.env);
    assert.deepEqual((await list()).badges, [badgeCode]);
    saved.set('https://team.ryoku.dev/v1/list', new Response(JSON.stringify({ v: 1, badges: [], revoked: [] })));
    assert.equal((await call(state.env, 'POST', '/v1/badges', badgeCode)).status, 200);
    assert.deepEqual((await list()).badges, [badgeCode]);
    const revocation = await code('RYX', state.owner, { id: badge.id });
    assert.equal((await call(state.env, 'POST', '/v1/revoke', revocation)).status, 200);
    const revokedList = await list();
    assert.deepEqual(revokedList.revoked, [revocation]);
    saved.set('https://team.ryoku.dev/v1/list', new Response(JSON.stringify({ v: 1, badges: [], revoked: [] })));
    assert.equal((await call(state.env, 'POST', '/v1/revoke', revocation)).status, 200);
    assert.deepEqual((await list()).revoked, [revocation]);
  } finally { if (original === undefined) delete globalThis.caches; else globalThis.caches = original; }
});
