# Game bar

The game bar is Ryoku's in-game overlay: one passive surface per output that
sits above a fullscreen game, with a command deck and up to ten cards for
capture, performance, system load, tasks, media, Discord voice, audio, recent
captures, tactical quick controls and session timing. `Super+Shift+G` toggles it
on the focused monitor.

Everything is configured under `gamebar` in `~/.config/ryoku/shell.json` and
through **Ryoku Settings > Desktop > Game bar** (`ryoku-shell hub open
game-bar`). Changes apply live; the shell never restarts for them. The bar is
meant for a game, but nothing requires one: it opens over whatever is on that
monitor.

The overlay is drawn in the desktop's design language, like every other Ryoku
surface. The style chosen once in **Settings > Appearance > Style** sets its
cuts, planes, type and motion, and the colour source, light or dark, contrast
and tint chosen beside it dye it. Change any of them while the bar is open and
it redraws in place. The game bar has no style or colour setting of its own.

While the bar is open it takes the pointer across its monitor, so a click
beside the cards lands on the dimmed backdrop and leaves the bar open. It never
takes keyboard focus, so the game keeps the keyboard while the bar is visible
and Escape goes to the game. The bar has no close key of its own; press
`Super+Shift+G` again, or use the same shortcut from the keybind catalogue
(`ryoku-shell gamebar` toggles it from a terminal).

Nothing of the bar exists while it is closed and no card is pinned: the shortcut
builds the surface, and closing it tears the surface down once the fade ends.

## The command deck

Each design language places and draws its own command deck (`designs/<Style>Deck.qml`):
`lithic` welds a flush top engraved rule and bottom colophon tab to the screen
edges, `material` floats a bottom morphing capsule and Game Mode/REC FAB,
`adwaita` floats a bottom card with a corner close orb and shutter button, and
`fluent` floats an opaque top strip with gliding accent underlines.

Each module button toggles one widget; pressing it again hides that widget. The
set of open widgets is remembered, so the next press of the shortcut brings back
the same arrangement. Alongside the widget toggles are the **Wings**, **Grid**
and **Focus** arrangement presets, a snapping toggle, unpin all, settings,
live vitals, the clock and, on a machine with a battery, its charge. The overlay
hides itself before a capture so it is never in its own screenshot or
recording. A recording holds the bar away until it stops; press the shortcut
again to bring it back and use the Capture card's Stop button.

## Widgets

- **Capture** takes a region, window, monitor or all-monitors screenshot, and
  starts or stops the screen recorder with its elapsed time. It uses the same
  capture and recorder paths as the rest of the shell, not a second pipeline.
- **Performance** shows the machine's headroom while a game runs, with the
  resolution and refresh of the display's compositor mode. Ryoku does not read
  an in-game frame counter, so the card never claims one.
- **Resources** has a tab each for CPU, GPU and memory: the current reading in
  large numerals, the total it is out of, and a short graph.
- **Tasks** lists the five busiest of your processes by average CPU with their
  memory, and ends one through a two-step End. Desktop processes are protected,
  so the list cannot offer to kill the compositor or the shell it floats above.
  Other users' processes are never listed.
- **Media** follows the one now-playing pick the whole shell shares, with art,
  title, artist, transport and the track's lyrics when they are opened.
- **Voice** shows the Discord call (see below).
- **Audio** carries the same output and application faders as the audio menu.
  A level set here is the level PipeWire holds everywhere. The card grows with
  the list so every playing app stays visible, up to most of the screen height;
  past that the list scrolls. Drag the bottom-right grip for more room.
- **Gallery** shows the newest screenshots as their own thumbnails and
  recordings as titled play tiles, with a switch between the two lists and a
  button to open the current folder.
- **Tactical** groups quick switches (Game mode, Quiet, Awake, Night), power
  profile, brightness, network status and microphone mute in one card.
- **Session** provides a stopwatch with split intervals and a countdown timer
  with presets alongside the focused app's playtime today.

## Placement

Drag a card by its frame. A card released near a screen edge, a centre line or
another card pulls to that line; when nothing is near it falls back to the
snapping grid. The guide grid appears while a drag can snap. The grid button in
the strip turns snapping on and off, and the choice is saved.

All ten cards resize from the bottom-right grip. Card limits and deck scaling
clamp to the active monitor across `gamebar.scale` (0.5 to 2.0), and a card that
does not fit after a monitor change is pulled back onto the screen. Each card
keeps its own position and a resized card keeps its size, both in the persisted
state.

Snap reach, grid spacing, guide spacing and visibility, and the settle spring
are all adjustable; see **Settings**.

## Pinned overlay

The pin button in a card's title bar keeps that card after the bar closes.
Closing the bar leaves the pinned cards on screen and removes everything else.
Pinned cards are pictures while the bar is closed: they never take the pointer
or keyboard focus, so the game keeps both.

A pinned Voice card shrinks to a content-sized panel anchored to the screen
edge its full card sits against, so a card parked in a corner stays flush in
that corner instead of stopping at its full frame. It shows the channel, the
participants on an avatar grid, who is speaking, the mute and deafen state, and
the participant names if you keep them on. Because it is passive, change mute
or deafen from the Voice card in the open bar, not from the pinned panel.

Pinning is saved with the rest of the game bar state, so a pinned call survives
a shell restart. Turning the game bar off in Settings closes it and leaves
nothing behind.

## Discord voice

Voice reads the Discord client you are already in; it does not join a call or
need a bot. Two clients are supported, through two different paths.

### Official Discord

The bridge speaks Discord's local RPC. On the first connection the card asks
you to **Authorize Discord**. While waiting for confirmation (up to 60 seconds,
with a Cancel button), the overlay stays mounted, drops pointer input, fades
aside and shows a passive banner so you can confirm inside Discord and return
without losing the bridge. Ryoku can
then read the channel, participants and speaking state and can set mute and
deafen. The grant uses the public StreamKit voice RPC client with
`rpc`, `rpc.voice.read` and `rpc.voice.write` only. The resulting token is kept
in `~/.cache/ryoku/discord-voice.json` with mode `0600`; delete that file to
force a fresh authorization. Avatars are cached locally under
`~/.cache/ryoku/discord-avatars/` and sparse `VOICE_STATE_UPDATE` frames merge
against cached metadata so profile pictures do not disappear mid-call or when
switching styles or layouts.

The bridge also writes a runtime snapshot to
`$XDG_RUNTIME_DIR/ryoku-discord-voice-state.json` while a call is active, which
**Ryoku Settings > Desktop > Game bar** reads to show live call state and cached
avatars inside its preview stage and five layout cards.

### Vesktop and Equibop

Vesktop's local RPC proxy answers Rich Presence but not authenticated voice
RPC, so the shell cannot read a call from it directly. The game bar ships a
small Vencord companion that reads the call inside the client and publishes the
same state over a Unix socket in `$XDG_RUNTIME_DIR`. The Voice card detects the
missing companion and offers **Install voice companion**.

The installer closes nothing for you: fully quit the client first, including
its tray icon. It then clones Vencord (or Equicord for Equibop) into
`~/.local/share/ryoku/discord-voice/`, copies the companion into
`src/userplugins/ryokuDiscordVoice`, installs dependencies and builds the
client. It writes the built `dist` path into the client's `state.json`
(`vencordDir` for Vesktop, `equicordDir` for Equibop) after saving a
`state.json.pre-ryoku-voice` backup. Start the client again and the plugin is
enabled by default.

The installer needs `git`, `node` and `npm`; when `pnpm` is absent it enables
it through corepack or installs it into the user prefix. The first build takes a
few minutes. Running the installer again pulls the source and rebuilds.

The build tracks the upstream `main` branch at the moment it runs, and once the
client points at it the client no longer updates Vencord or Equicord by itself:
run the installer again to pick up upstream fixes. To go back to the client's
own build, quit it, restore `state.json.pre-ryoku-voice` over `state.json` (or
delete the `vencordDir` / `equicordDir` key), and remove
`~/.local/share/ryoku/discord-voice/`.

The bridge process runs only while the Voice widget is on screen, including
when it is pinned and the bar is closed. Hiding Voice stops the bridge; no
Discord socket is held when the widget is not in use.

## Settings

**Ryoku Settings > Desktop > Game bar** groups its controls into Game bar,
Look, Snapping, Guide grid, Settle motion, Discord voice and Pinned voice
overlay. Every control writes one key under `gamebar` in `shell.json` through
the shell daemon, which checks the range, saves it and hands it to the live
shell, so nothing restarts. `ryoku-shell hub open game-bar/<row>` opens the page
at one row, for example `game-bar/dim`.

The Look group sets only the overlay's own behaviour: the dim behind it, the
size of its contents and how long it fades. How its corners, planes, type and
colours look is the desktop's appearance, not a game bar setting.

| Key | Default | Effect |
|---|---|---|
| `enabled` | `true` | Turn the game bar on. Off, it closes and the shortcut does nothing. |
| `dim` | `0.62` | How far the game darkens behind the open bar. |
| `scale` | `1` | Scale the strip, cards and text together. |
| `fade` | `200` | Opening and closing duration in milliseconds. |
| `snap` | `true` | Pull a released card to edges, centre lines and other cards. |
| `snapReach` | `9` | How close a card must come before it snaps. |
| `snapGrid` | `24` | Fallback spacing when no line is near. |
| `guideGrid` | `true` | Draw the guide grid while a drag can snap. |
| `gridStep` | `48` | Spacing of the guide grid. |
| `gridAlpha` | `0.28` | Visibility of the guide grid. |
| `spring` | `3.2` | Settle stiffness after a drop. |
| `damping` | `0.58` | Settle damping. |
| `mass` | `1` | Settle weight. |
| `voiceAvatars` | `8` | Participant avatars shown before the list stops. A vertical stack shows fewer when the screen cannot fit them all. |
| `voiceLayout` | `"grid"` | Voice participant layout: `grid`, `pills`, `strip`, `spotlight` or `roster`. |
| `voiceVertical` | `false` | Participant layout: rows by default, or one column when on (`grid` and `pills`). |
| `voiceAlign` | `"left"` | Where a vertical stack sits: `left` or `right` (`grid` and `pills`). A horizontal row is always centered. |
| `voiceNameChars` | `12` | Characters of a name shown before an ellipsis. |
| `voiceDim` | `true` | Fade participants who are not speaking. |
| `voiceDimOpacity` | `0.5` | How far a quiet participant fades. |
| `voiceNames` | `true` | Names beside the avatars in a vertical stack, under them in a horizontal row, in the pinned panel. |
| `voiceAvatarSize` | `52` | Avatar size in the voice card and the pinned panel, in pixels. |
| `voiceBgOpacity` | `0.72` | Background opacity of the pinned panel. |
| `voiceControls` | `true` | Show mute and deafen state in the pinned panel. |

The compositor is untouched: the bar is a normal layer surface at overlay
level, with an exclusive zone of `-1` so it spans the bar and the dock.

## Troubleshooting

- **The shortcut does nothing.** Check that the game bar is on in Settings, and
  that its binding is still in **Ryoku Settings > Windows > Keyboard
  shortcuts**. `ryoku-shell gamebar` always toggles it when the shell is
  running.
- **The Voice card says Discord's voice socket is not reachable.** Start the
  client, wait for it to finish loading, then press Retry. The official client
  and Vesktop cannot both own the same RPC socket at once.
- **The card asks for a companion after Authorize.** The client is Vesktop or
  Equibop. Quit it fully, run **Install voice companion**, start it again.
- **The companion build fails.** It needs `git`, `node` and `npm`, and the
  client must be closed for the state file to be written. The last installer
  line stays in the card; rerun after fixing the tool or closing the client.
- **Authorization never completes.** Confirm the request inside Discord. If
  the prompt has gone stale, delete `~/.cache/ryoku/discord-voice.json` and
  authorize again.
- **The bridge stopped.** Press Retry; the shell restarts it with a backoff.
  If it keeps stopping, check that `python3` is on `PATH` and restart the shell.
- **A card is off screen.** Saved positions are clamped to the current output,
  but a large layout change can leave a card under the strip or at an edge;
  drag it back. Pinned cards reappear on the monitor saved in the state file.
- **A pinned card cannot be clicked.** That is deliberate. Pinned cards are
  passive while the bar is closed; open the bar to interact with them.

## Files

- `ryoku/shell/quickshell/shell/modules/gamebar/` the surface, strip, cards,
  design tone, Discord bridge and companion, and their layout tests.
- `ryoku/shell/quickshell/shell/services/GameBarStore.qml` persisted state,
  card order, pins, positions and sizes.
- `ryoku/shell/quickshell/shell/services/DiscordVoice.qml` the bridge process,
  participant model, reconnect and installer control.
- `ryoku/shell/quickshell/shell/services/Config.qml` the `gamebar` defaults and
  `setGameBar`, which patches one key through the settings daemon.
- `ryoku/hub/quickshell/pages/GameBar.qml` and
  `ryoku/hub/quickshell/schema/game-bar.js` the Settings page and its rows.
- `ryoku/wm/binds.go` and each compositor's bind table the `shell.gamebar`
  shortcut. Where the compositor has global shortcuts the bind presses the
  shell's `gamebar` shortcut directly; otherwise it runs `ryoku-shell gamebar`,
  which the daemon passes over the bus to the shell's `openSurface`.
- `ryoku/shell/quickshell/shell/ShellBody.qml` builds one bar per monitor while
  it is open or a card is pinned, and maps both routes to `GameBarStore`.
- `~/.local/state/ryoku/gamebar.json` the open flag, pinned set, card set,
  positions, sizes and remembered resource tab.
- `~/.local/share/ryoku/discord-voice/` the companion source build.
- `~/.cache/ryoku/discord-voice.json` the cached Discord token, mode `0600`.
