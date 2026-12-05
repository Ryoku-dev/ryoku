# Umbriel Roadmap

This roadmap covers Ryoku support for the Umbriel compositor. It tracks the
seam provider, the compositor config payload, the keybind set and the settings
that reach the compositor. Each phase states the change and what done means.
A phase closes with a working live session and a passing gate, not with a file
that merely parses.

Base: `0e2466da9` (hyperion, v1.1.1). Compositor: Umbriel 0.1.0
(`fd0a6e9a2335`).

## Where we stand

The desktop boots on Umbriel with the bar, dock, wallpaper, launcher, game bar
and native overview. The provider speaks Umbriel's JSON-lines IPC, the config
tree follows the same shipped and seeded split as niri, and niri's keybind
table is the reference for the scrolling layout.

The provider is hidden until it has a published package: `wm.Providers()`
leaves Umbriel out unless `RYOKU_WM_EXPERIMENTAL=1` is set, so the installers,
doctor, materialize, the updater and the Hub's compositor switch never offer
or repair it. A live Umbriel session is still detected from `UMBRIEL_SOCKET`.

Claimed capabilities: workspaces, focus history, window geometry, window
float, output power, monitor config, session exit, native overview, overview
state, touchpad toggle, night light. Adaptive sync is deliberately not claimed:
Umbriel reports `adaptive_sync: null` for every output here, so the row is hidden
rather than offered as a control that does nothing. `windowPlace` is not claimed
either: Umbriel 0.1.0 has no action that sets a floating window's rectangle or
moves it to a named output, and `windowFloat` alone no longer promises one.

Implemented:

- provider verbs for caps, state, watch, act, serve, apply, outputs, binds,
  defaults, session, schema and environment
- every official bind legend row in the config payload, following the niri
  scrolling layout on Ryoku; a chord-by-chord audit against
  the legend fixed the pin, display-cycle and wheel-workspace bindings
- display arrangement and each-display settings, written to `monitors.toml`
- native overview through the compositor, with live window previews
- floating defaults at the designed sizes for Ryoku's own apps: Welcome,
  Settings, phone tools, update log, Ryostore, Ryoport, Ryoport SSH and
  the console/VNC clients; Ryotunes is left to choose its own floating state,
  as it is on niri, and its keybind passes the designed `-size`
- touchpad enable and disable through a watched optional include
- Mouse, Touchpad, Pointer and Keyboard settings, written from the neutral store
  into `settings.toml` by `apply_input.go`. The Keyboard rows cover layout,
  style, second layout and switch key, repeat rate and delay, and Num Lock.
  Umbriel's native multi-layout and XKB option support lets the provider claim
  `keyboardLayoutSwitch`, so the second-layout rows are shown and work live.
- provider input rows and the neutral focus row, written by `apply_wm.go` and
  declared in `schema.json`

The shell, Hub, CLI and wallpaper daemon reach Umbriel only through the seam.
No compositor name appears outside `ryoku/wm/` and the Umbriel payload.

## Phase 1: keybind and input parity

**Change:** make every official bind either active on Umbriel or reported with
a reason. Binds come from `ryoku/wm/binds.go` and the user's niri table. Input
settings from the neutral store map to Umbriel `[input.*]` keys. Rebinds land in
the generated `rebinds.toml` so a change in Settings reaches the compositor.

**Done means:**

- the Hub and Super+K show every row with an accurate chord
- every row is bound or carries a human reason why Umbriel cannot honour it
- a rebind in Settings changes the compositor binding after apply
- the input settings page round-trips a change through the live session
- the `msg` action dialect has a pinning test, because a wrong action name
  fails silently on a live compositor

**Where it is:** the legend, chord layout, 15 Mouse, Touchpad and Pointer rows,
the keyboard rows, the 7 provider input rows and the neutral focus row are done,
and the chord audit found no conflicts. The rebind writer is done: the provider owns the
shipped bind template, and `apply` renders every effective chord into
`rebinds.toml`, which is the only keybind table Umbriel reads. Rebinds, disabled
chords and workspace families reach the compositor; a rebind onto an occupied
chord is reported unhonoured instead of binding the key twice.

## Phase 2: compositor settings and capabilities

**Change:** map the neutral desktop settings that Umbriel can express into its
TOML config. Add a capability only when a writer or action honours it. Leave a
setting off with a reason instead of showing a control that does nothing.

**Done means:**

- settings changed in the Hub survive a reload and a logout
- `apply` reports every unhonoured key with a full sentence
- `umbriel config validate` passes after every apply
- the capability list matches what the provider actually writes

**Where it is:** display arrangement, native overview, touchpad toggle and the
Mouse, Touchpad and Pointer rows are done. The refresh rate is converted from
Umbriel's millihertz to hertz with the fraction preserved. Values the config
cannot express are dropped and reported unhonoured, so the generated files
validate after every apply.

## Phase 3: packaging and delivery

**Change:** ship the provider, config tree, portal routing and session drop-ins
as a variant package. Register the variant with the installer, updater and
doctor so an installed machine receives it and a switch can be undone.

**Done means:**

- `ryoku-desktop-umbriel` provides the compositor virtual and depends on the
  compositor, its portal backend, Xwayland and the night light backend
- every config file in the payload reaches users through materialize or a
  package
- the compositor choice appears in the installer and in the switch flow
- `ryoku-dev-verify-wm-isolation` and `ryoku-dev-verify-delivery` pass

**Where it is:** the portal conf and session drop-ins exist, and so does the
package recipe. Delivery no longer depends on the provider being offered:
`wm.AllProviders()` lists every provider the seam knows, so `ryoku materialize`
seeds Umbriel's four machine files once and renders `settings.toml` and
`rebinds.toml` for any laid-down tree whose provider binary is installed.
Without that, a hand-installed `ryoku-desktop-umbriel` shipped a `config.toml`
whose two required generated includes were never written, and Umbriel refuses to
start on a missing include.

Registration across the installers and the distribution payloads remains, and
`wm.Providers()` still leaves Umbriel out unless `RYOKU_WM_EXPERIMENTAL=1`, so
the installers, doctor and the Hub's compositor switch never offer or repair it.

## Phase 4: validation and release

**Change:** run the repository gates on the finished change and verify the
desktop by hand on a fresh Umbriel session. Record the result in the dated
journal before committing.

**Done means:**

- `go build`, `go vet` and `go test` pass in every touched module
- Lua, shell and QML checks pass where files were touched
- a fresh session shows the full desktop and the settings round-trip
- the commit uses `[ryoku] wm: ...`, stays under 72 characters and carries a
  plain-language release note
- the change is tested by hand before it is committed

## Known issues

| Issue | Status |
|---|---|
| Displays showed 60010 Hz instead of 60 | fixed and verified live |
| Adaptive sync offered on an output that cannot use it | removed, verified live |
| Invalid values written into the generated TOML | fixed, live matrix passed |
| Wrong-typed values broke the whole generated config | fixed, adversarial store verified |
| Provider IPC calls could hang on a silent compositor | fixed with a read deadline |
| Keybind chords disagreed with the legend | fixed, chord audit clean |
| Rebind collisions broke the generated keybind table | fixed, regression tests added |
| Shipped rebinds.toml seed could never be laid | fixed, now generated like niri |
| Hub/Settings sometimes opens slowly | reported repeatedly, not yet measured |
| `RYOKU_WM=niri` returns after a compositor switch and breaks the desktop | fixed and verified live after a switch |

The refresh, adaptive sync, TOML, wrong-type, IPC, keybind, rebind-collision
and rebind-seed rows are faults in the port and are addressed here. The slow Hub is an open observation that
may belong to the shared Hub rather than this port. The `RYOKU_WM` row is a
session-environment fix in a separate change.

### `RYOKU_WM=niri` returns after login

`start-umbriel` and `niri-session` import the login environment into the user
manager but do not clear `RYOKU_WM`, so after a compositor switch the previous
provider stayed forced and every Ryoku process aimed at a dead socket. Two
drop-ins in `ryoku/shell/systemd/user/` clear it before the compositor starts,
verified through a logout to niri and back.

An issue closes when the behaviour is fixed and verified on a live session,
not when the report is written.

## Validation so far

Done on the live Umbriel session, not just by parsing files:

- five input store variants and seven display layouts applied and validated,
  including empty, boundary, disabled, malformed, quoted and duplicate cases
- `output.enable on/off`, `output.cycle`, profile save/load/remove and malformed
  action arguments
- a display scale change through `ryoku-hub outputs apply` observed live, then
  reverted from backup
- the Displays page renders five sections and reflects VRR and refresh changes
- `go test -race` on the provider; all repo gates and vet pass
- the own-app float rules and the Ryotunes keybind were checked through real
  launches and `umbriel config validate`
- a chord-by-chord audit of every legend row, which found and fixed three
  wrong bindings
- rebinds end to end: a plain rebind moved the chord, a family rebind moved all
  ten workspace keys, a disabled chord disappeared, and an unexpressible chord
  was reported unhonoured; config validated after each
- rebind edge cases: two rebinds onto one target emitted it once with an
  unhonoured row, and a disabled rebind target was not resurrected
- watch events, act verb argument errors, output rotation, resolution and
  position changes, and `go vet` and QML lint on the touched files
- settings surviving logout: `ryoku materialize` left the generated files
  byte-identical, and the user confirmed a real logout/login kept mouse and
  touchpad changes
- the compositor-switch `RYOKU_WM` bug reproduced, was fixed with session
  drop-ins, and was verified through a logout to niri and back
- the Keyboard page renders all layout and typing rows from the live store;
  `umbriel keyboard-layouts` lists both layouts and `keyboard-layout-next`

Still to check before a PR: the packaging and delivery registrations in Phase 3.
The compositor-switch fix is a separate change from the port.

