import { fail } from './inspection-protocol.js';

// Shared authenticated transport. Each caller enforces its own entitlement
// and consent rules, and no Account token is accepted from a scene upload.
export async function cardEligibility(env, cardId, action) {
  if (!env.ACCOUNTS_URL || !env.CARD_GATE_TOKEN || env.CARD_GATE_TOKEN.length < 32 || !env.CARD_GATE_AUDIENCE ||
      [env.INSPECTOR_WORKER_TOKEN, env.MIKA_REVIEW_TOKEN, env.OWNER_REVIEW_TOKEN, env.STAFF_REVIEW_TOKEN, env.DESIGN_SIGNER_TOKEN].includes(env.CARD_GATE_TOKEN)) fail('Eligibility authority unavailable', 503);
  let origin;
  try { origin = new URL(env.ACCOUNTS_URL); } catch { fail('Invalid eligibility authority', 503); }
  if (origin.protocol !== 'https:' || origin.pathname !== '/' || origin.search || origin.hash || origin.username || origin.password) fail('Invalid eligibility authority', 503);
  let response;
  try {
    response = await fetch(new URL('/internal/cards/eligibility', origin), {
      method: 'POST', redirect: 'manual', signal: AbortSignal.timeout(10000),
      headers: { Authorization: `Bearer ${env.CARD_GATE_TOKEN}`, 'X-Ryoku-Audience': env.CARD_GATE_AUDIENCE, 'Content-Type': 'application/json' },
      body: JSON.stringify({ cardId, action }),
    });
  } catch { fail('Eligibility authority unavailable', 503); }
  if (!response.ok) fail('Current Account binding required', response.status === 403 ? 403 : 503);
  try {
    const raw = await response.text();
    if (raw.length <= 4096) {
      const result = JSON.parse(raw);
      if (result && typeof result === 'object' && !Array.isArray(result)) return result;
    }
  } catch { /* invalid response */ }
  fail('Invalid eligibility response', 503);
}
