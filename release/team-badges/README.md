# Team badges gate

Cloudflare Worker for `https://cards.ryoku.dev` and `https://team.ryoku.dev` (see Hostnames). It publishes machine-bound Ed25519 badges, revocations, approved card designs, and device-signed system-card records for anyone who turns live cards on. Public issuer keys are in `wrangler.jsonc`; no issuer private key belongs in the Worker. The inspection routes add Account-authenticated intake and separately scoped inspector/reviewer credentials.

## Layout

- `src/codec.js`: Crockford text encoding, request CRC, signed-code (badge v2 and v3, revocation and design approval), card (classic v2, styled v3 and worded v4, with the style allowlist and the words rule), card-delete, design-retirement and holder-proof verification, upload authorization, JPEG frame limits.
- `src/index.js`: HTTPS routes, bounded streaming reads, rate limits, the 60-second Cache API response for the list, and the daily cleanup entry point.
- `src/hosts.js`: which hostname serves which route.
- `src/badge-holder.js`: the Account bridge's authentication and the badge holder lookup behind team Creator.
- `src/storage.js`: conditional R2 writes for badges, designs and their retirements, card records, the card index and badge holders' early-refresh counters, plus the cleanups (90-day expiry, styled or worded records without an active badge).
- `src/inspection-protocol.js`: detached canonical device manifests, inspector certificates and restricted design approval v3 envelopes
- `src/inspection-queue.js`: one Durable Object for private admission, immutable R2 objects, leases, review claims, decisions and design withdrawals
- `test/*.test.js`: Node WebCrypto tests using fresh test-only signing keys. Optional `test/vectors.json` runs Go cross-language vectors too.
- `wrangler.jsonc`: both custom domains, public keys, the submission audience, `BUCKET` binding to `ryoku-team`, rate limiters, the cleanup cron, the card limits and the holders' early refreshes.

R2 keys: `badges/<id>.txt`, `revoked/<id>.txt`, `designs/<lowercase-login>.txt`, `design-retirements/<lowercase-login>.json`, `cards/<fp>.json`, `cards/<fp>/<uuid>/<sha>.jpg`, `cards/index.json`, `holders/<badge id>.json`, `pending/<sha>.zip`, `packs/<sha>.zip`. Publishing a legacy design copies its authenticated pending pack into `packs/`. Pending reads now need an issuer-signed GET proof, they are not public. Private candidate originals and outputs use `private-inspection/<job-id>/...`, and exact-hash withdrawals use `design-revocations/<sha>.json`. These prefixes must never be exposed through a public R2 bucket or custom domain. Replacing a card picture deletes the old object. Revoked badges remain in the list alongside the signed revocations so clients can verify the history.

## Hostnames

| Hostname | Serves |
| --- | --- |
| `cards.ryoku.dev` | Everyone's live cards (`/v1/cards/<fp>`, its pictures, posters and erase, `/v1/cards/batch`), `/v1/submissions`, `/v1/published-designs`, `/v1/card-reports`, `/v1/card-safety`, `/v1/review/...`, `/v1/design-revocations`, the inspector's `/internal/inspection/...`, the Account service's `/internal/inspection/cards/delete` and `/internal/badges/holder` |
| `team.ryoku.dev` | Org members holding signed badge certificates: `/v1/list`, `/v1/badges`, `/v1/revoke`, `/v1/designs`, `/v1/designs/retire`, `/v1/pending/...`, `/v1/packs/...`, plus the legacy live-card routes below |

A route asked on the other hostname answers JSON 404, and so does every route on any other hostname. `localhost`, `127.0.0.1`, `[::1]` and `*.workers.dev` previews serve both sets, so local development needs one origin. Both hostnames are one Worker with one bucket, Durable Object and set of secrets: card pulls and writes read the badge inventory to mark a friend's card verified and to admit styled and worded records, so a batch on `cards.ryoku.dev` still returns `badges` and `designs`.

Legacy live-card routes: released clients pull and publish live cards on `team.ryoku.dev`, so that host still serves exactly the card routes the Nov 18 gate had there: `POST /v1/cards/batch`, `GET`/`PUT`/`DELETE /v1/cards/<fp>` and `GET /v1/cards/<fp>/<sha>.jpg`. Everything newer (erase, `.png` posters, submissions, published designs, card reports and safety, review, design revocations and the inspector routes) is `cards.ryoku.dev` only. Remove the legacy set (`LEGACY_TEAM_CARD_ROUTE` in `src/hosts.js`) once the release carrying `cardsURL()` has reached users.

## Badge codes

A badge (`RYB-...`) is Crockford base32 over its bytes, and its id is the first eight bytes of SHA-256 over all of them, in hex. Version 2 is `2 | issuer | role | device (32) | day u16 | login length u8 | login | signature (64)`: issuer 1 is the owner and 2 is Mika, who may sign roles 1 (tester) and 2 (contributor) only, and the signature covers everything before it as `ryoku-badge-v2` NUL payload. Version 3 adds the program a tester round tested after the login, `3 | issuer | role | device | day | login length | login | program length u8 | program | signature`, signed as `ryoku-badge-v3`, so changing the program breaks the signature. A program is 1 to 40 ASCII characters matching `^[A-Za-z0-9](?:[A-Za-z0-9 .+-]{0,38}[A-Za-z0-9])?$` with no two spaces in a row; `ryoku-hub` applies the same rule (`badgeProgramValid` in `ryoku/hub/backend/badgecodes.go`) and refuses to sign anything else. `verifyCode('RYB', ...)` returns it as `program`; a v2 badge returns none (`ryoku-hub` reads every v2 tester badge as Ryoku v2 Hyperion, the version the first tester round tested). Only badges have a version 3: requests, revocations and design approvals stay version 2, and any other version gets 400 `Unsupported code version`. Every route that takes a badge (`POST /v1/badges`, the list, revocations, card records, holder proofs, design approvals) takes either version. Deploy the Worker before Mika issues version 3 codes: an older gate refuses them with 400 `Unsupported code version`.

## Local test

Requires Node 20+ and Wrangler. From the repository root:

```sh
node --test release/team-badges/test/*.test.js
```

Or run `npm test` in this directory. Tests do not contact Cloudflare. Optional vector files are an array (or `{ "vectors": [...] }`) of `{ "kind": "RYB", "text": "RYB-...", "valid": true }` entries. Kinds also accept `request`, `badge`, `revoke`, `design`, `card`, `deviceCard`, `cardDelete`, `pullHolder`, `upload`, and `styleOwners`. Signature vectors may provide `ownerKey` / `mikaKey` (or `OWNER_KEY` / `MIKA_KEY`); a valid badge vector's `program` must match the one its code carries, and one without `program` must carry none; card vectors (v2, v3 and v4) supply `record`, `deviceKey`; device card vectors supply only `record` (it carries its own `device`); card delete vectors supply `id`, `at`, `sig`, `deviceKey`, `now`; holder vectors supply `holder`, `cards`, `now`; the one `styleOwners` vector supplies `owners`, ryoku-hub's style owner table; upload vectors supply `header`, `method`, `path`, `sha`, `now`. Absent keys use the production public keys. `go test -run TestWriteVectors . -args -write-vectors` in `ryoku/hub/backend` rewrites `test/vectors.json`.

For local R2 simulation, run in this directory:

```sh
npx wrangler dev --local --local-protocol https
curl -k https://127.0.0.1:8787/v1/list
```

Use `--var OWNER_KEY:<test-public-key>` and `--var MIKA_KEY:<test-public-key>` to exercise writes with throwaway test keys. Local requests must use HTTPS too. Never pass real private keys to Wrangler. Stop Wrangler when finished.

## Deploy

An authorized operator provisions the bucket once, then deploys from this directory:

```sh
wrangler r2 bucket create ryoku-team
wrangler deploy
```

The routes are the custom domains `cards.ryoku.dev` and `team.ryoku.dev`, never zone routes: a same-zone Worker such as Accounts can only `fetch` a custom domain. `workers.dev` is disabled. Check that the configured issuer public keys match the actual issuers before deployment. Never deploy a staging or smoke-test configuration against the `ryoku-team` bucket.

Deploy the split in this order, each step only once the one before answers:

1. This Worker, with both hostnames.
2. `ryoku-hub` clients, which send card routes to `cards.ryoku.dev` (`RYOKU_CARDS_URL`) and badge routes to `team.ryoku.dev` (`RYOKU_TEAM_URL`).
3. The inspector supervisor's `gateOrigin` and `audience`, and the reviewer's `--gate`, all `https://cards.ryoku.dev`.
4. The account site, built with `NUXT_PUBLIC_CARD_GATE_BASE=https://cards.ryoku.dev`.
5. The Accounts Worker's `CARD_GATE_URL`, `https://cards.ryoku.dev`.

Production configuration:

| Where | Names |
| --- | --- |
| `wrangler.jsonc` vars | `OWNER_KEY`, `MIKA_KEY`, `CARD_LIMIT`, `PULL_SECONDS`, `HOLDER_REFRESHES`, `SUBMISSION_AUDIENCE` |
| Secrets (`wrangler secret put`) | `CARD_GATE_TOKEN`, `INSPECTOR_WORKER_TOKEN`, `MIKA_REVIEW_TOKEN`, `OWNER_REVIEW_TOKEN`, `STAFF_REVIEW_TOKEN`, optional `DESIGN_SIGNER_TOKEN` |
| Dashboard vars | `ACCOUNTS_URL`, `CARD_GATE_AUDIENCE` (equal to the Accounts Worker's), `ACCOUNT_WEB_ORIGINS`, `INSPECTOR_KEYS`, `INSPECTOR_PIPELINE_VERSION`, `INSPECTOR_POLICY_VERSION`, `MIKA_REVIEW_MODELS`, `DESIGN_APPROVAL_KEYS`, `STAFF_DECISION_KEYS`, `OWNER_REVIEW_ACCOUNT`, optional `DESIGN_SIGNER_URL` |

`keep_vars` is on, so a deploy keeps the dashboard vars; a name also set in `wrangler.jsonc` takes the file's value. Secrets survive every deploy. The meaning of each inspection setting is under Required configuration below.

### Homelab rollout

Inspection, the AI check and the private review channel all run on the homelab. Secrets are made there and typed into `wrangler secret put`; they never enter this repository, a chat or a log. In this order:

1. **Inspector VM.** Build the image, copy it over and run `vm/install.sh` ([`inspector/vm/README.md`](inspector/vm/README.md)). It starts nothing and prints a public key.
2. **Card desk key.** In `~/.config/ryoku-card-desk/` (0700) of the account Mika runs as, make `token` and `decision.key` (both 0600) and print the public key:

   ```sh
   umask 077; mkdir -p ~/.config/ryoku-card-desk; cd ~/.config/ryoku-card-desk
   head -c 32 /dev/urandom | base64 -w0 | tr '+/' '-_' | tr -d = > token
   head -c 32 /dev/urandom | base64 -w0 > decision.key
   { printf '\x30\x2e\x02\x01\x00\x30\x05\x06\x03\x2b\x65\x70\x04\x22\x04\x20'; base64 -d decision.key; } \
     | openssl pkey -inform DER -pubout -outform DER | tail -c 32 | base64 -w0
   ```

3. **Gate.** Add the new inspector key to `INSPECTOR_KEYS` and mark every older one `"revoked": true`. Set `STAFF_DECISION_KEYS`, and the secrets `INSPECTOR_WORKER_TOKEN` (from the VM's `gate-token`) and `STAFF_REVIEW_TOKEN` (from `token`). Then `wrangler deploy`. Auto-approve is off from here on.
4. **Trust lists.** The inspector's public key also goes into `ryoku/hub/backend/card-authorities.json`, Ryoku Centre's copy of it, and the reviewer's `inspector-public-keys.json`. Leave an older key there unrevoked while a design it certified is still published: desktops check that certificate, the gate takes no new one from it, and publishing always needs an approval signature too.
5. **Reviewer.** Install the new `reviewer.py` and `host/` units, and write `staff-public-keys.json` with the card desk's key.
6. **Start the VM**: `systemctl enable --now ryoku-inspector-vm`. A submission sent now goes from `queued` to `needs_review` in about a minute.
7. **Mika**, with `MIKA_CARD_DESK_KEY_ID` set to the desk's key id. The owner then runs `/card setup` once and names the roles and people who may see the channel.
8. **Ryoku Centre**, for the same switch there.
9. A Ryoku release. Until people have it, their copy does not trust the new inspector key, so a design approved now shows its still.

To stop everything: turn auto-approve off and `systemctl stop ryoku-inspector-vm`. Submissions then wait, and expire after 24 hours.

## API

Read and verify the public list:

```sh
curl --fail https://team.ryoku.dev/v1/list
```

It returns `{ "v": 1, "badges": ["RYB-..."], "revoked": ["RYX-..."], "designs": ["RYD-..."] }`. It is cached for 60 seconds; listings paginate through all stored objects and cryptographically filter invalid entries. Consumers must verify the codes and apply revocations themselves. A design approval needs a current active badge of any role (tester, contributor, NixOS, core or founder) for its GitHub login, when it is posted and whenever it is listed; otherwise `POST /v1/designs` answers 400 `Design requires an active badge`, and a revoked badge takes its login's design out of the list. Newest approval day wins; equal days use accepted upload order. A design a holder wears privately on their own machine before approval never reaches the gate.

A holder can take their own approved design off their card, and put it back, without the owner: `POST /v1/designs/retire` takes `{"sha":"<design sha>","at":<unix s>,"badge":"RYB-...","undo":<bool>,"sig":"<base64>"}`, the badge's device signing `ryoku-design-retire-v1` NUL sha (32 bytes) | `at` u64 | one byte (0 retire, 1 undo), with `at` within 600 seconds. The badge must be active and its login must hold that exact design, otherwise 404 `No such approved design`; a retired badge answers 403. A retirement writes `design-retirements/<login>.json` naming the design's hash and its approval time, and the design leaves `/v1/list`, batches and the holder's own card at once, so binders draw the card the machine publishes instead of a team design. The approval itself stands: `undo` deletes the tombstone, and any newer approval (a later `approvedAt` for that login) wears again by itself, whatever the tombstone said.

Each isolate memoizes the verified inventory for 30 seconds and shares any in-flight refresh. Card records and pictures are read fresh from R2 on every GET, missing ones included: a Cache API copy is only purged in the data centre that took the write, so friends elsewhere kept a superseded record for a minute and found its picture already deleted. The list's cache keys ignore query strings so they cannot bypass the cache. Writes first check the memo, and verification misses may refresh it at most once every five seconds per isolate, so a badge published through another isolate a moment ago can be refused once with `No active badge verifies this record`; Settings sends the record again six seconds later. Accepted badge, revocation and design uploads update the local memo immediately. Other isolates can take up to 30 seconds to observe a revocation, and an already-cached list can remain visible for its 60-second lifetime.

Workers rate-limit bindings allow approximately 120 reads and 20 writes per minute per `CF-Connecting-IP`, independently in each Cloudflare location. `POST /v1/cards/batch` counts as a read and also against `PULL_LIMITER`, 10 per minute, unless a badge holder spends an early refresh on it (see Live cards), which skips both. Exceeded limits return JSON 429 with `Retry-After: 60`; a refused batch also carries `next`, the server time to try again, and `holderLeft` when it carried a valid holder proof. Requests without that header share the `unknown` key, which also covers local development. The limiter is skipped when its binding is absent, allowing Node tests and runtimes without the binding to run. Namespace IDs `2026111501`, `2026111502` and `2026111603` must remain unique within the Cloudflare account unless sharing counters is intentional.

| Write | Exact Content-Type | Limit |
| --- | --- | --- |
| `POST /v1/badges`, `/v1/revoke`, `/v1/designs` | `text/plain` | 600 characters (2,400-byte streaming ceiling); `/v1/designs` takes the owner's key only |
| `POST /v1/designs/retire` | `application/json` | 1 KiB, signed by the holder's own badge device |
| `PUT /v1/cards/<fp>` | `application/json` | 600 KiB JSON, 400 KiB decoded JPEG, 1120×780 maximum |
| `DELETE /v1/cards/<fp>`, `POST /v1/cards/<fp>/erase` | `application/json` | 1 KiB |
| `POST /v1/cards/batch` | `application/json` | 16 KiB, 1 to 200 ids |
| `POST /internal/badges/holder` | `application/json` | 256 bytes, Account bridge credentials |
| `PUT /v1/pending/<sha>` | `application/zip` | 8 MiB, `X-Ryoku-Upload` header signed by the owner's key only |

Every write needs an explicit `Content-Length`; chunked-only uploads are rejected before consuming their bodies. Card records must be within 600 seconds of server time and strictly newer than stored records. Upload authorization allows a 300-second clock difference and signs the method, exact path, time and body hash. ZIP structure/design-schema validation is performed by the signing `ryoku-hub` CLI before uploading; this gate authenticates issuers and pack digests, and never executes pack contents.

Read individual records at `/v1/cards/<fp>`, pictures at `/v1/cards/<fp>/<sha>.jpg`, and published legacy packs at `/v1/packs/<sha>.zip`. Review packs at `/v1/pending/<sha>.zip` require `X-Ryoku-Upload` signed for `GET`, the exact `.zip` path, current time and pack hash, using the existing `ryoku-upload-v1` domain. An unauthenticated pending read is refused. Explicit design withdrawal blocks direct pending/published pack URLs too. Fingerprints and SHA-256 hashes are lowercase hexadecimal, 16 and 64 characters respectively. Other paths return JSON 404 errors.

## Badge holder lookup

A Ryoku Account gets Creator free while one of its linked machines holds an active team badge. The Account service asks the gate about one machine at a time:

```http
POST /internal/badges/holder
Authorization: Bearer <CARD_GATE_TOKEN>
X-Ryoku-Audience: <CARD_GATE_AUDIENCE>
Content-Type: application/json
Content-Length: 57

{"device":"<standard base64 of the 32-byte Ed25519 device public key>"}
```

It answers `{"active":true,"role":"<role>","login":"<github login>"}` when a verified, unrevoked badge in the memoized inventory names that device key (role is `tester`, `contributor`, `nixos`, `core` or `founder`; a machine with several active badges answers with the highest role), otherwise `{"active":false}`, always `Cache-Control: no-store`. A revocation through this isolate counts at once, through another within the 30-second memo. A missing or wrong token or audience is 401, compared in constant time before the body is read; an unset bridge token or audience is 503. The Content-Type must be exactly `application/json` (415 otherwise) with an explicit `Content-Length`. A body that is not exactly one `device` key holding canonical, padded standard base64 of 32 bytes is 400. The route is `cards.ryoku.dev` and loopback only (404 on `team.ryoku.dev`) and skips the per-address rate limits, because every Account lookup leaves from the same few addresses; the token gates it instead.

## Playable editions

Hub can opt in to hosting a playable print when sharing a PNG or GIF. The sticker identifies
one edition. Anyone with that sticker can retrieve its unreviewed copy for 30 days from the
signed timestamp, even without an account. Keep private art out of shared prints. There is
no listing or lookup by card alone. Sharing an edition grants no role, approval, live card
or automatic updates. A reader with no network or an expired link can keep the picture.

Use `PUT /v1/scenes/<cardId>/<edition>` on the cards host. The path uses 16 and 24 lowercase
hex digits respectively. Send the full playable PNG as `application/octet-stream` with
`Content-Length` up to 8 MiB. Hub emits 8-bit non-interlaced RGB or RGBA at most 4096 pixels
per side and 8,388,608 pixels total. The gate checks the PNG signature, header and chunk
layout (IHDR, IDAT, IEND). Only the reader decodes the pixels and validates the scene.

* `X-Ryoku-Device` carries the 32-byte Ed25519 public key that derives the card ID.
* `X-Ryoku-Time` is decimal Unix seconds, within five minutes of the gate's clock.
* `X-Ryoku-Signature` signs `ryoku-scene-share-v1`, a NUL, then the UTF-8 values
  `cardId`, `edition`, timestamp and lowercase SHA-256 hex of the PNG joined by single
  newlines without a trailing newline. The key and signature use padded standard base64.

An active team badge for this exact key is sufficient. Otherwise the authenticated Account
bridge must confirm a linked device, current consent and paid Ember via `scene-share`.
Creator alone does not qualify. Bridge failures stop only uploads that depend on it.
Success returns 201 and `{"id","edition","sha"}`. An identical retry returns 200 without
extending expiry. A different print under the same active edition returns 409. A card
can hold 12 active editions, with a 429 for further editions. Existing rate limits apply.

`GET` on that exact path returns a no-store binary attachment with the three original
signature headers. Readers must verify the signature, sticker and payload before playback.
Erasing a card removes its editions. Revoking a badge removes editions authorized by that
badge. R2 stores conditional slots under `scene-shares/<cardId>/`. Expired editions are
unavailable immediately and the daily cleanup reclaims storage in batches.

For a deployment check without sharing a real card, send an empty unauthenticated PUT to
`/v1/scenes/0000000000000000/000000000000000000000000` as `application/octet-stream`.
Expect 400 `Invalid scene timestamp` and 404 on GET. This check writes no object.

## Live cards

A classic (`"v":2`) record that carries `device`, the base64 Ed25519 public key of the machine, needs no badge: it is accepted when the key derives the card id and signs the record. A record without `device` (older clients) still needs an active badge for its id, and a device record may not name a key other than the one an active badge already holds for that id. Device records stay live when a badge is revoked; only team status goes away. Styled `"v":3` and worded `"v":4` records always need the badge, see below.

`DELETE /v1/cards/<fp>` takes `{"id","at","sig"}`, signed by the record's device (or the active badge's device) over `ryoku-card-delete-v1` NUL id | `at` u64, with `at` within 600 seconds. It removes the record, its picture and its index entry. The deleted record's timestamp is refused for an hour afterwards, so a copy someone fetched before the delete cannot put it back. Binders see a withdrawn card in `gone` and keep their copy until it is 90 days past its last share (its `updated`), then delete it. An erased card answers 404.

`POST /v1/cards/<fp>/erase` deletes the card and every design on it, and binders delete their copies. It takes `{"id","at","device","sig"}`: `device` is the base64 Ed25519 public key that derives the id, and `sig` signs `ryoku-card-erase-v1` NUL id (8 bytes) | `at` u64, with `at` within 600 seconds. The layout matches a withdraw but the domain differs, so a withdraw signature never erases. Because the key comes with the request, a card the gate no longer holds (withdrawn, expired or never shared) can still be erased. The gate first withdraws every inspection job for the card (pending submissions and approved animated publications, from any account, deleting their private objects), then replaces the record with an erased tombstone, deletes its picture and drops it from the index. It answers 200 `{"id","erased":true}`, also for a card already erased. The tombstone `{"id","updated","deleted":true,"erased":true,"at"}` holds no personal data and stays for good, so a friend who was offline still gets the signal; neither the cron nor a withdraw removes it. Its `updated` is at least the erase time, so no copy from before the erase can be stored again; the same device may publish a newer record later. Account closure (`POST /internal/inspection/accounts/close`) writes the same erased tombstone for every card id the Account service sends, absent ones included, and deletes their pictures; a card published after the closure started is left alone. `POST /internal/inspection/cards/delete` erases one card for the Account website, which holds no device key: it takes `{"cardId":"<fp>","publicKey":"<base64 device key>"}` with `CARD_GATE_TOKEN` and the card audience, requires the id to be that key's own card id (403 `Card device mismatch`), withdraws the card's inspection jobs and writes the same erased tombstone and index entry as a device erase. It answers 200 `{"cardId","erased":true}`, also when the card is already erased.

`POST /v1/cards/batch` takes `{"cards":{"<fp>":<known updated>}}` (0 for never seen) and returns `{"v":1,"now","next","records","gone","erased","badges","designs"}`: records newer than what the binder holds, ids the server no longer has, the ids among `gone` whose owner erased them (always present, possibly empty; binders delete these, where plain `gone` keeps a copy), active badge codes for the requested ids, and approved designs for the badge holders' logins among them. `next` is `now + PULL_SECONDS`. The response is `Cache-Control: no-store`. Signatures were checked when each record was stored and binders check them again, so a batch only checks what can change afterwards: a device record's key must still derive its id, and a record without `device` needs an active badge for its id, so it drops out once that badge is revoked.

### Badge holders' early refreshes

A batch may also carry `"holder":{"badge":"RYB-...","at":<unix s>,"sig":"<base64>"}`, signed by the badge's device over `ryoku-pull-v2` NUL badge id (8 bytes) | `at` u64 | SHA-256 of the batch's cards (ids in ascending order, each its 8 bytes then its known version as a u64). When the badge verifies, is still active and `at` is within 600 seconds, the batch asks for one of the badge's early refreshes: `HOLDER_REFRESHES` (10) per badge id per UTC day, counted in `holders/<badge id>.json` as `{"day","used","at"}`. The counter is read and written with an etag condition and retried, so parallel batches can never spend more than ten; one that keeps losing races gets none. A proof is taken once: its `at` must be newer than the last proof taken for the badge, so a copy of a proof replayed later, from any address, spends nothing and skips nothing, and because the proof signs the batch it cannot be carried to another request. An early refresh skips the cadence and the per-address limits (`READ_LIMITER` and `PULL_LIMITER`) and answers `next = now`. When the ten are used, or the proof was already taken, the batch is an ordinary one: it meets both per-address limits and answers the usual `next`. Every batch with a valid proof from an active badge answers `holderLeft`, the early refreshes left today; they come back at the next UTC midnight of the gate's clock, so neither the binder's clock, its time zone, a reinstall nor another address buys more. A broken, expired, foreign or revoked badge's proof is ignored, and the batch is treated like any other. The old `ryoku-pull-v1` proofs of earlier clients no longer verify, so those binders keep the ordinary schedule until they update. Cost: an early refresh adds one counter read and one conditional write.

`cards/index.json` maps every stored id to its record time. Card writes and deletes update it with etag-conditional writes, rebuilding each touched entry from the record read after the index, so racing writers cannot leave it behind the records. Batches read it once, memoised per isolate for 30 seconds and updated by writes in the same isolate. A missing index is rebuilt from the stored records on first use. `CARD_LIMIT` (20,000) caps the ids in the index: a new id over the cap gets 507 `Card service is full`, updates to existing ids still pass.

A cron at 03:17 UTC deletes records not updated for 90 days, with their pictures and index entries, up to 300 per run so a run stays inside the R2 call budget of a free invocation, then looks at the record of every badge's card id (one R2 read each) and deletes styled and worded records that no active badge holds any more, and styled ones whose active badges' logins no longer own the style. Erased tombstones are never swept. An expired card reaches binders as plain `gone`; they delete a `gone` copy whose `updated` is more than 90 days old, so a machine removed without the uninstaller or while offline drops out of friends' binders when its card expires.

Cost: a binder makes one batch request per `PULL_SECONDS` (15 minutes) instead of one request per card, and a batch costs one index read (usually memoised) plus one record read per card that actually changed. Each accepted card write costs the record write, at most one picture write and one index write. Idle cards cost nothing and leave storage after 90 days, and `CARD_LIMIT` bounds the index and storage at roughly 20,000 records. An erased card keeps only its tombstone of about 100 bytes, outside the index.

## Card styles belong to their owners

A built-in card style is one badge holder's own look, not a choice for every holder: each style belongs to GitHub logins in `CARD_STYLE_OWNERS` (`src/codec.js`, currently `{ "stand": ["neur0map"] }`, logins lowercase and matched without case). `ryoku-hub` keeps the same table (`cardStyleOwners` in `ryoku/hub/backend/cardstyles.go`) and writes it into `test/vectors.json` as the `styleOwners` vector; `test/vectors.test.js` fails when the two differ, so change both and regenerate the vectors. Every other badge holder makes their own look through a card design, submitted from Card Studio and approved. Words (`tagline`, `standName`) are not owned: every active badge holder may send them.

A style rides only in a `"v":3` record (or a `"v":4` one with words): the v2 fields plus `style`, an id from the table (`CARD_STYLES` is its keys). Classic cards stay `"v":2` and never carry `style`; a v2 record with `style`, a v3 record without it, or any other key is refused with 400 `Invalid record fields`. A style off the table, or anything that is not 1–32 ASCII `[a-z0-9-]` (no case folding, look-alike letters, zero-width or control characters), gets 400 `Unknown card style`. The style is signed: the record signs `ryoku-card-v3` NUL, the v2 card payload, the style's UTF-8 byte length as a big-endian u16, then the style bytes.

The Worker, not the client, decides who may store one. `PUT /v1/cards/<fp>` accepts a v3 record only when an active (not revoked) badge exists for that card id and that badge's device key signed it, and a styled record only when an active badge for the id has a login that owns the style; when the record names `device`, it must be the badge's key. A machine's own key never vouches for a v3 record, so a self-signed device record without a badge cannot carry a style. With no active badge for the id the answer is 403 `Custom card styles need an active team badge on this machine`; with a badge but a signature from any other key, 403 `Invalid card signature`; with a valid signature from a badge whose login doesn't own the style, 403 `This card style belongs to another badge holder`. v2 records are unaffected.

Ownership is checked the same way on every read: GET, its picture and every batch return a styled record only while an active badge for its id has a login that owns the style. When the owner's badge is revoked and another login's badge for the same machine stays active, the styled record is withheld at once and deleted by the revocation (or the cron), while that machine may go on publishing words without the style.

Serving re-checks the badge every time: `GET /v1/cards/<fp>`, its picture and every batch return a v3 record only while an active badge still holds its id, so a revoked badge's styled card is withheld at once (within the 30-second inventory memo of other isolates). It is not downgraded to a classic card, because the classic signature does not exist on the server. `POST /v1/revoke` then deletes the styled record, its picture and index entry straight away, so binders see the id in `gone`, and the 03:17 cron deletes any styled record whose badges are all revoked, catching revocations that reached R2 without the route. A classic record under a revoked badge stays. The machine's next sync uploads its card as v2. A styled record whose badge file was removed from R2 outright, rather than revoked, is withheld the same way and leaves with the 90-day expiry.

## A badge holder's own words

A `"v":4` record carries its owner's words: the v2 fields, an optional `style` (as in v3), and at least one of `tagline` (the motto, 1–128 characters) and `standName` (the Stand's name, 1–64 characters). A field that is absent is not sent; an empty string, a v4 record with neither word, or any other key is refused with 400 (`Invalid card words` or `Invalid record fields`). It signs `ryoku-card-v4` NUL, the v2 card payload, then the style, the tagline and the Stand's name, each as its UTF-8 byte length in a big-endian u16 followed by its bytes, an absent field being length 0, so no word can be added, removed, swapped between fields or moved across a boundary without breaking the signature. A style alone stays `"v":3`.

Words must be well-formed Unicode in NFC with no space (`\p{Zs}`) at either end, and may hold no control (`Cc`) or format (`Cf`: bidi overrides and isolates, zero-width spaces and joiners, the soft hyphen, the BOM) characters, no line or paragraph separators, no private-use characters, surrogates or non-characters, no Hangul fillers (U+115F, U+1160, U+3164, U+FFA0) or U+FFFD, and no `<`, `>` or `&`; anything else is 400 `Invalid card words`. `ryoku-hub` applies the same rule before it signs (`backend/cardwords.go`) and binders check it again.

Only the badge decides, as for styles: `PUT /v1/cards/<fp>` stores a v4 record only for an active badge on that card id signed by that badge's device key, else 403 `Card words need an active team badge on this machine` (no badge) or 403 `Invalid card signature` (another key). Serving, revocation and the cron treat it as they treat a styled record: withheld at once once the badge is revoked, deleted by `POST /v1/revoke`, swept by the 03:17 cron. Deploy the Worker before clients that send v4: an older gate refuses v4 with 400 `Invalid record fields`. Binders from before v4 keep the last v2 or v3 copy they verified of a card that moved to v4.

The existing live-card routes still accept only still JPEG pictures from non-holders. Legacy design approvals remain issuer-signed and badge-bound. Card inspection below admits verified Account users with active Creator, badge or not, but does not add animated live-record or binder transport.

## Bot Fight Mode stays off

The ryoku.dev zone's Bot Fight Mode is off. It challenged Ryoku's own Go client (`Go-http-client`) from some networks with a browser page, so card sync and binder pulls failed; on the Free plan it can't be skipped for one hostname. The Worker does its own checking: signatures on every write, rate limiters, and size caps.

## Card inspection

Production serves these routes on `cards.ryoku.dev`; until the configuration below is set they answer 503. Smoke tests use a separate private bucket, Durable Object namespace and HTTPS staging hostname, never the production bucket. Existing card record v2/v3/v4 and legacy RYD v2 layouts are unchanged, including the owner-only Stand style.

### Required configuration

`INSPECTION_QUEUE` binds `InspectionQueue`, with the `private-inspection-v1` SQLite Durable Object migration. `BUCKET` must be private. Missing queue or Account authority returns 503, never in-memory or unauthenticated fallback.

| Setting | Meaning |
| --- | --- |
| `ACCOUNTS_URL` | HTTPS Account service origin, without path/query/userinfo |
| `CARD_GATE_TOKEN` | Separate Account bridge secret, at least 32 characters |
| `CARD_GATE_AUDIENCE` | Exact Account bridge audience sent as `X-Ryoku-Audience` |
| `SUBMISSION_AUDIENCE` | Exact signed manifest audience: `https://cards.ryoku.dev` in production, a staging deployment's own origin otherwise |
| `ACCOUNT_WEB_ORIGINS` | JSON array of exact allowed HTTPS review app origins, empty denies browser origins |
| `INSPECTOR_WORKER_TOKEN` | Separate worker-only secret, at least 32 characters |
| `MIKA_REVIEW_TOKEN` | Separate restricted Mika review secret, never in the browser |
| `OWNER_REVIEW_TOKEN` | Separate owner review secret held only by the owner's control centre on ally, never in a browser |
| `STAFF_REVIEW_TOKEN` | Separate secret of the private Discord card desk: it reads the queue, the certified poster and preview, and posts signed staff decisions |
| `STAFF_DECISION_KEYS` | JSON map `keyId -> {publicKey,revoked:false}`, the card desk's Ed25519 keys. Without it no staff decision is accepted |
| `OWNER_REVIEW_ACCOUNT` | The owner's Ryoku Account id (`ra_...`), recorded as the actor of every owner review |
| `INSPECTOR_KEYS` | JSON map `keyId -> {publicKey,revoked:false}`, base64 raw Ed25519 public keys |
| `INSPECTOR_PIPELINE_VERSION` | Exact trusted pipeline version required in certificates |
| `INSPECTOR_POLICY_VERSION` | Exact trusted inspection/content policy version |
| `MIKA_REVIEW_MODELS` | Exact allowlist JSON array of operator-reviewed local model IDs |
| `DESIGN_APPROVAL_KEYS` | JSON map `keyId -> {publicKey,revoked:false,role:"owner"|"mika"}` |
| `DESIGN_SIGNER_URL`, `DESIGN_SIGNER_TOKEN` | Optional HTTPS restricted signer endpoint and separate bearer secret |

All service credentials must differ. No general owner/Mika issuer seed belongs in the gate, inspector, web app or reviewer. Restricted approval keys only authorize the new exact-hash approval format. An absent signer leaves `awaiting_signature`; it does not approve anything.

The Account bridge receives `POST /internal/cards/authorize` with `{token,action:"submit"|"own",cardId?}`. It verifies real account identity, linked device and current terms/attestation. Submit additionally requires an active Creator plan, or an Ember plan that includes Creator (`eligible`); a badge does not stand in for it. Accounts decides that, including whether a team grant counts as Creator. The gate does not accept a caller-provided account id. Serving a new publication rechecks the badge or Account `/internal/cards/eligibility` for the linked account/card and `animated-share`.

### Submission and worker transport

`POST /v1/submissions` takes `{manifest:{payload,sig}}`, domain `ryoku-submit-v1`, and returns `{id,state:"uploading",uploadPath,expiresAt}`. The payload is the version 1 detached manifest from the shared product contract. It binds device/card, original ZIP digest, sorted per-file inventory, current terms/attestation and three explicit consent booleans, nonce, server-time window, audience and kind. Design archives contain `design.json` plus flat supported images, hero archives contain exactly one supported image. No video or executable content is admitted.

`PUT uploadPath` takes exact `application/zip`, explicit length, at most 8 MiB and the authenticated submitting account. Reads count actual streamed bytes before the immutable object is accepted, and SHA-256 must match the signed manifest. A successful upload returns 202 queued, not approval. GET `/v1/submissions/<id>` gives owner/reviewer status, DELETE cancels only an owned unclaimed upload/queued job.

Admission is serialized durably: at most 20 waiting jobs globally, one inspecting job globally, two waiting plus one running per account, 464 MiB charged original/output/reservation bytes plus 48 MiB crash headroom, and 2,000 retained job records, with a 100 KiB admission-index limit and 100 KiB per-job metadata limit, so published content still consumes real capacity rather than disappearing to make room

Each eligible account gets eight new reservations per rolling 24 hours, measured by server time, cancellation does not refund them and 429 gives the exact earliest admission retry in seconds, other capacity failures return 503 with `Retry-After: 60`

A failed job's status and the owner's detail carry its `reason`: the inspector's fixed text (`pack rejected: <rule>` when the pack broke one of its rules, `inspection could not finish` when it stopped first) or the lease expiry. Other endings show none. The supervisor repeats a gate call that timed out, dropped or was answered busy (408, 429, 5xx), up to three tries; only the claim is asked once, because an answer lost after the gate leased the job cannot be fetched again and the lease expiry returns it. It keeps renewing its lease through a slow gate and gives up only when the gate refuses or the lease time has passed unanswered.

A job gets three inspector turns. When its lease expires, or the inspector reports `failure` with `retry: true` (it does for everything except a rule the pack broke), the job goes back to the queue with its outputs deleted and its old lease dead, and the next claim takes it. The third turn that ends this way fails the job. So a slow link or a rebooted homelab never fails a card, and a pack that really harms the inspector holds it for three turns at most.

Cancelled, expired, failed, rejected, changes-requested and withdrawn jobs lose their private objects immediately, failed object deletion stays charged and the alarm retries it, their full metadata and audit stay private for 24 hours after the terminal transition and are then removed from durable storage and the index

Nonce markers last through the signed manifest's final accepted second, freshness is checked before replay lookup so an expired signed manifest can never reopen after cleanup, account admission records expire after their rolling window and exact-hash withdrawal/revocation tombstones remain indefinitely, approved publications and live review jobs are not garbage-collected

Service authentication and bounded body reads happen before the mutation queue, Account authorization also runs outside it with its existing ten-second outbound deadline, every request body has a ten-second total deadline that cancels a stalled reader, MIME and explicit byte-length limits remain unchanged and state, ownership and leases are checked again before mutation

Read-only requests run outside mutation serialization too, so a slow public eligibility lookup cannot block worker heartbeats or alarms, publication state and revocations are checked again after that lookup before anything is served

Worker-only routes:

| Route | Body/authentication |
| --- | --- |
| `POST /internal/inspection/claim` | `{}` -> `{jobId,lease,inputPath,manifest,expiresAt}`, 204 if no work |
| `GET /internal/inspection/<id>/input` | `X-Ryoku-Lease`, exact leased original only |
| `POST /internal/inspection/<id>/heartbeat` | `{lease}` -> `{expiresAt}`, 5-minute lease, 30-minute hard deadline |
| `PUT /internal/inspection/<id>/objects/<name>` | `X-Ryoku-Lease`, immutable bounded raw object |
| `POST /internal/inspection/<id>/result` | `{lease,certificate}` |
| `POST /internal/inspection/<id>/failure` | `{lease,reason,retry?}`, reason at most 256 characters, `retry: true` asks for another turn |

Every worker route requires `INSPECTOR_WORKER_TOKEN`. Fixed output names are `canonical` (ZIP, 8 MiB), `poster` (PNG, 8 MiB), `preview` (GIF/WebP, 24 MiB) and `report` (JSON, 8 MiB). All four are required. Only SHA-256 of the secret lease is stored or signed as `leaseSha`, raw capabilities never enter certificates, reports, R2 keys or audit records.

The version 1 `ryoku-inspect-v1` certificate binds job, lease hash, manifest payload digest, original ZIP digest, exact output inventory/digests, pipeline/policy versions, inspection time, all four technical passes and moderation status. Missing/partial stages, revoked keys, wrong leases and changed bytes cannot enter review. The trusted certificate's moderation may remain `unreviewed`, never fabricate a clean classifier.

### Content review, decision and signing

Review takes a service credential, never an Account sign-in: the owner reviews from the control centre with `OWNER_REVIEW_TOKEN` (actor `OWNER_REVIEW_ACCOUNT`, role owner), the local model uses only the restricted Mika credential, and the private Discord channel uses `STAFF_REVIEW_TOKEN`. List/search at `GET /v1/review/submissions?state=&q=&cursor=0&limit=25` returns `{items,nextCursor,autoApprove}`. Detail `/v1/review/submissions/<id>` includes manifest, certificate, payload digest `certificateSha`, report, content reviews, optional signing request and fixed authenticated asset paths. `/poster`, `/preview`, `/report`, `/canonical`, `/input` are authenticated object reads.

**Auto-approve** is one switch, `POST /v1/review/auto-approve` with `{enabled}`, plus `by` from the card desk. It is off until somebody turns it on, and the gate itself holds the model to it: while it is off the model's approval gets 403 and its review is only an opinion. The model cannot change it. On, a clear review may be approved without a person; flagged, uncertain and partly covered work always waits for one.

**Staff decisions.** `POST /staff-decision` with `{decision:{payload,sig}}`, domain `ryoku-staff-decision-v1`, payload `{v:1,keyId,jobId,certificateSha,verdict:"approve"|"reject",reason,by:"discord:<id>",at}`. The desk signs it with its own key, so the bearer token alone decides nothing. It is refused for another certificate, outside five minutes, with a revoked key or on a job already decided. A staff approval records a manual review and waits in `awaiting_signature`; the reviewer checks the desk's signature itself before it signs. The author is told the reason, not who decided.

POST `/claim` with `{}` claims a job for that reviewer for 600 seconds, POST `/content-review` accepts `{verdict,reason,idempotencyKey,model,coverage:{frames,totalFrames,durationMs,composition?},policyVersion,reviewVersion,canonicalSha,previewSha,reportSha,certificateSha}`, verdict is `clear`, `flagged` or `uncertain` and each receipt binds the reviewer, model, actual coverage, policy and certified hashes without changing the technical certificate

Owner clear still requires explicit `model:"manual"` and every canonical frame, Mika clear requires `reviewVersion:"mika-local-card-review-v2"`, an allowed local model, every source-frame index from the signed report's complete review set of at most eight frames, and `coverage.composition:true`

The final signed report's `composition` binds the exact canonical ZIP, full rendered poster and preview hashes, its small composed PNG and all five canonical human-text fields, hero-only reports have no custom text, source and composed PNG hashes, dimensions and formats are checked before automatic clear

Flagged or uncertain receipts keep the actual visited source-frame indices, an uncertain escalation without inference uses `frames:[]` and `composition:false`, neither can approve and every non-clear receipt releases the claim immediately for the owner

Mika can append a non-clear escalation after its own clear, including while awaiting signature, this preserves the old receipt and approval decision in `decisionHistory`, returns the job to owner review and invalidates the old signing request, Mika cannot clear an existing hold and owner review appends a new receipt and decision

POST `/decision` accepts `{verdict:"approve"|"reject"|"changes",reason,idempotencyKey}`. It requires the current reviewer claim and valid exact certified bytes. Approval also requires that reviewer's current separate clear content review. Neither owner nor Mika can turn technical failure into pass. Decisions and content reviews are immutable and exact-idempotent; conflicting concurrent decisions return 409. Approve initially returns `awaiting_signature`.

New approvals use domain `ryoku-design-approval-v3`, not an extension to legacy binary RYD v2. The exact payload is `{v:3,keyId,jobId,accountId,cardId,canonicalSha,posterSha,previewSha,certificateSha,contentReviewSha,decisionId,reviewerRole,approvedAt}`. The public key must be trusted, not revoked and scoped to the decision role. `certificateSha` is SHA-256 of decoded canonical certificate payload bytes, not its envelope JSON. The content review digest covers `{v,jobId,actor,role,at,submitted}` before adding outer `sha` and `idempotencyKey`.

POST `/signature` accepts `{approval:{payload,sig}}` from an owner or Mika completing its own exact decision, it checks the genuine restricted signature, current technical authority and current clear-review predicate before entering `approved`, the same content predicate runs at approval decisions, signer invocation, signature completion and published serving so retained Mika-v1 or composition-omitting clear receipts cannot bypass the policy, an owner may POST `{}` to invoke the optional restricted signer and an unavailable signer never fabricates success

Only `approved` publications are served at `/v1/published-designs/<id>/{canonical|poster|preview}`. The exact certified objects stay private behind the gate; originals have no public path. POST `/v1/submissions/<id>/withdraw` lets the author withdraw, and owner reviewers use `/v1/review/submissions/<id>/withdraw`; both take `{reason,idempotencyKey}`. Owner-only `/v1/design-revocations` takes `{sha,reason,idempotencyKey}` for legacy exact-hash takedown too. Tombstones are checked on every direct read. Badge `RYX` remains a badge revocation, not a design withdrawal.

### Protocol fixtures and integrated checks

`test/inspection-vectors.json` contains stable synthetic RFC 8032 public-key fixtures for submission, inspection, approval v3 and Unicode canonical JSON. Each binds exact canonical hex, domain-separated message hex, payload SHA-256 and signature. Object keys are ASCII protocol keys, recursively sorted, compact JSON, arrays in original order, safe integer numbers only, no lone surrogates or duplicate/noncanonical fields. Envelopes use standard padded base64. These hooks do not claim parity until the integration owner runs them:

```sh
node --test release/team-badges/test/*.test.js
python3 release/team-badges/test/verify-inspection-vectors.py
go run release/team-badges/test/verify-inspection-vectors.go
```

The Python check needs `cryptography`, use the inspector's isolated Python environment if the host does not provide it. `test/inspection.test.js` uses synthetic signing keys and in-memory storage/Account fixtures only, never real accounts or R2. Staging proof additionally needs the real Account bridge, isolated inspector runtime, actual local review worker, registered restricted signer and private Cloudflare bindings. This queue alone does not finish animated friend sync.
