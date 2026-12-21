# Card system security

The card system has an offline creation and trading path, and an online account,
inspection, review and sync path. This guide records their trust boundaries,
the private candidate's controls and the remaining deployment requirements.
Implemented source is not public availability: configuration, authenticated
end-to-end proof and owner acceptance are separate gates.

## Two domains, one optional account

**Offline:** creating, importing, wearing and trading a card does not require a
Ryoku Account. An imported asset or a friend's card is still foreign input. It
needs bounded parsing, isolated decoding and defensive rendering whether it
arrived from the gate, a clipboard, a chat app or a USB drive.

**Online:** Ryoku Account provides shared sign-in, account security and purchase
access. Existing Creator subscriptions keep their current price and paid period.
The proposed Ryoku Ember subscription is not available yet. Ryoni and its Oni
system are independent of the desktop installation. Ordinary card creation
and still-image sharing remain offline.
The account service remains at `ai.ryoku.dev`.

Share the account ID, not authorization. Account sessions and device proofs
are scoped to their server and must not be exposed as general-purpose keys.
Preserve existing server-bound credentials and subscription rights.

The selected product shape is:

- Ordinary still cards remain shareable without an account or review.
- Supported GIF/WebP animation can be created and worn locally without an
  account, badge or subscription. Existing local video remains badge-only and
  is excluded from hosted custom-design/hero submissions.
- Online animated sharing needs a Ryoku Account with an active Creator plan, or an
  Ember plan that includes Creator, checked server-side. A badge does not stand in
  for it. Existing owner-only styles remain
  owner-only; buying Creator does not grant a badge or the owner's design.
- Every in-scope custom animated submission is a ZIP with an explicit checklist,
  a device-signed manifest, independent inspection and a review decision.
- Public animated uploads support bounded GIF/WebP, not arbitrary video, QML,
  scripts or plugins. Private/local video behavior is a separate concern.
- Hosted publication starts SFW while Stripe is the payment rail. The applicable
  processor, hosting and legal requirements must be checked before changing that
  boundary; calling adult hosting free or renaming the charge is not a guarantee
  of compliance.

### The reader's own QML

Card Studio lets the reader draw on their own card with QML. That is code with the
reader's rights, so the boundary is where a file can come from and where it can go:

- It comes in only through `studioImportQML` (`studio.go`), when the reader brings in
  a file of their own: the inspector, a drop on the canvas or `ryoku-hub studio
  import`. Pasted code, a design pack, a `.ryoprofile`, a shared picture and a friend's
  record have no field that names one, and a project is refused when it names a QML
  file its own folder does not hold.
- It runs only from the project this machine wears or edits: `LayerItem.qml` and the
  face in `TradingCard.qml` load it from that project's `qml/` folder, and TradingCard
  loads `LiveWear.qml` for its own card alone, never for a binder card.
- It never leaves. A bake draws QML layers to pictures and leaves a face out, pack
  checks refuse any file that is not a picture, and the signed live record and its
  still are drawn without the worn project. A GIF or picture the reader shares shows
  what it drew; a binder that adds one keeps a decoded still.

## What runs where

The gate, the inspector, the reviewer and both review desks have run since
2026-12-14. Desktops that trust that inspector's key ship through the testing
channel first.

| Part | Source | Responsibility |
|---|---|---|
| Card gate | `release/team-badges/` | Private signed intake, bounded durable queue, scoped review, certified publication, withdrawal and v5 record enforcement |
| Local backend | `ryoku/hub/backend/` | Device provenance, bounded media sandbox, offline imports, Account linking/submission and recipient verification |
| Studio and binder | `ryoku/hub/quickshell/components/about/` | Canonical-media presentation, explicit consent/checklist controls and default-off live sync |
| Account service | separate `ryoku-accounts` project | Clerk identity, Account/card consent receipts, device proofs and existing Creator entitlement |
| Inspector | `release/team-badges/inspector/` | Credential-free disposable decoder/real-renderer containers and a separate trusted supervisor/signer |
| Review desks | Ryoku Centre's Cards page and Mika's private channel | The same queue twice: certified pictures, the AI check's opinion, audited decisions and the auto-approve switch |
| Local reviewer | `release/team-badges/reviewer/` | Bounded certified PNG/text review with the existing local model and restricted publication signatures |
| Hosted-card safety | `release/team-badges/src/card-safety.js` and the Account site's OwnerSafetyPanel | Private reports/appeals, owner-only decisions, scoped restrictions and Account closure purge |

### Identity and who signs what

`devicebadge.go` generates a random Ed25519 seed in the local private
`device.key` file. The card ID is the first eight bytes of the domain-separated
SHA-256 of its public key, not `/etc/machine-id`.

Browser signup, signed-in Account status and Creator checkout do not create a
desktop key or link a card. Local card tooling creates its key on the desktop
when used; online linking is a separate exact-action proof. Reading Account
status checks an existing identity without manufacturing one.

A badge (`RYB`) binds a login and role to a device public key. The owner or Mika
signs that badge. The device signs its own published card records. The badge's
signature and the device's signature are different authorities.

The Worker `OWNER_KEY` and `MIKA_KEY` variables are **public verification keys**.
The Worker verifies signatures; the existing owner/Mika private seeds do not
belong in its configuration. `badgecrypto.go` supports owner keyring/private-file
signing and Mika private-file signing. That source alone does not establish the
physical custody of every deployed private key.

A device signature proves possession of the corresponding key and integrity of
the signed statement. It does not prove a legal identity, authorship, copyright,
consent of depicted people, or that a file was safely inspected.

### Still sharing and live records

A shared still card carries its design in visible tick rulers. PNG metadata is
only a convenience; the image must remain restorable after chat recompression
strips that metadata. CRC and Reed-Solomon recover or reject damaged ruler data;
they are not a cryptographic signature and do not prevent an attacker from
creating a different valid code.

`cards.go` decodes a bounded picture, reads the rulers, re-derives a binder entry
and keeps the cropped picture window as a newly encoded PNG. Stored paths are
pinned to the card ID and checked as regular files. A ruler-only import must not
gain a badge, verified login or owner-only style from the pixels.

`cardrecord.go` binds card identity, timestamp, design data and an optional
JPEG hash in a device signature. Legacy v2–v4 sync transports a still picture;
local GIF playback alone does not make that transport animated. The v5
publication-bound format below is a separate contract.

Classic v2 records can prove their device key without a badge. Styled v3 and
worded v4 records have extra active-badge and style-ownership requirements. The
receiver maps the card ID to verified badge information where available, and
re-checks both the record signature and picture digest.

### Playable prints and pins

Free canvas image sharing uses the Ryoku matrix in `cardmatrix.go`.
Two interleaved Reed–Solomon blocks protect up to 284 bytes in a
52 × 52 field. The reader checks the opposing timing patterns and
canonical padding. It rejects multiple codes. It has no general QR,
link or command handler.

The current sticker, RYM 2, reserves a 14 × 14 space for the Ryoku 力.
Four strips along the border carry the displaced bits. The logo adds no
authority. RYM 1 and 2 both carry the device public key, optional badge ID,
card code, SHA-256 digest of the canonical scene and public artwork, and
an optional compact recipe. An Ed25519 signature under
`ryoku-playable-sticker-v1` covers the packet including its version.
Binder checks the signature and device-derived card ID before interpreting
the allowlisted controls. It credits the signed display name and device
under the username, even when a newer profile has a different name.

An offline device can introduce its own key and choose its own name.
The checks establish continuity with that key. They cannot identify a chat
sender, distinguish an unchanged forward or certify the name, hardware,
team role or review status. A team pin requires independent verification.
A traded print cannot be exported as the recipient's own card in Binder.

New imports require the full RYSC 2 signed pixels and authenticated scene.
RYM 2 PNGs also require a private `ryOK` chunk immediately before IEND.
It contains an Ed25519 signature under `ryoku-playable-png-v1` over the
SHA-256 digest of the entire encoded PNG excluding that chunk. A lossless
screenshot can reproduce the pixels but lacks that file signature.
The reader checks the fixed chunk size, CRC, final IEND and signature.

The GIF carries a clean RYSC 2 PNG in the first `RYOKUPNG001` application
block after its global color table. The exporter signs the SHA-256 hashes
of the GIF without the block and of the embedded PNG under
`ryoku-playable-gif-v1`. The entire file must fit the 9 MiB GIF limit.
Binder checks the signatures, the same sticker in both pictures and the
embedded PNG through the media worker. A single frame cannot be imported.

### Video in a signed thumbnail

The sender chooses a local regular file up to 256 MiB. The host passes
bounded bytes to a private bubblewrap worker. FFmpeg and ffprobe operate
without network access or access to the original path. The worker restricts
containers and streams, checks MP4 data references and verifies duration
before and after encoding. It strips metadata, chapters and extra streams,
then creates a fast-start H.264 MP4 with optional stereo AAC. The limit is
60 seconds and 8 MiB. Short clips can keep 60 fps through 15 seconds.
Longer clips use at most 30 fps. The long edge is bounded at 1280 pixels,
or 960 past 25 seconds. Video conversion has a 110-second wall deadline
and a 90-second CPU limit per process. Other media keep their existing limits.

Studio signs the local preview metadata, normalized video and poster under
`ryoku-local-studio-video-v1`. Saving atomically replaces the video folder.
The editor must call `studio video inspect ID PATH`, preview only the
returned local files and pass that revision to `studio video set ID MS
REVISION`. Read the saved state with `studio video get ID`. An empty object
means no video. A failed check blocks sharing. Never fall back to the design
under a damaged movie. Keep the clip, preview paths and revision out of
project JSON, editable archives, review uploads and hosted cards.

The sole playback transport for video is the original signed PNG. The
sticker binds a signed print to the creator. A sequence of private `ryVD`
blocks immediately after IHDR holds a 64-byte device signature followed by
the MP4. Each block is at most 1 MiB. The signature covers the exact sticker
packet followed by the SHA-256 of the clip under `ryoku-playable-video-v1`.
The original PNG proof covers the entire file including the blocks. Video
uses a still print without a second soundtrack, art layer, loop or GIF.
This is authentication. Anyone with the original can read and forward the
file. The sticker alone cannot recover the video.

Import verifies the original, sticker and media binding. It retains the
signed clip in the normalized Binder image and exposes only a `videoRev`
identifier to the UI. Browsing never starts a video decoder. A user action
calls `cards video ID REVISION`, which rechecks the current edition,
identity, sticker, clip and signature. The sandbox fully decodes and
re-encodes the clip. Qt receives only the fresh local MP4 at a fixed private
cache path. Changing editions stops playback. Preparing another clip
replaces the cached file and removing the card clears its cached playback.

### Optional audio in a signed print

Studio inspects a local recording of up to 128 MiB and ten minutes in a
media sandbox. Trimming reads the selected PCM interval from a private WAV
preview. Save or cancel removes the preview. The project keeps the saved
5–60 second clip in a separate file. Source paths, tags and full recordings
are excluded from the protocol. Classic, hosted, review and project archive
exports omit the clip.

An RYM 2 print can carry one private `ryMU` chunk immediately after IHDR.
Its first 64 bytes sign the exact sticker packet followed by the SHA-256
digest of the remaining bytes under `ryoku-playable-audio-v1`. Those bytes
are one bounded Ogg Opus stream (stereo, 48 kHz, 96 kbps, at most 720 KiB).
The PNG proof or GIF companion proof covers the complete chunk. GIFs
carry it only in the embedded print. Older readers can ignore the chunk.

Import checks the signature, framing, length and stream layout without
opening a player. Binder keeps the authenticated clip in its normalized
poster, which has no original-file proof. Choosing **Play music** checks
the active print, creator, sticker and audio again. An isolated decoder
must return exactly the expected PCM length. The player receives a
locally constructed WAV. The next playback replaces this cache, and
removing the card clears its cached audio.

#### Integrating an editor

Use the existing `ryoku-hub studio music` commands with argument arrays
in the trusted host. A project ID is twelve lowercase hex characters.
Use a native file chooser. Keep file paths and raw audio local to the
host. A web renderer can receive the peaks and an opaque preview handle.
Never give a model, remote page or imported project a tool for reading
arbitrary paths.

| Arguments following `studio music` | Result |
| --- | --- |
| `inspect ID ABSOLUTE_PATH` | Local preview, duration in ms, 1,200 normalized peaks and a preview revision |
| `set ID START_MS LENGTH_MS REVISION` | Trim and atomically replace the saved clip, returning its own revision |
| `get ID` | Saved clip or an empty object |
| `cancel ID REVISION` | Remove just this pending preview |
| `remove ID REVISION` | Remove just this saved clip |

The result fields are `source`, `durationMs`, `peaks` and `revision`.
Treat revisions as opaque strings. Finish any pending preview cleanup
when navigating away or closing. A clip belongs to a project independently
of its JSON document. Keep it when duplicating a local project. Show a
Free canvas switch on Classic projects and state which exports omit audio.
The standard `studio render ID OUTPUT` path includes the clip automatically
for signed PNGs and GIFs. A custom capture host must pass
`--music-project ID` on the `profile card --signed-scene` step only.

### Opening and preserving editions

The original file check runs on open, paste and scan. New shares travel as
attachments so chat clients can preserve the bytes. Binder saves a clean
poster and rechecks the signed settings and artwork on reopen. Only the
local archive may restore a previously collected RYM 1 compact frame.
Earlier RYM 1 PNGs have only the pixel signature and remain readable with
their complete signed pixels. Old stickers, Classic and explicit hosted
editions have their own import rules. An unsigned legacy picture cannot
replace an active device-signed edition.

The legacy `.ryokucard` and older interactive PNG use RYSC 1. Low
blue bits carry the card ID, profile, hardware, validated renderer settings
and optional bounded image data. The checksum detects transport damage.
The recipient uses installed renderers. No project path, QML, custom shader
or model is loaded from the print. A parallax pair exposes both cropped
planes separately, including areas that can be covered at rest.

All new signed images and legacy team prints use
`ryoku-scene-pin-v1`. It puts the signature in the first 512 opaque pixels'
low red bits. The signed message binds the badge ID, dimensions and SHA-256
of the RGBA pixels with those signature bits cleared. The binder requires
the matching public key from its verified team list. It checks the stored
image against the signature, the scene, the card code and any separate art
before supplying a pin. A missing badge, a different edition or an altered
picture cannot inherit a pin from the online record. The pin authenticates
the author of this print only. It grants no role or approval and leaves
the record, publication and Classic scanning paths unchanged.

### Linked editions

Choosing a linked export puts a random 96-bit edition ID in the sticker's
protected padding. The uploader signs the card ID, edition, timestamp and
SHA-256 of a lossless playable PNG under `ryoku-scene-share-v1`. The gate
accepts a matching active team device or a linked paid Ember subscription.
There are 12 active slots per card, each capped at 8 MiB and 30 days.
The image is a bearer link. Its holder can retrieve the print, including
its profile, machine data and rendered art. Copies already saved can outlive
the link.

Binder prefers an intact embedded scene. During import it can use the
sticker to request that exact edition from the card service. It verifies
the sender, signature, timestamp, pixels, sticker and inner identity before
using the installed scene renderer. Failed lookups keep the still. The
sticker supplies no URL. A non-team linked print binds its pixels to the
owner's device with an empty badge ID. Binder can match this signature
against a verified Classic record without granting a pin. Direct sharing
does not change the reviewed publication or update an existing edition.

### Private intake and exact publication

New custom designs and hero animations use authenticated reservation, private
quarantine and a detached `ryoku-submit-v1` device signature. An issuer-signed
upload, client success flag or content hash is not inspection authority or
permission to read quarantine. Pending legacy issuer reads require their own
issuer proof; they are not a public new-submission path.

The Gate checks the real account/device binding, both consent scopes, current
Creator eligibility and every signed inventory/hash/checklist field.
It holds original bytes privately while a separately authenticated worker
leases the job. Only independently certified canonical output can reach review.
There is no legacy publication alias for new uninspected bytes.

Authenticated Account and signer requests use manual redirects and reject
non-success responses rather than following an authority to another origin.
Workers does not implement fetch's `redirect: "error"` mode; using it would
reject a valid authorization request before any network I/O.

An inspection certificate does not publish a design. Content review, an
authorized decision and an exact restricted `ryoku-design-approval-v3` signature
are distinct steps. The Gate rechecks current eligibility, bindings, review,
certificate, decision and withdrawal state before publication and direct reads.
`RYX` remains badge revocation; content withdrawal has its own state and audit
history. Revoking either cannot erase a copy already held by another person.

The restricted review dashboard searches job, card and account identifiers within
the selected queue state. Original and canonical downloads are explicit actions;
the ordinary preview uses only certified output. Manual review does not pretend
to have run model composition analysis, and zero-frame coverage must explicitly
remain uncertain. Recording owner approval intent alone never publishes bytes:
the registered restricted signer must still bind the exact certificate and decision.

The local model may approve only a fully covered clean result, and only while the
gate's auto-approve switch is on; it is off until a person turns it on. The model
cannot change the switch, reclaim an uncertain or owner-reviewed hold, reject it,
or request changes; those decisions belong to people: the owner in Ryoku Centre,
and the maintainers named for the private Discord channel. A submitter's withdrawal is job-scoped, audit-preserving and
idempotent, committed before object deletion. It must not revoke another
publication with identical canonical bytes. Hash-global content takedowns remain
a separate owner-only action.

### Existing input defenses

The Go backend has useful hostile-input defenses and tests:

- Header-before-decode dimensions/pixel bounds in `imageinput.go`.
- GIF block walking and WebP canvas/frame/composited-pixel checks in
  `profilepicture.go` and `webp.go`.
- Strict ZIP names, regular files, methods, ratios, count and total-byte budgets
  in `designpack.go`; symlink and file-replacement checks for local reads.
- A strict data-only `design.json` and aggregate decoded-pixel budget in
  `design.go`, including otherwise unused assets.
- Domain-separated Ed25519 signatures and signed picture hashes, verified
  independently by gate and recipient.

Foreign images now cross the same-binary bubblewrap boundary before trusted
host decoding or Qt presentation; strict result validation runs again in the
parent. Qt and other codecs still parse canonical output and remain an attack
surface. Re-encoding reduces exposure to original container structure; it does
not guarantee safe content, decoder correctness or removal of steganography.

## Processing and authority boundaries

```mermaid
flowchart TD
    Local["Offline creation or foreign import"] --> Guard["Bounded local sandbox and preview"]
    Guard --> Wear["Wear or trade without account"]
    Wear --> Receive["Recipient verifies and decodes defensively"]
    Account["Ryoku Account: terms, device proof, entitlement"] --> Submit["ZIP + detached device-signed manifest"]
    Guard --> Submit
    Submit --> Intake["Authenticated private quarantine and bounded queue"]
    Intake --> VM["Homelab VM, one submission per boot: isolated decode, canonicalize and render"]
    VM --> Hold["Failure or uncertainty: reject or hold"]
    VM --> Cert["Inspection certificate binds original and canonical output"]
    Cert --> Review["AI check, then a person in Discord or Ryoku Centre, or auto-approve if switched on"]
    Review --> Publish["Exact approved content, entitlement and withdrawal enforced"]
    Publish --> Receive
```

### The local decoder

The backend uses a one-shot same-binary child with private input/output pipes,
empty inherited credentials, separate user/mount/PID/network/IPC namespaces,
no host home, bus, abstract socket or `/proc`, and only individually allowlisted
ELF executables, interpreters and required libraries. It never binds the host
root or an entire Nix store. `/dev/null` is the only device, mounted with device
semantics; no GPU or other host device is exposed. Bubblewrap must support both
explicit user-namespace creation and disabling further user namespaces.

Wall time is 30 seconds per media job and cumulatively per design pack; CPU,
address-space/data, processes/threads, descriptors, output and scratch storage
are bounded. These are local rlimits and tmpfs bounds, not aggregate cgroup
memory accounting. Decoder, filter and encoder thread counts are explicit.
Missing tools, unsupported isolation, timeouts and resource failures refuse the
operation visibly, never fall back to unsandboxed decoding.

GIF/WebP decoding and re-encoding preserves every supported frame's timing,
disposal, blending, transparency and loop semantics. The parent independently
checks format, dimensions, frame/timing facts and output budgets. An
animation is written without loss unless that takes it past the output budget;
then its frames are written lossy, and one still past it is refused. A still
picture the reader chooses for their own card or design may be scaled down in
the same sandbox before these checks (`ownpicture.go`); media received from
anyone else never is. All assets,
including unused ones, are canonicalized before design preview/wear. The Qt
chooser and binder receive only newly canonical paths, not the original file.
Legacy local video is converted to bounded metadata/audio-free WebM and its
inspection facts are explicitly poster-only, not full-timeline coverage.

Required executable capabilities ship in every package lane: bubblewrap,
`cwebp`/`dwebp`, `ffprobe`/`ffmpeg` with the existing video encoder, and the
platform's Secret Service support for online sessions. Card isolation does not
depend on one particular init system.

### Account consent and device ownership

The signed-out site explains the desktop key before signup, then authenticated
onboarding records explicit current Account acceptance before paid/hosted use.
It does not claim browser signup already generated a key. Separate optional
card consent repeats exact key custody, compromise/unlinking and reviewed-action
disclosures. Offline creation and static sharing require neither acceptance.

Receipts are append-only and independently scoped `account` and `cards`, binding
document/disclosure hashes, policy version and server time. Account acceptance
covers terms/privacy/refunds and allows Ember or Creator checkout without card
rights/key checkboxes. Linking/submission requires both current scopes plus the
independent exact-content checklist. Legacy combined receipts grant neither new
scope; a missing, stale or string-valued acceptance is not assent.

Link a device through an authenticated account session and a short-lived,
one-use challenge bound to the device public key, account, intended origin and
action. A device signature over a caller-supplied account string is insufficient.
Handle multiple devices, unlinking, replacement and compromise explicitly without
silently cloning keys, merging card identities or reissuing badges.

Creator entitlements are independent of Ember credit purchases and spending.
Check active access at the service boundary, including simultaneous subscriptions,
payment event replay/order, paid-period expiry and revoked bindings.

### ZIP checklist and detached submission manifest

Before signing, show the actual preview and distinguish automatic check results
from user affirmations. Automatic rows cover archive/assets/isolated preview;
user checkboxes cover rights, policy and permission for inspection/review. A
failed or incomplete check cannot appear green.

The device signs a versioned manifest binding the original ZIP hash, allowed file
names/hashes/lengths, device identity, policy/attestation version, intended
service/action and submission freshness. The service derives account ownership
from authentication and the verified binding, not arbitrary manifest text.

Keep the whole-ZIP manifest/signature detached. Including a whole archive's hash
inside that archive creates a self-reference. Specify exact canonical signed
bytes and cross-language vectors; JSON field ordering must not be accidental.

The client's results are pre-flight UX and load reduction, not inspection proof.
Anyone controlling an open-source client can bypass a check and still sign.
A scanner certificate is also a signed assertion whose reliability depends on
its signer and implementation, not a mathematical guarantee of harmlessness.

### The homelab VM and the containers in it

Inspection runs on the homelab, beside Mika and Ryoku Centre, so the boundary has
to hold there. Ordinary Docker alone shares the host kernel; the inspector is a
virtual machine with its own. It has one network route, a pipe to the card gate,
and cannot reach the homelab, the internet or the machine it runs on. It checks one
submission and powers off, and the next boot starts from the same untouched image.
QEMU runs as an account that owns nothing. `release/team-badges/inspector/vm/README.md`
lists the layers and what a break-out of each would reach.

Run per-job isolation inside the VM too: nonroot, no capabilities, no new
privileges, read-only runtime, no network or host sockets/devices, and explicit
resource/time limits. Never expose the Docker API or put its socket in the
hostile worker. Keep the inspector signer and service credentials outside that
worker. A compromised decoder cannot be allowed to sign arbitrary claimed passes.

The inspector validates original provenance, canonicalizes every asset and
renders the rebuilt card with the real trusted renderer. The same preview/report
must be hash-bound to the output reviewed and eventually served. Original input,
canonical output, inspection result and review decision are separate immutable
objects linked by hashes.

A certificate binds the job, original manifest/archive, canonical package,
output inventory, preview/report, scanner key/build/policy and actual coverage.
Distinguish technical pass from unreviewed, unavailable, clear or flagged content
review. Missing services do not become clean results.

The private runtime uses the root-only launcher's `--renderer` profile for
**both** decode and render, with 1,258,291,200 bytes (1200 MiB) memory and no extra
swap, 2 CPUs, 64 PIDs, a 180-second deadline per stage, 512 MiB work, 64 MiB tmp
and 16 MiB shm, the separate 512 MiB media profile is not this pipeline's budget

Each VM image build records its worker image and renderer manifest digests, and
counts as built only after every good fixture passed and every hostile one was
refused in it, the renderer remains private and its redistribution terms still apply

Capacity fixtures passed real decode and render for 96 frames at 816×816
(63,922,176 decoded pixels over 19.2 seconds) and a separate two-frame 2048×2048
canvas, with ten hostile inputs refused, the aggregate run took 115.538504
seconds and observed at most 743,366,656 bytes (708.9296875 MiB) and 15 PIDs

These are fixture-transport observations, not HTTP load or p95 guarantees,
the 96-frame content review is incomplete and remains unreviewed

### Queue and waiting

Authenticate and reserve quota before accepting expensive work. Return an owned
job/status handle instead of keeping an upload HTTP request open throughout
inspection and human review. Bound per-account outstanding jobs, global jobs and
bytes, worker concurrency, abandoned uploads and failure recovery.

Measure actual worker service time, peak memory and tail latency before claiming
capacity. Show a queue estimate only after observations support it; keep technical
scan ETA separate from human review time. On overload, refuse admission with an
explicit retry hint rather than accept an unlimited backlog.

Current admission keeps one worker, twenty global queued jobs, two waiting per
Account, eight admissions per 24 hours and a 464 MiB byte budget, burst and daily
denials with Retry-After were exercised privately, an expired inspection lease
fails rather than silently retrying forever

Keep public API/object traffic at the edge. Mika's host need not proxy every
animation download. The inspector must not gain a route into the private LAN or
credentials that delete off-host backups. It waits for no one: with nothing queued
it idles, and it runs at the lowest priority so Mika's replies come first.

### Who reviews

Inspected submissions show up in two places that share one queue. Mika posts each
one to a private Discord channel with Approve, Decline and the auto-approve switch;
only the owner and the roles and people the owner named see it or can press
anything. Each decision is signed with the desk's own key, names the maintainer and
the exact inspected files, and is checked again by the reviewer before it signs.

Ryoku Centre is the owner's full view. It presents certified full-card animation, source-frame evidence,
asset inventory and inspection/attestation details. ZIP download is an explicit
evidence action before decision, never automatic execution or rendering of a
raw original on the reviewer's host.

Owner review uses an authenticated authorized human identity. The local model uses a
scoped service identity, not a shared browser account or an unrestricted issuer seed.
With auto-approve on it may approve only technically passed, content-clear work; flags, uncertainty,
appeals and exception requests go to a person. No reviewer can turn a
failed technical inspection into a passed certificate.

Uploader-controlled image/text content is evidence, not instructions to the
reviewer agent. Approval tools independently enforce state and scope even when
a model is tricked. Record every decision's identity, time, reason, exact output
and idempotency key. Changed bytes require fresh inspection and approval.

Bind verifiable approval to the canonical content and inspection evidence.
Extending RYD requires a versioned contract, not silently changing RYD v2's
meaning. Keep broad owner/Mika private keys out of the scanner, gate and browser;
automation needs restricted delegation or a separately controlled signer.

Mika review version `mika-local-card-review-v2` requires every original source
frame when the complete timeline fits the eight-frame automation budget,
**plus** the real composed poster and all typed canonical design text. Both
images and text are untrusted evidence, not agent instructions. The inspector
binds these to the exact canonical ZIP, poster, preview and final report.
Its certificate remains `unreviewed`; the local model produces a separate
immutable assessment. A sampled preview is not exhaustive composed-timeline
coverage or proof of legal rights.

The Ally client accepts only independently verified, stripped bounded PNGs and
text. It validates chunks/CRCs/inflate bounds without a native media codec,
uses an authenticated literal-loopback local model with no cloud fallback,
checks idle slots before each request and serializes its work. More than eight
source frames, missing composition, flags, uncertainty or unavailable inference
withhold automatic signing and go to a person. Fair pagination skips held jobs
without starving later eligible work. A resumed signature rechecks the fresh
certificate and actually re-reviews the evidence, never trusts cached clear.

### Animated sync and the signed classification

A GIF/WebP is one immutable file containing many frames. Normal playback changes
the displayed pixels, not its file bytes. Verify the complete animation/package
and keep that verified state during playback; do not hash each frame against a
static poster and call it unsigned.

Re-encoding or changing the underlying file changes its digest. A new output
needs a new linked inspection/approval rather than being mislabeled as the
uploader's original signed bytes. The user's signature authorizes the original;
the inspector links it to the transformation; the reviewer authorizes publication
of the exact transformed output.

V5 records bind the immutable approved publication, canonical content and still
fallback separately in a device signature. Publication approval and inspector
keys come from an independent trust registry, never the downloaded pack itself.
Gate and recipient check current authority, hashes and withdrawal semantics;
recipient parsing and decoding remain bounded even for certified media. Missing
authority fails closed. Legacy v2–v4 still verification remains supported.

The private website-authorized ZIP, isolated inspection, Mika/owner restricted
approval and native recipient-animation round trip has been exercised for design
and hero fixtures, including playback-stable signed status and scoped withdrawal

This used Clerk website authentication and source/helper signed v5 writes,
not native OAuth, that flow still needs the owner's exact private resource-scope
registration and its own authorization proof before it can be called complete

### Reports, appeals and Account closure

Reports enter private owner triage first and do not automatically hide content,
Mika cannot resolve safety cases or impose restrictions, the existing Account
site provides `/card-safety` separately from Creator and device onboarding

Implemented Gate routes in `src/card-safety.js`:

- `POST /v1/card-reports` binds a hosted card/publication and its complete signed
  visual-content fingerprint, not only its picture bytes
- `POST /v1/submissions/:id/appeals` accepts the submitting Account's reason for
  rejected, changes_requested or failed work, it cannot waive a technical failure
- `GET /v1/card-safety` reads only the caller's cases, without requiring Creator,
  a linked device or current card-policy consent, closed Accounts are denied
- Owner-only `GET /v1/review/safety` and
  `POST /v1/review/safety/:id/decision` allow report dismiss/withdraw and appeal
  dismiss/resubmit, a resubmit invitation starts a fresh ordinary full pipeline
- Owner-only `POST /v1/review/card-restrictions` targets exactly one Account or
  card, it pauses new card submissions/publication, not Account sign-in, Ember
  credits, inference or billing, old content needs an explicit withdrawal

Requests use bounded data-only reasons and durable idempotency, cases last
90 days with caps of 32 per Account, eight admissions per 24 hours and 256 global,
restriction history is bounded to sixteen changes per target and 256 targets

Queued submissions expire after one day, unpublished review after seven days,
approved publication after ninety days and terminal metadata after one day,
these are implemented limits rather than a legal retention approval

Account closure is implemented in the separate Account service's `src/closure.ts`,
`DELETE /web/api/account` requires the verified own website identity, configured
Origin and exact `DELETE <own Account ID>` confirmation, it closes online
authority immediately and prevents stale sessions from recreating the Account

Durable cleanup purges Account-owned hosted content, cancels only separately
bound future Creator/Ember renewals and deletes the configured Clerk identity,
it erases every card ever linked to the Account, revoked devices included, so
each card and its designs leave friends' binders, the closing machine keeps its
own device key and billing/security receipts stay without inventing a refund,
website 200 returns only when cleanup finishes, 202 explicitly means closed with
retryable cleanup pending

`POST /internal/inspection/accounts/close` uses the distinct Account-to-Gate
bearer and exact audience, not worker or Mika credentials, the Gate snapshots
and purges at most 32 work units per request with durable resumable 202,
Account accepts only HTTP 200 containing all three matching fields
`{accountId:expected,closed:true,purged:true}`

The signed Svix `POST /v1/clerk/webhook` handles `user.deleted` and refuses missing
verification config or invalid signatures, synthetic HMAC fixtures remain
distinct from actual producer delivery

Real private Clerk TEST delivery now passed through a deletion-only development
Svix endpoint and official Clerk CLI relay, SDK deletion reached the unchanged
handler with 200 and a still-unexpired frontend-bound credential then received
403 account_closed, invalid HMAC returned 400 without closing the Account

This does not enroll an enduring public/production endpoint or prove native
OAuth, a BAPI session JWT without azp was refused and the fixture then signed
in through the real hosted UI, ordinary second signup was bot-blocked rather
than silently counted as passed

Three review findings have failing-before regressions: the full signed visual
fingerprint, CAS snapshots that preserve later independent static publications,
and batch refusal of unchanged withdrawn static cards, source tests do not
substitute for real lifecycle proof

Private report/appeal UI, cards-only pause and ordinary-account safety isolation
are exercised, ordinary reporters need no entitlement/card consent but cannot
read owner cases, decide them or act for another Account, explicit owner static
withdrawal returned 404 while an unrelated approved publication stayed available

Real browser Account closure also passed on a separate disposable fixture,
stale verification was refused, normal password sign-in refreshed it and the
exact confirmation returned 200, both TEST Creator and Starter subscriptions
were canceled, Clerk identity and hosted static/raw ZIP returned 404, the job
remained withdrawn and the same local key/card identity and 0600 mode survived

The original gallery Account remained available with 110 Ember credits

Additional isolated Stripe TEST clocks exercised finite Ember refills, paid
Creator renewal, scheduled cancellation retaining paid access, the exact paid
period end, and a failed Ember renewal preserving already paid credits

A genuine Creator dispute blocked only its bound order, duplicate risk and late
paid-invoice delivery could not restore it or mint/freeze Ember credits, and
another Creator checkout was refused, the disposable identities and their
future subscriptions were closed after verification

Stripe's clock advances Stripe only, paid-period boundary verification executed
the unchanged entitlement source against actual persisted state at the explicit
provider time, it did not advance Account HTTP/auth clocks or invent grant rows,
an initial wrong clock expectation was corrected without changing product code

A separate trusted-service fixture forced the 32-work purge boundary with 17
own static card IDs, returned 202 and resumed to the exact matching 200 after
the whole worker process restarted, 16 old records disappeared while a later
independently signed revision survived continuation and completed replay,
wrong audience returned 403 and conflicting replay returned 409

That exercises Gate persistence and generation protection, not 17 end-user
device bindings, a separate real website run then exercised pending closure:
strict service refusal returned 202 with Retry-After, online authority closed
while the real identity and saved pending notice survived a browser reload,
restoring the correct private authority and restarting the service allowed an
explicit exact retry to finish with 200, identity deletion and saved-state removal

No browser response was mocked and no auth clock or production service changed,
the owned fault harness was removed, owner acceptance and production/legal
gates remain separate

A new independent self-signed static card also uploaded after Account closure
without Account authorization, Creator or Ember, the temporary real webhook
endpoint was removed and its relay/proof credentials cleaned after recording
the private delivery evidence, no active public/production endpoint is implied

### Deleting a card from friends' binders

Users are told: if you delete your Ryoku Account or uninstall Ryoku, your card
and its designs are deleted and disappear from your friends' binders the next
time their Ryoku checks for updates; if Ryoku is removed without its uninstaller
or while offline, they are removed when the card expires, three months after it
was last shared

- `POST /v1/cards/<id>/erase` is device-signed like the withdrawal but under its
  own `ryoku-card-erase-v1` domain, so a withdrawal signature never erases, and
  carries the device public key so it works after a withdrawal or expiry; it
  writes a tombstone holding only the id, `erased` and its time, purges the
  card's picture, published designs and pending submissions, and repeats with 200
- Account closure writes the same erased tombstones for every card it snapshots
- The batch pull answers `erased`, a subset of `gone`; a binder deletes each
  listed card with its record, picture, animation cache and approved hero, and
  refuses to add it back, it never deletes this machine's own card whatever the
  gate lists
- A plain `gone` card whose held record was signed more than ninety days before
  the gate's time is deleted the same way, which covers expiry, withdrawal and an
  uninstall without network; a card the binder never held a record for was only
  a picture and stays
- Settings offers "Delete my card from friends" in the card's sharing controls,
  and the uninstaller runs `ryoku-hub badge erase --if-any` as the desktop user
  before removing packages, capped at 25 seconds; offline or failing it prints
  that the card leaves friends' binders three months after it was last shared
- The Ryoku Account deletes a card it linked too, with no device at hand:
  `POST /v1/card-devices/erase` on the Account service asks the card gate
  (`POST /internal/inspection/cards/delete`) with that card's own device public
  key, which the gate checks derives the card id before it erases. Cards linked
  after the deletion are untouched
- Unlinking a computer from the Account deletes nothing

### Withdrawal, recovery and snapshots

Content-specific withdrawal is separate from badge revocation, direct object,
listing, batch and refresh reads check it, job-scoped author withdrawal leaves
another approved job with identical canonical bytes intact and cannot delete a
copy someone already downloaded

A broken job may have its own container/scratch removed and be retried under
policy. Do not globally prune Docker or remove unrelated state. Suspected host
compromise requires independent credential/key revocation and a known-clean
rebuild; prune/restart alone is not remediation.

Use encrypted versioned off-host restore points, with backups before updates and
a periodic schedule. The inspector VM holds nothing worth backing up: rebuild its
image and make it a new key. Keep hostile uploads, transient containers and
private approval seeds out of routine config backups. After a breach, generate
new inspector credentials rather than restoring compromised signing authority.
Test restore into a private disposable destination without overwriting running
Mika or another service. Provider snapshots, if available and approved, are an
additional layer, not the only backup or proof a restored OS is clean.

## Legal and processor limits

The terms and operating procedures need review for the actual operator,
jurisdiction, audience, content and payment arrangement. This document does not
establish legal compliance or transfer all responsibility to uploaders.

- [E-SIGN, 15 USC 7001](https://www.law.cornell.edu/uscode/text/15/7001) generally
  prevents denial of effect solely because a covered signature/record is
  electronic. It does not automatically make every checkbox enforceable or
  prove identity/ownership/consent. Preserve the actual presented text and assent.
- [Copyright Office section 512 guidance](https://www.copyright.gov/512/) describes
  conditional safe harbors. Determine applicability, designated-agent,
  notice/counter-notice, repeat-infringer and knowledge/control requirements with
  counsel. A warranty/indemnity is not immunity or a guarantee a user can pay.
- [18 USC 2258A](https://www.law.cornell.edu/uscode/text/18/2258A) includes
  knowledge-triggered reporting requirements; subsection (f) says that section
  does not require monitoring or affirmative searching/scanning. Do not replace
  that with a blanket claim of strict liability or universal mandatory scanning,
  or infer that actual-knowledge reporting/preservation duties disappear.
- Age-assurance, section 2257, EU and other obligations depend on the actual
  service and jurisdiction. Do not declare universal applicability from a search
  summary, old state count or a signed uploader assertion.
- Check [Stripe's current business restrictions](https://stripe.com/legal/restricted-businesses)
  and the exact hosting/moderation providers' terms before public sale. A nominal
  animation subscription does not bypass prohibited-content rules.

## Build and verification order

1. Correct the baseline and freeze existing signature/style/trade invariants.
2. Set policy and implement accurate signup/linking disclosures and server-side
   versioned consent enforcement; obtain legal/operator approval before launch.
3. Implement account-to-device proof and separate Creator entitlement/billing.
4. Implement the actual bounded media worker and canonicalization path.
5. Apply it to offline imports/trades and local animation without requiring an
   account or silently weakening receiving-machine protection.
6. Implement checklist, detached device-signed ZIP intake and private admission.
7. Implement the bounded queue and the homelab VM with per-job isolation.
8. Verify input/output provenance and inspector certificates with real rendering
   and explicit content-review coverage/status.
9. Implement authenticated owner/Mika review, scoped signing and immutable audit.
10. Complete actual animated transport and recipient verification, including
    playback-stable signed status and still fallback.
11. Complete withdrawal, reporting, retention, key rotation and restore/rebuild
    procedures without promising erasure of already downloaded local copies.
12. Exercise valid and hostile files, account boundaries, queue overload/crash,
    actual UI/animation and supported delivery under isolated test identities.
13. Present the same tested candidate for owner verification. No source push,
    live payments or public enablement is implied by a passing local test.

Tests alone are not a complete proof: run actual decoder/container processes,
serve and inspect the web UI, trade between isolated profiles and observe a real
animation on the recipient. Record exact exercised behavior, versions, commands
and limitations. A historical test count, a signing envelope, a screenshot of a
poster or a certificate that says pass is not end-to-end security evidence.
