import { InputError } from './codec.js';

const PREFIX = 'scene-shares/';
const SLOTS = 12;
const LIFETIME = 30 * 86400;
const prefix = id => PREFIX + id + '/';
const currentScene = (object, now) => object?.size > 0 && Number(object.customMetadata?.at) > now - LIFETIME;

async function slots(bucket, id) {
  const found = [];
  let cursor;
  do {
    const page = await bucket.list({ prefix: prefix(id), include: ['customMetadata'], cursor });
    found.push(...page.objects);
    if (found.length > SLOTS) throw new InputError('Scene storage unavailable', 503);
    cursor = page.truncated ? page.cursor : undefined;
  } while (cursor);
  return found;
}

export async function readScene(bucket, id, edition, now) {
  const slot = (await slots(bucket, id)).find(s => s.customMetadata?.edition === edition && currentScene(s, now));
  if (!slot) return null;
  const object = await bucket.get(slot.key);
  return currentScene(object, now) && object.customMetadata.edition === edition ? object : null;
}

// Slots are the only object keys an upload can claim, even if several devices
// race the last space. A retry keeps the original signature and expiry.
export async function writeScene(bucket, id, meta, bytes, now) {
  for (let attempt = 0; attempt <= SLOTS; attempt++) {
    const entries = await slots(bucket, id);
    const same = entries.find(s => s.customMetadata?.edition === meta.edition && currentScene(s, now));
    if (same) {
      if (same.customMetadata.sha !== meta.sha) throw new InputError('Scene edition already exists', 409);
      return false;
    }
    let i = 0;
    while (i < SLOTS && entries.some(s => s.key === prefix(id) + i && currentScene(s, now))) i++;
    if (i === SLOTS) throw new InputError('This card already has 12 shared editions', 429);
    const key = prefix(id) + i;
    const prior = entries.find(s => s.key === key);
    const onlyIf = prior ? { etagMatches: prior.etag } : { etagDoesNotMatch: '*' };
    if (await bucket.put(key, bytes, { onlyIf, customMetadata: meta })) return true;
  }
  throw new InputError('Scene editions changed concurrently', 409);
}

export async function purgeScenes(env, id, badgeId) {
  const entries = await slots(env.BUCKET, id);
  const keys = entries.filter(s => !badgeId || s.customMetadata?.badge === badgeId).map(s => s.key);
  if (keys.length) await env.BUCKET.delete(keys);
}

// Expiry is checked on every read. Reclaim bytes without a stale cron run
// deleting a slot its owner has already reused. A blank slot carries no metadata.
export async function expireScenes(env, now) {
  const bucket = env.BUCKET, progress = 'scene-cleanup.json';
  let cursor = (await (await bucket.get(progress))?.text()) || undefined;
  for (let pages = 0; pages < 12; pages++) {
    const page = await bucket.list({ prefix: PREFIX, include: ['customMetadata'], cursor, limit: 50 });
    for (const slot of page.objects) {
      if (slot.size && !currentScene(slot, now))
        await bucket.put(slot.key, new Uint8Array(), { onlyIf: { etagMatches: slot.etag } });
    }
    if (!page.truncated) {
      if (cursor) await bucket.delete(progress);
      return;
    }
    cursor = page.cursor;
  }
  await bucket.put(progress, cursor);
}
