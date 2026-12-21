import test from 'node:test';
import assert from 'node:assert/strict';
import worker from '../src/index.js';
import { decodeCode } from '../src/codec.js';
import { call, code, gateURL, keys, setup } from './helpers.js';

async function publish(state, fields = {}) {
  const text = await code('RYB', fields.issuer === 2 ? state.mika : state.owner, { device: state.device, ...fields });
  const response = await call(state.env, 'POST', '/v1/badges', text);
  assert.equal(response.status, 200);
  return { text, ...(await response.json()) };
}
test('badge POST is idempotent, list paginates and filters corrupt or forged storage', async () => {
  const state = await setup(), expected = [];
  for (let i = 0; i < 5; i++) expected.push((await publish(state, { login: `member${i}`, role: 1 })).text);
  const first = await call(state.env, 'POST', '/v1/badges', expected[0]);
  assert.equal(first.status, 200);
  await state.env.BUCKET.put('badges/0000000000000000.txt', 'invalid');
  await state.env.BUCKET.put('badges/misnamed.txt', expected[0]);
  const forged = await code('RYB', await keys(), { device: state.device });
  assert.equal((await call(state.env, 'POST', '/v1/badges', forged)).status, 400);
  const response = await call(state.env, 'GET', '/v1/list');
  assert.equal(response.headers.get('Cache-Control'), 'public, max-age=60');
  const list = await response.json();
  assert.deepEqual(list.badges.sort(), expected.sort());
  assert.deepEqual(list.revoked, []);
  assert.equal(Object.hasOwn(list, 'designs'), false);
});

test('a v3 tester badge naming its program lists and revokes like v2', async () => {
  const state = await setup();
  const badge = await publish(state, { issuer: 2, role: 1, login: 'tester', program: 'Ryoku v2 Hyperion' });
  assert.equal(decodeCode('RYB', badge.text)[0], 3);
  assert.deepEqual((await (await call(state.env, 'GET', '/v1/list')).json()).badges, [badge.text]);
  const revoke = await code('RYX', state.mika, { id: badge.id, issuer: 2 });
  assert.equal((await call(state.env, 'POST', '/v1/revoke', revoke)).status, 200);
  assert.deepEqual((await (await call(state.env, 'GET', '/v1/list')).json()).revoked, [revoke]);
});

test('Mika cannot revoke owner badges or unknown ids, but can revoke Mika badges', async () => {
  const state = await setup(), ownerBadge = await publish(state), mikaBadge = await publish(state, { issuer: 2, role: 2 });
  for (const id of [ownerBadge.id, '00'.repeat(8)]) assert.equal((await call(state.env, 'POST', '/v1/revoke', await code('RYX', state.mika, { issuer: 2, id }))).status, 400);
  const revoke = await code('RYX', state.mika, { issuer: 2, id: mikaBadge.id });
  assert.equal((await call(state.env, 'POST', '/v1/revoke', revoke)).status, 200);
  assert.deepEqual((await (await call(state.env, 'GET', '/v1/list')).json()).revoked, [revoke]);
  await state.env.BUCKET.put(`revoked/${ownerBadge.id}.txt`, await code('RYX', state.mika, { issuer: 2, id: ownerBadge.id }));
  assert.deepEqual((await (await call(state.env, 'GET', '/v1/list')).json()).revoked, [revoke]);
});

test('rejects missing or oversize length before reading and caps dishonest streams', async () => {
  const state = await setup();
  for (const [path, type, cap] of [['/v1/badges', 'text/plain', 2400], ['/v1/revoke', 'text/plain', 2400]]) {
    for (const length of [undefined, String(cap + 1)]) {
      let read = false;
      const body = new ReadableStream({ pull() { read = true; throw new Error('Must not read'); } }, { highWaterMark: 0 });
      const response = await worker.fetch(new Request(gateURL(path), { method: 'POST', body, duplex: 'half', headers: { 'Content-Type': type, ...(length ? { 'Content-Length': length } : {}) } }), state.env);
      assert.equal(response.status, length ? 413 : 400);
      assert.equal(read, false);
    }
  }
  let cancelled = false;
  const body = new ReadableStream({ start(controller) { controller.enqueue(new Uint8Array(2401)); }, cancel() { cancelled = true; } });
  const response = await worker.fetch(new Request('https://team.ryoku.dev/v1/badges', { method: 'POST', body, duplex: 'half', headers: { 'Content-Type': 'text/plain', 'Content-Length': '1' } }), state.env);
  assert.equal(response.status, 413);
  assert.equal(cancelled, true);
  assert.equal((await call(state.env, 'POST', '/v1/badges', 'x', { 'Content-Type': 'text/plain; charset=utf-8' })).status, 415);
});

test('unknown paths, malformed identifiers, absent objects and HTTP are refused', async () => {
  const state = await setup();
  for (const path of ['/v1/nope', '/v1/badges', '/v1/revoke']) assert.equal((await call(state.env, 'GET', path)).status, 404);
  assert.equal((await worker.fetch(new Request('http://team.ryoku.dev/v1/list'), state.env)).status, 400);
});

test('Cache API receives list responses with a 60-second lifetime', async () => {
  const state = await setup(); await publish(state);
  const saved = new Map();
  const original = globalThis.caches;
  globalThis.caches = { default: { async match(request) { return saved.get(request.url)?.clone(); }, async put(request, response) { saved.set(request.url, response); } } };
  try {
    assert.equal((await call(state.env, 'GET', '/v1/list')).status, 200);
    assert.equal(saved.size, 1);
    state.env.BUCKET.list = () => { throw new Error('cache should be hit'); };
    assert.equal((await call(state.env, 'GET', '/v1/list')).headers.get('Cache-Control'), 'public, max-age=60');
  } finally { if (original === undefined) delete globalThis.caches; else globalThis.caches = original; }
});

test('every route of the removed card features answers 404', async () => {
  const state = await setup(), id = 'ab'.repeat(8), sha = 'cd'.repeat(32);
  const routes = [
    ['GET', `/v1/cards/${id}`], ['PUT', `/v1/cards/${id}`], ['DELETE', `/v1/cards/${id}`], ['POST', `/v1/cards/${id}/erase`], ['POST', '/v1/cards/batch'],
    ['GET', `/v1/cards/${id}/${sha}.jpg`], ['GET', `/v1/cards/${id}/${sha}.png`],
    ['PUT', `/v1/scenes/${id}/${'ef'.repeat(12)}`], ['GET', `/v1/scenes/${id}/${'ef'.repeat(12)}`],
    ['POST', '/v1/submissions'], ['GET', '/v1/submissions/x'], ['GET', `/v1/published-designs/${id}`],
    ['POST', '/v1/card-reports'], ['GET', '/v1/card-safety'], ['GET', '/v1/review/submissions'], ['POST', '/v1/design-revocations'],
    ['POST', '/v1/designs'], ['POST', '/v1/designs/retire'], ['PUT', `/v1/pending/${sha}`], ['GET', `/v1/pending/${sha}.zip`], ['GET', `/v1/packs/${sha}.zip`],
    ['POST', '/internal/badges/holder'], ['POST', '/internal/inspection/claim'],
  ];
  for (const [method, path] of routes) assert.equal((await call(state.env, method, path, method === 'GET' || method === 'DELETE' ? undefined : '{}', { 'Content-Type': 'application/json' })).status, 404, `${method} ${path}`);
});
