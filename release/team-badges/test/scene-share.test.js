import test from 'node:test';
import assert from 'node:assert/strict';
import { base64, digest, verifyCode } from '../src/codec.js';
import worker from '../src/index.js';
import { call, code, eraseRequest, gateURL, keys, now, setup, sign } from './helpers.js';

// Two RGB posters. The gate bounds the container, the reader checks the scene in its pixels.
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAD8AAABYCAIAAADNzLhqAAAAcUlEQVR4nO3OQQ0AMAgAMUTMv1ZE7NGQXBV03mWjA1/aO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9s4CryYTrPVF6OcAAAAASUVORK5CYII=', 'base64');
const other = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAD8AAABYCAIAAADNzLhqAAAAcUlEQVR4nO3OQQ0AMAgAMUzMv1VE7NGQXBV03mWjA1/aO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9k57p73T3mnvtHfaO+2d9s4CzjxUpKVDKn8AAAAASUVORK5CYII=', 'base64');
const edition = 'a1'.repeat(12);
async function fixture() {
  const state = await setup(), { env, device, id } = state;
  const path = token => '/v1/scenes/' + id + '/' + token;
  async function headers(token = edition, body = png, at = now()) {
    const payload = new TextEncoder().encode([id, token, at, await digest(body)].join('\n'));
    return { 'Content-Type': 'application/octet-stream', 'X-Ryoku-Device': base64(device.raw),
      'X-Ryoku-Time': String(at), 'X-Ryoku-Signature': base64(await sign(device, 'ryoku-scene-share-v1', payload)) };
  }
  async function badge() {
    const badge = await code('RYB', state.owner, { device });
    assert.equal((await call(env, 'POST', '/v1/badges', badge)).status, 200);
    return (await verifyCode('RYB', badge, env)).id;
  }
  async function put(token = edition, body = png, overrides = {}) {
    return call(env, 'PUT', path(token), body, { ...await headers(token, body), ...overrides });
  }
  const get = (token = edition) => call(env, 'GET', path(token));
  return { ...state, badge, headers, put, get, path };
}

test('a badge holder can share a sealed edition without Accounts or an online card', async () => {
  const f = await fixture();
  await f.badge();
  const headers = await f.headers();
  const response = await f.put(edition, png, headers);
  assert.equal(response.status, 201);
  assert.deepEqual(await response.json(), { id: f.id, edition, sha: await digest(png) });
  assert.equal((await f.put()).status, 200);
  assert.equal((await f.put(edition, other)).status, 409);
  const received = await f.get();
  assert.equal(received.status, 200);
  assert.equal(received.headers.get('Cache-Control'), 'no-store');
  assert.equal(received.headers.get('X-Content-Type-Options'), 'nosniff');
  assert.match(received.headers.get('Content-Disposition'), /^attachment/);
  for (const [name, value] of Object.entries(headers)) assert.equal(received.headers.get(name), value);
  assert.deepEqual(Buffer.from(await received.arrayBuffer()), png);
  for (const path of ['/v1/scenes', f.path(''), f.path('1234'), f.path('bb'.repeat(12)), '/v1/cards/' + f.id])
    assert.equal((await call(f.env, 'GET', path)).status, 404);
  const url = gateURL(f.path(edition)).replace('cards.', 'team.');
  assert.equal((await worker.fetch(new Request(url), f.env)).status, 404);
});

test('Ember alone permits upload, Creator alone and unbound or restricted devices cannot publish', async t => {
  const f = await fixture();
  const auth = { accountId: 'account-1', cardId: f.id, active: false, reason: 'ember_required' };
  const requests = [];
  let offline = false;
  Object.assign(f.env, { ACCOUNTS_URL: 'https://accounts.example', CARD_GATE_AUDIENCE: 'demo', CARD_GATE_TOKEN: 'a'.repeat(38) });
  t.mock.method(globalThis, 'fetch', async (url, opts) => {
    requests.push([String(url), opts]);
    if (offline) throw new Error('offline');
    return Response.json(auth);
  });
  assert.equal((await f.put()).status, 403);
  const [[url, opts]] = requests;
  assert.equal(url, 'https://accounts.example/internal/cards/eligibility');
  assert.deepEqual(JSON.parse(opts.body), { cardId: f.id, action: 'scene-share' });
  assert.equal(opts.redirect, 'manual');
  assert.equal(opts.headers.Authorization, 'Bearer ' + f.env.CARD_GATE_TOKEN);
  assert.equal(opts.headers['X-Ryoku-Audience'], 'demo');
  auth.active = true;
  auth.reason = 'creator';
  assert.equal((await f.put()).status, 403);
  auth.reason = 'ember';
  auth.cardId = 'b'.repeat(16);
  assert.equal((await f.put()).status, 403);
  auth.cardId = f.id;
  await f.env.BUCKET.put('card-restrictions/account/account-1.json', '{"blocked":true}');
  assert.equal((await f.put()).status, 403);
  await f.env.BUCKET.delete('card-restrictions/account/account-1.json');
  assert.equal((await f.put()).status, 201);
  offline = true;
  assert.equal((await f.put('cc'.repeat(12))).status, 503);
  assert.equal((await f.get()).status, 200);
  await f.env.BUCKET.put('card-account-closures/account-1.json', '{}');
  assert.notEqual((await f.get()).status, 200);
});

test('invalid requests cannot upload, and file size and PNG bounds apply before storage', async () => {
  const f = await fixture();
  await f.badge();
  const signed = await f.headers(), stranger = await keys();
  for (const change of [{ 'X-Ryoku-Device': base64(stranger.raw) }, { 'X-Ryoku-Signature': '' },
    { 'X-Ryoku-Time': '0' + now() }, await f.headers(edition, png, now() - 601), await f.headers(edition, png, now() + 601),
    { 'Content-Length': '42' }, { 'Content-Type': 'image/png' }]) {
    assert.ok((await f.put(edition, png, change)).status >= 400);
  }
  assert.equal((await f.put(edition, png, { 'Content-Length': String(8 * 1024 * 1024 + 1) })).status, 413);
  assert.equal((await f.put('0'.repeat(24), png, signed)).status, 403);
  assert.equal((await f.put(edition, other, signed)).status, 403);
  const huge = Buffer.from(png); huge.writeUInt32BE(100000, 16);
  for (const body of [png.subarray(1), png.subarray(0, 33), huge, Buffer.concat([png, Buffer.from('trailing')])]) {
    assert.equal((await f.put(edition, body)).status, 400);
  }
  await f.env.BUCKET.put('card-restrictions/card/' + f.id + '.json', '{"blocked":true}');
  assert.equal((await f.put()).status, 403);
  assert.equal((await f.get()).status, 404);
});

test('the last slot cannot be double booked, and expiry releases capacity', async () => {
  const f = await fixture();
  await f.badge();
  const token = i => i.toString(16).padStart(24, '0');
  for (let i = 0; i < 11; i++) assert.equal((await f.put(token(i))).status, 201);
  const results = await Promise.all([f.put(token(11)), f.put(token(12))]);
  assert.deepEqual(results.map(r => r.status).sort(), [201, 429]);
  assert.equal((await f.put(token(0))).status, 200);
  const later = Date.now() + 31 * 86400 * 1000;
  await worker.scheduled({ scheduledTime: later }, f.env);
  assert.equal((await f.get(token(0))).status, 404);
  assert.equal((await f.put(token(13))).status, 201);
});

test('revocation and erasure remove the uploaded objects and prevent replay', async () => {
  for (const action of ['erase', 'revoke']) {
    const f = await fixture();
    const badge = await f.badge();
    assert.equal((await f.put()).status, 201);
    if (action === 'revoke') {
      assert.equal((await call(f.env, 'POST', '/v1/revoke', await code('RYX', f.owner, { id: badge }))).status, 200);
    } else {
      assert.equal((await call(f.env, 'POST', '/v1/cards/' + f.id + '/erase', JSON.stringify(await eraseRequest(f.device, f.id)), { 'Content-Type': 'application/json' })).status, 200);
    }
    assert.equal((await f.get()).status, 404);
    assert.ok((await f.put()).status >= 400);
    assert.equal([...f.env.BUCKET.data.values()].some(b => Buffer.from(b).equals(png)), false);
  }
});

test('losing a team badge keeps editions authorized through Ember available', async t => {
  const f = await fixture(), second = 'bb'.repeat(12);
  Object.assign(f.env, { ACCOUNTS_URL: 'https://accounts.example', CARD_GATE_AUDIENCE: 'demo', CARD_GATE_TOKEN: 'a'.repeat(38) });
  const auth = t.mock.method(globalThis, 'fetch', async () => Response.json({
    accountId: 'account-1', cardId: f.id, active: true, reason: 'ember',
  }));
  assert.equal((await f.put()).status, 201);
  const badge = await f.badge();
  assert.equal((await f.put(second, other)).status, 201);
  assert.equal(auth.mock.callCount(), 1);
  assert.equal((await call(f.env, 'POST', '/v1/revoke', await code('RYX', f.owner, { id: badge }))).status, 200);
  assert.equal((await f.get(second)).status, 404);
  assert.equal((await f.get()).status, 200);
  assert.equal(auth.mock.callCount(), 1);
});

test('expiry takes effect before cleanup and a new edition wins over stale slots', async t => {
  const f = await fixture(), second = 'bb'.repeat(12);
  await f.badge();
  assert.equal((await f.put()).status, 201);
  assert.equal((await f.put(second)).status, 201);
  const later = Date.now() + 31 * 86400 * 1000;
  t.mock.method(Date, 'now', () => later);
  assert.equal((await f.get(second)).status, 404);
  assert.equal((await f.put(second, other)).status, 201);
  assert.equal((await f.put(second, other)).status, 200);
  assert.deepEqual(Buffer.from(await (await f.get(second)).arrayBuffer()), other);
  await worker.scheduled({ scheduledTime: later }, f.env);
  assert.equal((await f.get(second)).status, 200);
});
