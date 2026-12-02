import { InputError, base64, unbase64 } from './codec.js';

// The Accounts service asks whether a linked machine holds an active team badge: that is how a
// Ryoku Account gets Creator for free. It authenticates with the same bridge credentials as the
// account closure, and the answer comes from the verified badge inventory the batch pull uses.
const ROLES = ['', 'tester', 'contributor', 'nixos', 'core', 'founder'];
const fail = (message, status = 400) => { throw new InputError(message, status); };
const bearer = request => /^Bearer ([^\s]+)$/.exec(request.headers.get('Authorization') || '')?.[1];

async function sameSecret(supplied, secret) {
  // hashing first gives equal lengths, so the comparison time says nothing about the secret
  const [left, right] = await Promise.all([supplied, secret].map(async text => new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)))));
  let difference = 0;
  for (let i = 0; i < left.length; i++) difference |= left[i] ^ right[i];
  return difference === 0;
}

export async function assertAccountBridge(request, env) {
  const secret = env.CARD_GATE_TOKEN, audience = env.CARD_GATE_AUDIENCE;
  if (typeof secret !== 'string' || secret.length < 32 || typeof audience !== 'string' || !audience) fail('Service authority unavailable', 503);
  if ([env.INSPECTOR_WORKER_TOKEN, env.MIKA_REVIEW_TOKEN, env.OWNER_REVIEW_TOKEN, env.DESIGN_SIGNER_TOKEN, env.CARD_GATE_TOKEN].filter(Boolean).filter(t => t === secret).length !== 1) fail('Service credentials must be distinct', 503);
  const supplied = bearer(request), suppliedAudience = request.headers.get('X-Ryoku-Audience');
  // both comparisons always run, so a wrong audience and a wrong token take the same time
  const [token, scope] = await Promise.all([sameSecret(supplied ?? '', secret), sameSecret(suppliedAudience ?? '', audience)]);
  if (!supplied || suppliedAudience === null || !token || !scope) fail('Service authentication required', 401);
}

export function badgeHolder(input, active) {
  if (!input || typeof input !== 'object' || Array.isArray(input) || Object.keys(input).length !== 1 || typeof input.device !== 'string') fail('Invalid badge holder lookup');
  let device;
  try { device = unbase64(input.device); } catch { fail('Invalid device key'); }
  if (device.length !== 32) fail('Invalid device key');
  const key = base64(device);
  // a machine re-badged under a higher role keeps answering with the highest one it holds
  const badge = active.filter(b => base64(b.device) === key).sort((a, b) => b.role - a.role)[0];
  return badge ? { active: true, role: ROLES[badge.role], login: badge.login } : { active: false };
}
