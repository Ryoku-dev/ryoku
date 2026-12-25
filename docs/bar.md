# Bars and the frame kit

Open **Ryoku Settings > Appearance > Bar** (`ryoku-shell hub open bar`) to
choose among the bars on this computer and see their screenshots; **Get more
bars** there opens RyoStore, which installs new ones. **Ryoku Settings > Desktop >
Subshells** applies a complete desktop preset instead. The bar,
dock and app launcher remain independent choices; see [subshells.md](subshells.md).

Ryoku ships Orpheus and Kairos. Optional designs come from RyoStore and stay
packed until selected. Nacre, Obi and Sumi are retired; their old built-in Hub
editors are removed. An installed optional design keeps its own settings UI and
exposes an IPC action through `[shell.settings]`. The active design's
**Settings** action opens it. Installing a design never applies it.

## The shared frame kit

The frame kit remains a platform API for designs that need edge rails.
`shell.barkit` exports `Bar`, `FrameEdge`, `FrameChrome`, `FrameMenuManager`
and related controls; `Ryoku.FrameBars` carries its configuration schema.
`modules/bar/Bar.qml` creates the requested rails from the normalized
`frameBars` object. A selected design must instantiate that kit explicitly;
the saved object does not create a second bar on its own.

Each edge has its own `enabled`, `size`, `reveal` and three axis-appropriate
zones. Horizontal rails use `start`, `center`, `end`; vertical rails use `top`,
`center`, `bottom`. Widgets must support their target axis. The default profile
enables the left rail and leaves the other edges disabled. The frame scene owns
input regions and exclusive zones so windows clear only the enabled rails.

A design that exposes rail configuration owns that editor inside its package.
Preserve unknown saved subtrees and write public settings through the daemon.
Do not restore a built-in `frame-rails` editor or add another configuration
writer. Shared appearance follows Settings > Appearance > Style; ordinary
surfaces use canonical cuts and palette roles, including `shell.barkit.StyleRect`
when porting Rectangle-based controls.

For new designs, start with the Store's
[modular guide](https://github.com/ryoku-dev/ryostore/blob/main/docs/modular-subshells.md)
and [porting walkthrough](https://github.com/ryoku-dev/ryostore/blob/main/docs/porting.md).

## Menus and popout cards

A rail widget reports its own rectangle to the monitor-local
`FrameMenuManager`, which owns one open surface per anchor per monitor. It
combines the widget and body mask regions so input lands where it should, and it
closes on Escape, a click outside, focus loss, or fullscreen.

Most status widgets open a popout card. Click the network, Bluetooth, battery,
audio, system-monitor, recording, or music widget and a card grows out of the
rail from the point you clicked, then melts back the same way when it closes.
The cards are not read-outs, they are the controls: audio is a full mixer
(output, input, per-app volume, and the Bluetooth codec), Bluetooth pairs and
connects devices and shows their battery, battery carries the gauge, the power
profiles, and a detail panel, network runs Wi-Fi, and the rest follow suit. They
share one skin from a card kit (`shell/modules/bar/popouts/PopoutCard.qml` and its siblings),
so every card opens, reads, and dismisses the same way.

Super+Escape opens Quick settings at the top right, under the bar. It is not a frame menu and its
layout is shared by every subshell and bar style (`shell/modules/sidebar/`, see
`docs/sidebars.md`). Installed sidebar plugins
appear under Extensions; placement and enablement live in Ryoku Settings > Apps >
Desktop add-ons.

`ryoku-shell menu <id>` opens a catalogued menu on the active monitor;
`MenuCatalog.js` holds the valid IDs, and anything else is rejected before it
reaches Quickshell. Asking for the menu that already owns an anchor closes it,
so a rail button and its command read as one toggle, and a different menu at
the same anchor replaces it safely. The keyring prompt and the voice toast are
daemon-owned, so they replace rather than toggle.

A card clears the rail it grows from and draws above the rails, so its body
never hides under rail chrome. Voice, keyring, and enabled plugin surfaces share
this same manager scene.

## Extending frame bars

1. Add a catalogued widget or surface with an explicit axis/anchor contract.
2. Add the matching finite IPC route if it needs a command entry point.
3. Keep menu body work gated by its `open` state and release it on close.
4. Preserve owner rectangles, mask regions, monitor locality, and identity-safe
   close behavior.
5. Add the behavior test and the Bar page label before exposing the new ID.

Do not introduce a parallel renderer, unbounded component loader, or direct
configuration writer.

## The 10-band equalizer

The equalizer is a platform service (`Equalizer` in `shell.services`, driven by
`ryoku-eq`); the card that draws it belongs to an item, for example QS Bar's
now-playing card. It has ten bands at the ISO octave centres from 31 Hz to
16 kHz, +/-12 dB each, with the eight presets (Flat, Bass, Treble, Vocal, Pop,
Rock, Jazz, Classic). Bands are live: a slider writes one PipeWire node param, so
the curve changes mid-note. `Flat` releases the equalizer entirely, and turning
it off is the bypass, for an A/B against the untouched signal.

It is deliberately **not** a virtual sink. `ryoku/shell/scripts/ryoku-eq` renders a
`libpipewire-module-filter-chain` graph of ten `bq_peaking` biquads and runs it as
a WirePlumber **smart filter** (`filter.smart`), which WirePlumber splices between
every playback stream and the real device:

- Nothing has to be re-targeted. Applications keep playing to the default sink and
  the filter attaches itself, including streams that are already playing and
  players that name the default sink explicitly (mpv, so also Ryotunes).
- No second output device competes with the speakers. A smart filter never
  qualifies as a default node, and the shell's `Audio` service hides the filter
  pair from the mixer, so the output list and the per-app list read exactly as they
  did before.
- Off means gone. The filter lives in the `ryoku-eq.service` user unit and only
  runs while the equalizer is on, so a desktop that never opens the card carries no
  extra node, and `PartOf=pipewire.service` carries a PipeWire restart through to
  it. Releasing it is not a kill: a player that loses its sink mid-track does not
  wait for it to come back (mpv, and so Ryotunes, treats it as the end of the file
  and skips on), so `ryoku-eq` marks the filter disabled, which is what makes
  WirePlumber relink every stream straight to the device, and stops the process
  only once the graph says nothing is feeding it.

The state is one file, `~/.config/ryoku/equalizer.json`, owned by the script; the
`Equalizer` service watches it and re-arms the graph on login, so a curve set from
a shell, a keybind, or a second monitor's card shows up in the card in front of
you. The script is the whole interface, if you want it from a shell or a keybind:

```
ryoku-eq get                    state as JSON (bands, preset, on, running)
ryoku-eq set-band <1-10> <dB>   one band, -12..12, live
ryoku-eq preset <name>          Flat|Bass|Treble|Vocal|Pop|Rock|Jazz|Classic
ryoku-eq on | off               start or stop the filter
ryoku-eq apply                  make the graph match the saved state
ryoku-eq retarget               follow a new default sink
```

A new default output (headphones in, a Bluetooth speaker connecting) is handed to
the running filter as node metadata rather than a restart, so switching devices
never cuts the audio the filter is carrying.
