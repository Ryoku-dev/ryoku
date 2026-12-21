import { InputError, verifyCode } from './codec.js';
import { objects, reserveBadge } from './storage.js';
import { servedOn } from './hosts.js';

const TEXT_CAP = 2400; // At most 600 characters, including Unicode whitespace.
const json = (value, status = 200, headers = {}) => new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store', ...headers } });
const fail = (message, status = 400) => { throw new InputError(message, status); };

const inventoryMemos = new WeakMap();
function inventoryMemo(env) {
  let memo = inventoryMemos.get(env.BUCKET);
  if (!memo || memo.owner !== env.OWNER_KEY || memo.mika !== env.MIKA_KEY) {
    memo = { owner: env.OWNER_KEY, mika: env.MIKA_KEY, data: null, loaded: 0, pending: null };
    inventoryMemos.set(env.BUCKET, memo);
  }
  return memo;
}
async function inventory(env) {
  const memo = inventoryMemo(env);
  if (memo.pending) return memo.pending;
  if (memo.data && Date.now() - memo.loaded < 30_000) return memo.data;
  memo.pending = loadInventory(env).then(data => {
    memo.data = data;
    memo.loaded = Date.now();
    return data;
  }).finally(() => { memo.pending = null; });
  return memo.pending;
}
async function refreshInventory(env, request) {
  const memo = inventoryMemo(env);
  if (memo.pending) await memo.pending;
  memo.data = null;
  memo.loaded = 0;
  await inventory(env);
  await deleteReadCache(request, ['/v1/list']);
}
async function cachedResponse(request, ctx, produce) {
  const url = new URL(request.url);
  const cache = globalThis.caches?.default;
  const key = new Request(`${url.origin}${url.pathname}`, { method: 'GET' });
  if (cache) { const hit = await cache.match(key); if (hit) return hit; }
  const response = await produce();
  if (response.status !== 200 && response.status !== 404) return response;
  response.headers.set('Cache-Control', 'public, max-age=60');
  if (cache) {
    const pending = cache.put(key, response.clone());
    if (ctx?.waitUntil) ctx.waitUntil(pending); else await pending;
  }
  return response;
}
async function deleteReadCache(request, paths) {
  const cache = globalThis.caches?.default;
  if (typeof cache?.delete !== 'function') return;
  const origin = new URL(request.url).origin;
  await Promise.all(paths.map(path => cache.delete(new Request(`${origin}${path}`, { method: 'GET' }))));
}

async function bodyBytes(request, type, cap) {
  if (request.headers.get('Content-Type') !== type) fail(`Expected ${type}`, 415);
  const length = request.headers.get('Content-Length');
  if (length === null || !/^(0|[1-9][0-9]*)$/.test(length)) fail('Missing or invalid Content-Length');
  const expected = Number(length);
  if (!Number.isSafeInteger(expected) || expected > cap) fail('Body too large', 413);
  const reader = request.body?.getReader();
  if (!reader) { if (expected) fail('Missing body'); return new Uint8Array(); }
  const chunks = [];
  let total = 0;
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    total += value.length;
    if (total > cap) { await reader.cancel(); fail('Body too large', 413); }
    if (total > expected) { await reader.cancel(); fail('Content-Length mismatch'); }
    chunks.push(value);
  }
  if (total !== expected) fail('Content-Length mismatch');
  const bytes = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
  return bytes;
}
async function textBody(request) {
  const bytes = await bodyBytes(request, 'text/plain', TEXT_CAP);
  try { return new TextDecoder('utf-8', { fatal: true }).decode(bytes); } catch { fail('Invalid UTF-8'); }
}
async function parseStoredCode(bucket, key, kind, env) {
  const object = await bucket.get(key);
  if (!object) return null;
  try { return await verifyCode(kind, await object.text(), env); } catch { return null; }
}
async function loadInventory(env) {
  const badges = [], revoked = [];
  for await (const object of objects(env.BUCKET, 'badges/')) {
    if (!/^badges\/[0-9a-f]{16}\.txt$/.test(object.key)) continue;
    const badge = await parseStoredCode(env.BUCKET, object.key, 'RYB', env);
    if (badge && object.key === `badges/${badge.id}.txt`) badges.push(badge);
  }
  const badgeById = new Map(badges.map(b => [b.id, b]));
  for await (const object of objects(env.BUCKET, 'revoked/')) {
    if (!/^revoked\/[0-9a-f]{16}\.txt$/.test(object.key)) continue;
    const revocation = await parseStoredCode(env.BUCKET, object.key, 'RYX', env);
    if (revocation && object.key === `revoked/${revocation.id}.txt` && (revocation.issuer === 1 || badgeById.get(revocation.id)?.issuer === 2)) revoked.push(revocation);
  }
  const revokedIds = new Set(revoked.map(r => r.id));
  return { badges, revoked, active: badges.filter(b => !revokedIds.has(b.id)) };
}
async function limited(request, limiter) {
  if (typeof limiter?.limit !== 'function') return false;
  return !(await limiter.limit({ key: request.headers.get('CF-Connecting-IP') || 'unknown' })).success;
}
async function route(request, env, ctx) {
  const url = new URL(request.url), path = url.pathname, method = request.method;
  if (url.protocol !== 'https:') fail('HTTPS required');
  if (!servedOn(url.hostname)) return json({ error: 'Not found' }, 404);
  if (await limited(request, method === 'GET' || method === 'HEAD' ? env.READ_LIMITER : env.WRITE_LIMITER)) return json({ error: 'Rate limit exceeded' }, 429, { 'Retry-After': '60' });
  if (method === 'GET' && path === '/v1/list') return cachedResponse(request, ctx, async () => {
    const data = await inventory(env);
    return json({ v: 1, badges: data.badges.map(b => b.code), revoked: data.revoked.map(r => r.code) });
  });
  if (method === 'POST' && path === '/v1/badges') {
    const badge = await verifyCode('RYB', await textBody(request), env);
    if (!await env.BUCKET.head(`badges/${badge.id}.txt`)) await reserveBadge(env, badge, (await inventory(env)).active);
    await env.BUCKET.put(`badges/${badge.id}.txt`, badge.code);
    await refreshInventory(env, request);
    return json({ id: badge.id });
  }
  if (method === 'POST' && path === '/v1/revoke') {
    const revoke = await verifyCode('RYX', await textBody(request), env);
    const badge = await parseStoredCode(env.BUCKET, `badges/${revoke.id}.txt`, 'RYB', env);
    if (revoke.issuer === 2 && (!badge || badge.issuer !== 2)) fail('Mika may only revoke Mika badges');
    const existing = await parseStoredCode(env.BUCKET, `revoked/${revoke.id}.txt`, 'RYX', env);
    if (!existing || (existing.issuer !== 1 && revoke.issuer === 1) || (existing.issuer === revoke.issuer && revoke.day >= existing.day)) {
      await env.BUCKET.put(`revoked/${revoke.id}.txt`, revoke.code);
    }
    await refreshInventory(env, request);
    return json({ id: revoke.id });
  }
  return json({ error: 'Not found' }, 404);
}
export default {
  async fetch(request, env, ctx) {
    try { return await route(request, env, ctx); }
    catch (error) { return json({ error: error instanceof InputError ? error.message : 'Request could not be processed' }, error instanceof InputError ? error.status : 400); }
  },
};
