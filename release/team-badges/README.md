# Team badges gate

Cloudflare Worker for `https://team.ryoku.dev`. It publishes machine-bound Ed25519 badges and their revocations, and nothing else. Public issuer keys are in `wrangler.jsonc`; no issuer private key belongs in the Worker. Badges are assigned and managed in Ryoku Centre's Team page.

## Layout

- `src/codec.js`: Crockford text encoding, request CRC, and signed-code verification (badge v2 and v3, revocation).
- `src/index.js`: the three routes, bounded streaming reads, rate limits, the 30-second badge inventory memo and the 60-second Cache API response for the list.
- `src/hosts.js`: the hostname rule.
- `src/storage.js`: paginated R2 listing and the eight-badges-per-login reservation.
- `test/*.test.js`: Node WebCrypto tests using fresh test-only signing keys, plus `test/vectors.json` for the Go cross-language vectors.
- `wrangler.jsonc`: the custom domain, public keys, the `BUCKET` binding to `ryoku-team`, the rate limiters and the migration that deleted the old inspection queue.

R2 keys in use: `badges/<id>.txt`, `revoked/<id>.txt` and `logins/<lowercase-login>.json`. Revoked badges stay in the list beside their signed revocations so clients can verify the history.

## Hostname

`team.ryoku.dev` serves `GET /v1/list`, `POST /v1/badges` and `POST /v1/revoke`. Every other path, and every other hostname (`cards.ryoku.dev` included), answers JSON 404. `localhost`, `127.0.0.1`, `[::1]` and `*.workers.dev` previews serve the same three routes so local development needs one origin.

## Badge codes

A badge (`RYB-...`) is Crockford base32 over its bytes, and its id is the first eight bytes of SHA-256 over all of them, in hex. Version 2 is `2 | issuer | role | device (32) | day u16 | login length u8 | login | signature (64)`: issuer 1 is the owner and 2 is Mika, who may sign roles 1 (tester) and 2 (contributor) only, and the signature covers everything before it as `ryoku-badge-v2` NUL payload. Version 3 adds the program a tester round tested after the login, `3 | issuer | role | device | day | login length | login | program length u8 | program | signature`, signed as `ryoku-badge-v3`, so changing the program breaks the signature. A program is 1 to 40 ASCII characters matching `^[A-Za-z0-9](?:[A-Za-z0-9 .+-]{0,38}[A-Za-z0-9])?$` with no two spaces in a row; `ryoku-hub` applies the same rule (`badgeProgramValid` in `ryoku/hub/backend/badgecodes.go`) and refuses to sign anything else. `verifyCode('RYB', ...)` returns it as `program`; a v2 badge returns none (`ryoku-hub` reads every v2 tester badge as Ryoku v2 Hyperion, the version the first tester round tested). Only badges have a version 3: requests and revocations stay version 2, and any other version gets 400 `Unsupported code version`. `POST /v1/badges` and the list take either version. Deploy the Worker before Mika issues version 3 codes: an older gate refuses them with 400 `Unsupported code version`.

## Local test

Requires Node 20+ and Wrangler. Run `npm test` in this directory. Tests do not contact Cloudflare. `test/vectors.json` is written by `go test -run TestWriteVectors . -args -write-vectors` in `ryoku/hub/backend`; this gate checks its `request`, `badge` and `revoke` entries (`{ "kind": "badge", "text": "RYB-...", "valid": true }`, with optional `ownerKey` / `mikaKey`) and ignores the other kinds.

For local R2 simulation, run in this directory:

```sh
npx wrangler dev --local --local-protocol https
curl -k https://127.0.0.1:8787/v1/list
```

Use `--var OWNER_KEY:<test-public-key>` and `--var MIKA_KEY:<test-public-key>` to exercise writes with throwaway test keys. Local requests must use HTTPS too. Never pass real private keys to Wrangler. Stop Wrangler when finished.

## Deploy

An authorized operator deploys from this directory with `wrangler deploy`. The bucket `ryoku-team` already exists. The route is the custom domain `team.ryoku.dev`, never a zone route: a same-zone Worker can only `fetch` a custom domain. `workers.dev` is disabled. Check that the configured issuer public keys match the actual issuers before deployment. Never deploy a staging or smoke-test configuration against the `ryoku-team` bucket.

The migration `remove-inspection-queue-v2` deletes the `InspectionQueue` Durable Object class, and with it every submission, review and inspection record it stored. That is intended. Deploying also drops the `cards.ryoku.dev` custom domain from this Worker and the daily cron.

Configuration: `wrangler.jsonc` vars `OWNER_KEY` and `MIKA_KEY` (public keys). `keep_vars` is on, so a deploy keeps dashboard vars.

## API

```sh
curl --fail https://team.ryoku.dev/v1/list
```

returns `{ "v": 1, "badges": ["RYB-..."], "revoked": ["RYX-..."] }`, cached for 60 seconds. Listings paginate through all stored objects and cryptographically filter invalid entries. Consumers must verify the codes and apply revocations themselves. Older gates also returned `designs`; the hub treats a missing `designs` as empty.

Each isolate memoizes the verified inventory for 30 seconds and shares any in-flight refresh. Accepted badge and revocation writes refresh the local memo and purge the list's cache entry at once. Other isolates can take up to 30 seconds to observe a revocation, and an already-cached list can remain visible for its 60-second lifetime.

Workers rate-limit bindings allow approximately 120 reads and 20 writes per minute per `CF-Connecting-IP`, independently in each Cloudflare location. Exceeded limits return JSON 429 with `Retry-After: 60`. Requests without that header share the `unknown` key, which also covers local development. The limiter is skipped when its binding is absent, so Node tests run without it. Namespace IDs `2026111501` and `2026111502` must remain unique within the Cloudflare account.

| Write | Exact Content-Type | Limit |
| --- | --- | --- |
| `POST /v1/badges`, `POST /v1/revoke` | `text/plain` | 600 characters (2,400-byte streaming ceiling) |

Every write needs an explicit `Content-Length`; chunked-only uploads are rejected before consuming their bodies. A revocation signed by Mika only revokes Mika badges. A login holds at most eight active badges; revoking one frees a slot.

## Bot Fight Mode stays off

The ryoku.dev zone's Bot Fight Mode is off. It challenged Ryoku's own Go client (`Go-http-client`) from some networks with a browser page, so list pulls failed; on the Free plan it can't be skipped for one hostname. The Worker does its own checking: signatures on every write, rate limiters, and size caps.
