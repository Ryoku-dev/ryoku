# Card system security

Cards are made and traded on the desktop. No server holds a card: Ryoku's team
service only lists, issues and revokes team badges. This guide records the trust
boundaries of what runs on the machine. A sealed `.ryocard` file is the one way a card's own
code travels: see [Card files](#card-files).

## Offline first

Creating, importing, wearing and trading a card needs no Ryoku Account. An
imported asset or a friend's card is foreign input whatever way it arrived: a
clipboard, a chat app or a USB drive. It needs bounded parsing, isolated decoding
and defensive rendering.

### The reader's own QML

Card Studio lets the reader draw on their own card with QML. That is code with the
reader's rights, so the boundary is where a file can come from and where it can go:

- It comes in only through `studioImportQML` (`studio.go`), when the reader brings in
  a file of their own: the inspector, a drop on the canvas or `ryoku-hub studio
  import`. Pasted code, a design pack, a `.ryoprofile` and a shared picture have no
  field that names one, and a project is refused when it names a QML
  file its own folder does not hold.
- It runs only from the project this machine wears or edits: `LayerItem.qml` and the
  face in `TradingCard.qml` load it from that project's `qml/` folder, and TradingCard
  loads `LiveWear.qml` for its own card alone, never for a binder card.
- It leaves only in a card file the reader makes. A bake draws QML layers to
  pictures and leaves a face out, pack checks refuse any file that is not a picture, and a shared still is drawn without
  the worn project. A GIF or picture the reader shares shows
  what it drew; a binder that adds one keeps a decoded still.

### Card files

`ryoku-hub cardfile` makes and opens `.ryocard` files (`cardfile*.go`). One holds a
card's QML, shaders, pictures and music, so opening one runs a stranger's code.
Four things stand in front of it:

- **The seal.** The contents are encrypted with AES-256-GCM under a random key and
  signed with the author's device key. The QR carries the key, the file's SHA-256
  and the author's public key. The file alone opens nothing, and a changed file or
  another file under the same QR is refused. Ryoku is open source, so the secrecy
  comes from the key: whoever holds the file and the QR can open the card. The QR
  text goes to every program on stdin, never in a command line.
- **The checks**, run when the card is made and again on the receiver's machine:
  size and file limits, names and types, QML imports, risky words, the signature,
  and whether this author was seen before. A failed check refuses the card. A
  warning is shown in red and does not block. A word scan cannot prove code is safe.
  The rows also say whether the maker wrote code: only a card whose single code file
  is, byte for byte, one of the faces Card Studio writes counts as no program.
- **The warning.** Card Studio (`src/flows/add-card.tsx`) and the Settings binder
  (`CardFileSheet.qml`) show every check. Add stays off for five seconds with the window
  in front, then needs a 1.5 second hold; both run the one gate in `CardSheet.js`. Nothing in
  the file is drawn before that. Card Studio shows the picture the key came in, which is the
  sender's word and proves nothing about the file. Card Studio's main process keeps the key text and refuses an
  add its own clock has not let through. `cardfile accept` takes the hash that `check`
  printed, so the file cannot be swapped after the reader looked at it.
- **The locked box** (`cardbox*.go`), the only place a received card runs. Two
  bubblewrap sandboxes hold a private Weston and Qt's `qml`: no network, no home,
  no session bus, no GPU device, a system call filter, and only the QML modules
  used for drawing. A box that passes 1.5 GiB of memory, 512 threads or 32 MiB
  of output is stopped. If a sandbox part is missing the card does not run.

The binder shows only the pictures the box drew, re-encoded by `ryoku-hub`.
**Play** opens the live card in the box's own window. The card owns everything
inside that window and could draw a false Ryoku screen there. The window's name is
"Weston Compositor - WL Untrusted card", out of the card's reach. Many desktops draw no
title bar, so the name may show only in a window list. The binder tells the reader not
to type a password there. Card Studio plays a card with code of its maker's own the same
way and never draws it in its own window. A kernel or Weston flaw could still break the
box, which is why the warning says it lowers the risk and does not remove it.

Nothing about a card file goes to a server, and a card is never updated on its own.

### The design inside a card file

A design without QML of its own travels in its card file as data under `design/`
(`cardfiledesign.go`): `project.json` and `assets/` exactly as a `.ryokuproject` holds
them, and `video.mp4` with its thumbnail time for a video card. The song is the card's
own `music.opus`. A receiver that does not know the folder plays the baked planes.

`accept` reads that folder with the strict reader of a `.ryokuproject`: no unknown
field, no QML layer or face, no picture a layer does not name. It then rebuilds the
design beside the sealed file, and nothing is used as it came: pictures go through the
import sandbox, the song and the video are decoded and encoded anew on this machine. A
design that does not read or rebuild is left out and the card stays a card. The binder
draws the rebuilt data with Card Studio's own renderer. `studio import-card <card id>`
copies it into the reader's designs when they ask for it.

`by` in `project.json` is the first maker's name as they wrote it on their own card. It
stays on every copy and on every card made from one. It is a name, not a proof: the
author key is what the checks vouch for, and whoever edits the file can change the name.
`from` is the name of whoever passed on a design that is not theirs, so a friend sees both
who made it and who sent it. Only the copy inside a card file has it.

## What runs where

| Part | Source | Responsibility |
|---|---|---|
| Team badge service | `release/team-badges/` | The signed badge list, issuing and revoking badges |
| Local backend | `ryoku/hub/backend/` | Device provenance, bounded media sandbox, offline imports and recipient verification |
| Studio and binder | `ryoku/hub/quickshell/components/about/` | Canonical-media presentation and card controls |

### Identity and who signs what

`devicebadge.go` generates a random Ed25519 seed in the local private
`device.key` file. The card ID is the first eight bytes of the domain-separated
SHA-256 of its public key, not `/etc/machine-id`.

Browser signup and signed-in Account status do not create a desktop key. Local
card tooling creates its key on the desktop when used.

A badge (`RYB`) binds a login and role to a device public key. Ryoku Centre
(the owner) or Mika signs that badge. The device signs its own prints. The badge's
signature and the device's signature are different authorities.

The Worker `OWNER_KEY` and `MIKA_KEY` variables are **public verification keys**.
The Worker verifies signatures; the existing owner/Mika private seeds do not
belong in its configuration. The desktop signs only as Mika, from a private key file
(`badgecrypto.go`, `badge issue|revoke --issuer mika --key-file`); owner badges are
signed in Ryoku Centre. That source alone does not establish the physical custody
of every deployed private key.

A device signature proves possession of the corresponding key and integrity of
the signed statement. It does not prove a legal identity, authorship, copyright,
consent of depicted people, or that a file was safely inspected.

### Still sharing

A shared still card carries its design in visible tick rulers. PNG metadata is
only a convenience; the image must remain restorable after chat recompression
strips that metadata. CRC and Reed-Solomon recover or reject damaged ruler data;
they are not a cryptographic signature and do not prevent an attacker from
creating a different valid code.

`cards.go` decodes a bounded picture, reads the rulers, re-derives a binder entry
and keeps the cropped picture window as a newly encoded PNG. Stored paths are
pinned to the card ID and checked as regular files. A ruler-only import must not
gain a badge, verified login or owner-only style from the pixels.

A friend's team badge comes from the team list (`GET /v1/list` on team.ryoku.dev,
kept ten minutes) and is matched on the card ID. A card ID is public and an
ordinary picture does not sign it, so the binder shows the badge only when the
card's own device key signed the print (`cardscenepin.go`). A revoked badge is
not in the verified list and shows nothing. When the list cannot be read the
binder says so (`badgeList: "offline"`) and shows no badge; nothing else fails.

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
team role. A team pin requires independent verification.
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
project JSON and editable archives.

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
are excluded from the protocol. Classic and project archive exports omit the clip.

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
their complete signed pixels. Old stickers and Classic editions have their own import rules. An unsigned legacy picture cannot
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
picture cannot inherit a pin. The pin authenticates
the author of this print only. It grants no role or approval and leaves
the Classic scanning path unchanged.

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
  independently by the sender and the recipient.

Foreign images now cross the same-binary bubblewrap boundary before trusted
host decoding or Qt presentation; strict result validation runs again in the
parent. Qt and other codecs still parse canonical output and remain an attack
surface. Re-encoding reduces exposure to original container structure; it does
not guarantee safe content, decoder correctness or removal of steganography.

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
platform's Secret Service support for Ryoku Account sign-in. Card isolation does not
depend on one particular init system.
