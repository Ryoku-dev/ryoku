import { cardEligibility } from './card-eligibility.js';
import { base64, cardId, digest, verifySignature } from './codec.js';
import { decode64, fail } from './inspection-protocol.js';
import { assertCardWriteAllowed } from './card-safety.js';
import { readCard } from './storage.js';
import { readScene, writeScene, purgeScenes } from './scene-storage.js';

const TYPE = 'application/octet-stream', CAP = 8 * 1024 * 1024;
const encoder = new TextEncoder();
const domain = 'ryoku-scene-share-v1';
const payload = (id, m) => encoder.encode([id, m.edition, m.at, m.sha].join('\n'));
const notFound = () => fail('Not found', 404);

// Hub re-encodes the poster as an 8-bit, non-interlaced RGB(A) PNG. Do
// not decode compressed pixels on the Worker or host ancillary attachments.
function checkPNG(bytes) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
  if (bytes.length < 58 || view.getUint32(0) !== 0x89504e47 || view.getUint32(4) !== 0x0d0a1a0a ||
      view.getUint32(8) !== 13 || view.getUint32(12) !== 0x49484452) fail('Invalid scene PNG');
  const w = view.getUint32(16), h = view.getUint32(20);
  if (!w || !h || w > 4096 || h > 4096 || w * h > 8388608 || bytes[24] !== 8 ||
      ![2, 6].includes(bytes[25]) || bytes[26] || bytes[27] || bytes[28]) fail('Invalid scene PNG dimensions or format');
  let offset = 33;
  for (let chunks = 0; chunks < 1024 && offset + 12 <= bytes.length; chunks++) {
    const n = view.getUint32(offset), type = view.getUint32(offset + 4);
    if (chunks && type === 0x49454e44 && n === 0 && offset + 12 === bytes.length && view.getUint32(offset + 8) === 0xae426082) return;
    if (!n || type !== 0x49444154) break;
    offset += n + 12;
  }
  fail('Invalid scene PNG chunks');
}

async function ember(env, id) {
  const identity = await cardEligibility(env, id, 'scene-share');
  if (!identity || identity.cardId !== id || identity.active !== true || identity.reason !== 'ember' || typeof identity.accountId !== 'string'
      || !/^[A-Za-z0-9_-]{1,128}$/.test(identity.accountId)) fail('Active Ember or a verified team badge required', 403);
  return identity.accountId;
}

async function available(env, id, meta) {
  const { erased } = await readCard(await env.BUCKET.get(`cards/${id}.json`));
  if (erased) { await purgeScenes(env, id); notFound(); }
  if (meta.badge && await env.BUCKET.head(`revoked/${meta.badge}.txt`)) {
    await purgeScenes(env, id, meta.badge);
    notFound();
  }
  await assertCardWriteAllowed(env, id, meta.account);
}

export async function putScene(request, env, id, edition, now, bodyBytes, inventory) {
  const meta = { edition, at: request.headers.get('X-Ryoku-Time'), device: request.headers.get('X-Ryoku-Device'),
    sig: request.headers.get('X-Ryoku-Signature') };
  if (!/^[1-9][0-9]{0,11}$/.test(meta.at) || Math.abs(Number(meta.at) - now) > 300) fail('Invalid scene timestamp');
  const device = decode64(meta.device, 32), signature = decode64(meta.sig, 64);
  if (await cardId(device) !== id) fail('Scene belongs to another device', 403);
  const bytes = await bodyBytes(request, TYPE, CAP);
  checkPNG(bytes);
  meta.sha = await digest(bytes);
  if (!await verifySignature(device, signature, domain, payload(id, meta))) fail('Invalid scene signature', 403);
  const badge = (await inventory(env)).active.find(b => b.cardId === id && base64(b.device) === meta.device);
  if (badge) meta.badge = badge.id;
  else meta.account = await ember(env, id);
  await available(env, id, meta);
  const created = await writeScene(env.BUCKET, id, meta, bytes, now);
  // A revocation or erasure could have completed while R2 accepted the upload.
  if (created) await available(env, id, meta);
  return Response.json({ id, edition, sha: meta.sha }, { status: created ? 201 : 200, headers: { 'Cache-Control': 'no-store' } });
}

export async function getScene(env, id, edition, now) {
  const object = await readScene(env.BUCKET, id, edition, now);
  if (!object || object.size > CAP) notFound();
  const m = object.customMetadata;
  await available(env, id, m);
  return new Response(object.body, { headers: {
    'Content-Type': TYPE, 'Content-Length': String(object.size), 'Content-Disposition': 'attachment; filename="Ryoku.ryokucard"',
    'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff',
    'X-Ryoku-Time': m.at, 'X-Ryoku-Device': m.device, 'X-Ryoku-Signature': m.sig,
  } });
}
