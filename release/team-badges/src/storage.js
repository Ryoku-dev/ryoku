import { InputError, verifyCode } from './codec.js';

const ATTEMPTS = 8;
const condition = object => object ? { etagMatches: object.etag } : { etagDoesNotMatch: '*' };
const conflict = message => { throw new InputError(message, 409); };

export async function* objects(bucket, prefix) {
  let cursor;
  do {
    const page = await bucket.list({ prefix, ...(cursor ? { cursor } : {}) });
    for (const object of page.objects) yield object;
    cursor = page.truncated ? page.cursor : undefined;
    if (page.truncated && !cursor) throw new Error('Invalid storage pagination');
  } while (cursor);
}
export async function reserveBadge(env, badge, initialActive) {
  const key = `logins/${badge.login.toLowerCase()}.json`;
  for (let attempt = 0; attempt < ATTEMPTS; attempt++) {
    const stored = await env.BUCKET.get(key);
    const ids = stored ? JSON.parse(await stored.text()) : initialActive.filter(b => b.login.toLowerCase() === badge.login.toLowerCase()).map(b => b.id);
    if (ids.includes(badge.id)) return;
    const active = [];
    for (const id of ids) {
      const revoked = await env.BUCKET.get(`revoked/${id}.txt`);
      let valid = false;
      if (revoked) {
        try {
          const revocation = await verifyCode('RYX', await revoked.text(), env);
          const original = await env.BUCKET.get(`badges/${id}.txt`);
          const issuer = original ? (await verifyCode('RYB', await original.text(), env)).issuer : null;
          valid = revocation.id === id && (revocation.issuer === 1 || issuer === 2);
        } catch { /* Corrupt revocations must not release a badge slot. */ }
      }
      if (!valid) active.push(id);
    }
    if (active.length >= 8) conflict('Login already has eight active badges');
    if (await env.BUCKET.put(key, JSON.stringify([...active, badge.id]), { onlyIf: condition(stored) })) return;
  }
  conflict('Badge registration changed concurrently');
}
