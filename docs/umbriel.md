# Umbriel Roadmap

This roadmap covers Ryoku support for the Umbriel compositor. It tracks the
seam provider, the compositor config payload, the keybind set and the settings
that reach the compositor. Each phase states the change and what done means.
A phase closes with a working live session and a passing gate, not with a file
that merely parses.

Base: `0e2466da9` (hyperion, v1.1.1). Validated against Umbriel 1.0.0
(`7bf60c5823f2`), and re-validated against Umbriel 1.1.0 and
xdg-desktop-portal-umbriel 1.1.0 for the v2 agent features (see "Computer use
and agents" below); packaging tracks each distribution's upstream stream
(`umbriel` in Arch `[extra]`, `umbriel>=1.0.0` in Void's UniversalRepository,
and `umbriel` 1.1.0 in Fedora's Terra). UniversalRepository still
serves 1.0.0 (checked 2026-12-17). Its IPC commands, actions and config fields
match 1.1.0's apart from three new fields Ryoku does not write, so the agent
fixes below apply there too; they were measured on 1.1.0 only. Fedora used
Terra's `umbriel-nightly` pair until 2026-12-17, but that pair stopped at a
2026-12-10 snapshot (`3952b45`, before 1.1.0). The RPM now requires Terra's
stable `umbriel` and `xdg-desktop-portal-umbriel` and obsoletes the nightly
pair, so an ordinary `ryoku update` or `dnf upgrade` swaps a nightly box over.

## Where we stand

The desktop boots on Umbriel with the bar, dock, wallpaper, launcher, game bar
and native overview. The provider speaks Umbriel's JSON-lines IPC, the config
tree follows the same shipped and seeded split as niri, and niri's keybind
table is the reference for the scrolling layout.

The provider is offered everywhere the others are. The compositor and its
portal are not Ryoku builds in any lane: Arch and CachyOS take them from
[extra], Fedora from the Terra repository, and Void from the
third-party UniversalRepository, each enabled by the installer and by
`ryoku wm use` through `ryoku-host repo enable`. The seam's package-source
table names the source per distribution, and the Hub switch sheet and the
CLI preview say plainly that the compositor is not maintained by Ryoku. A live Umbriel session is still detected from `UMBRIEL_SOCKET`.

Claimed capabilities: workspaces, window geometry, window float and
workspace map, workspace move-to-output, window and layer rules, animations,
palette border, cursor set, tiled layout, output power, monitor config, output
HDR, session exit, native overview, overview state, touchpad toggle, night
light, targeted window control, persistent screen capture, keyboard grab that
shares the pointer, and release binds. Adaptive sync is deliberately not claimed: Umbriel reports
`adaptive_sync: null` for every output here, so the row is hidden rather than
offered as a control that does nothing (the writer still honours a stored VRR
choice). `windowPlace` is not claimed either: Umbriel 1.1 moves a floating
window by id (`window-move-to --window`), but sizes only the focused window and
by a fraction of the output, so an exact rectangle is not promised, and
`windowFloat` alone no longer promises one.

Implemented:

- provider verbs for caps, state, watch, act, serve, apply, outputs, binds,
  defaults, session, schema and environment
- every official bind legend row in the config payload, following the niri
  scrolling layout on Ryoku; a chord-by-chord audit against
  the legend fixed the pin, display-cycle and wheel-workspace bindings. Every
  shared shortcut is bound, with the two pointer drags left to Umbriel itself
  (`TestEveryShippedShortcutIsBound`)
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
  `keyboardLayoutSwitch`, so the rows for more than one layout are shown and work live.
- provider input rows and the neutral focus row, written by `apply_wm.go` and
  declared in `schema.json`
- Key sounds settings, declared in `schema.json` and written from
  `wm.umbriel.keysounds` to the neutral `$XDG_STATE_HOME/ryoku/keysounds.conf`
  by `apply_keysounds.go`, with the engine off until enabled

The shell, Hub, CLI and wallpaper daemon reach Umbriel only through the seam.
No compositor name appears outside `ryoku/wm/` and the Umbriel payload.

## Effects

Umbriel's effects take the place of Hyprland's plugins. The provider declares
the `plugins` capability and answers `ryoku-wm-umbriel plugins` with `list`,
`check`, `pending`, `rebuild`, `add` and `remove`, so
**Windows > Window manager > Effects** is the same page: a list with a status,
a settings button, and one place to install and update.

- The list holds the presets packaged with the compositor, the known ones that
  can be downloaded, and anything added from a repository. A row is hidden when
  the installed build has no setting for it. Glass stays and says it needs a
  newer build.
- Downloads go to `~/.local/share/ryoku/umbriel-effects/<kind>/<name>/`. Each
  has a `source.json` with its repository and commit; **Check for updates**
  compares that commit. A failed download leaves the old copy in place.
- **Add** takes a repository with `<kind>/<name>/effect.toml` files, such as
  the community collection. An effect that names a file outside its repository
  is refused. A folder that already holds another effect is left as it is.
  Reinstall fetches the copy that is installed. It does not replace that
  folder with a known effect of the same folder name. Remove deletes that
  installed copy. A downloaded effect can be updated from the repository it
  came from, even when its preset uses a name Ryoku also knows. **Check for
  updates** then compares that copy with the repository it came from.
  `ryoku doctor` and `ryoku update` fetch a known effect again only when it
  is behind the commit Ryoku pinned. A newer commit in someone else's
  repository waits until Update is pressed.
- A saved effect the installed build cannot run is left out, and apply says so.
- On pacman systems the page can also switch to, and rebuild, the development
  packages of Umbriel and its portal, always together and in a terminal. The
  dialog says this page has no way back to the stable packages.

The settings sit beside what they change: glass and borders in **Window
style**, the pointer in **Mouse**, window and workspace effects in
**Animations**. **App rules** can choose or turn off glass for one app.
A community animation starts at the duration and linear easing it ships
with. A Duration or Easing already saved for that animation stays.

Umbriel cannot override part of an included preset. When a setting such as
**Glass look** changes one, the provider writes the whole preset to
`settings.toml` and leaves out its include. An effect file also loads the
effects it names, so each of those files is included once. When one of them
has been changed, the file that names it is written out as well, and the
changed preset is the only definition Umbriel reads.

### Blur behind clear windows

Umbriel skips blur where a window is less than 40% opaque
(`blur_ignore_alpha`), so an app configured to be clear got none. Ryoku sets
the cutoff to 0. The neutral blur switches become window rules that match
every window and come before all others, so an app rule or `user.toml` wins:

| Setting | Umbriel rule |
| --- | --- |
| Blur fully clear areas | `blur_ignore_alpha` 0, or 0.01 when off |
| Blur menus and pop-ups | `blur_popups` |
| See through to the wallpaper | `blur_optimized` |

**See through to the wallpaper** writes that rule only while **Cache the
blur** is on. With the cache off, the rule would hide the windows behind.

A window that paints itself fully opaque shows nothing behind it on any
compositor, unless its opacity is lowered. With the cutoff at 0, a window
that paints only part of itself, such as a round one, gets blur in the
unpainted corners as well.

### Audio border

The Audio border needs a spectrum feed. **Audio spectrum feed** in the list
installs one. It runs only while Audio is the selected border, and listens to
playback, never the microphone. If the feed cannot start, the rest of the
desktop settings still save, and the Audio row says the feed is missing or
not running. The feed stops when Umbriel's socket stops answering, and a
later Umbriel with another socket gets a new feed.

## Computer use and agents

Checked on Umbriel 1.1.0 in a headless instance with its own runtime dir and
session bus (`tests/umbriel/agent-computer-use.sh`, opt-in with
`RYOKU_NESTED_SMOKE=1`; `tests/umbriel/nested-smoke.sh` runs the same way).

- The globals agents need are there: `zwlr_virtual_pointer_manager_v1`,
  `zwp_virtual_keyboard_manager_v1`, `zwlr_screencopy_manager_v1` and
  `ext_image_copy_capture_manager_v1`. `ryoku agent` screenshots, clicks,
  types, reads AT-SPI, and its MCP server and stop bind work.
- `persistentScreenCapture` is claimed: Quickshell captures through
  ext-image-copy-capture there and binds no second `wl_output`.
  `keyboardGrabSharesPointer` is claimed: a layer surface holding exclusive
  keyboard focus leaves the pointer to every surface's input region.
- `targetedWindowControl` is claimed. `window.setFloating` reads the window's
  floating state and toggles only on a change. `window.moveToWorkspaceQuiet`
  focuses the window for `window-move-to-workspace-silent`, which acts on the
  focused window only, then gives focus back to the window that had it, or the
  workspace when it held none. `window.fullscreen` switches to the window's
  workspace, focuses the window, then sends the bare `window-toggle-fullscreen`:
  1.1.0 rejects a window field, and the toggle acts on the focused output,
  which `window-focus` alone does not move.
- The keyboard's window is the one the `windows` query marks `active`. Its
  `focused` flag is each workspace's remembered window, true on several at once.
- `releaseBinds` is claimed: a custom shortcut saved with release renders as
  `{ release = "<action>" }`, so push to talk runs as the keys are let go.
- A new virtual keyboard can lose its first keys: Umbriel 1.1.0 dropped about
  half of them. `wtype` waits 30 ms (`-s 30`) and the libei server's keyboard
  makes a roundtrip and waits 30 ms after its keymap before the first key.
- Umbriel drops `LIBEI_SOCKET` from every program it starts and refuses it in
  `[environment]`. The portal has no RemoteDesktop either, so Ryoku's libei
  server is the only input path for agents such as OMP. `ryoku-app` puts the
  variable back while `$XDG_RUNTIME_DIR/ryoku-eis-0` exists, and the provider
  leads every bind spawn it renders (shipped and custom) with the same shell
  guard, keeping a value already set. Autostart entries in `settings.toml`
  run before the shell has made the socket, so they take `ryoku-eis-0`
  without the check, as the session environment sets it. The static
  `autostart.toml` helpers get none when the user has no entries of their
  own.
- `pointerPosition` is not claimed: the IPC has no pointer query, and a layer
  surface mapped under a still pointer gets no pointer enter, so Oni Helper
  falls back to its anchor. `nestedSession` is not claimed: no caller uses
  `ryoku wm nest` today. `screenCastPixels` is not claimed: the portal's
  ScreenCast stream size on a scaled output was not measured.
  `cachedWindowBlur` is claimed because `appearance.blur.optimized` keeps a
  blurred copy; whether a child surface refreshes it was not measured. With
  `blursEveryWindow` (the first window rule in `defaults.toml`), the shell takes
  the safe side and keeps the visualizer and the all-in-one widget on the desktop
  until blur is off.
- A headless Umbriel started on the live session bus imports its
  `WAYLAND_DISPLAY`, `DISPLAY` and `XDG_CURRENT_DESKTOP` into the user manager
  and starts `umbriel-session.target`. Run test instances under
  `dbus-run-session` with their own `XDG_RUNTIME_DIR`; the nested smoke fails
  when the user manager's environment changes during the run.

The per-login helpers the other compositors run (keyring, power, GPU, lighting,
night light, snapshot restore, i18n, welcome tour) are in `autostart.toml`.
`settings.toml` is read later and its `general.autostart` replaces that list,
so `apply` writes the shipped helpers ahead of the user's own entries.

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
- the typed action request has a pinning test, because a wrong action name
  fails silently on a live compositor

**Where it is:** the legend, chord layout, 15 Mouse, Touchpad and Pointer rows,
the keyboard rows, the 7 provider input rows and the neutral focus row are done,
and the chord audit found no conflicts. The rebind writer is done: the provider owns the
shipped bind template, and `apply` renders every effective chord into
`rebinds.toml`, which is the only keybind table Umbriel reads. Rebinds, disabled
chords and workspace families reach the compositor; a rebind onto an occupied
chord is reported unhonoured instead of binding the key twice. Resolution
now matches niri's priority model (custom over rebound over static), so a
permutation of rebinds and a rebind onto a switched-off chord land instead of
being reported as collisions, and custom `desktop.keybinds` render into the
table and the legend. The generated table uses Umbriel 1.0.0's space-form
actions and validates with zero diagnostics against the installed binary.

## Phase 2: compositor settings and capabilities

**Change:** map the neutral desktop settings that Umbriel can express into its
TOML config. Add a capability only when a writer or action honours it. Leave a
setting off with a reason instead of showing a control that does nothing.

**Done means:**

- settings changed in the Hub survive a reload and a logout
- `apply` reports every unhonoured key with a full sentence
- `umbriel config validate` passes after every apply
- the capability list matches what the provider actually writes

**Where it is:** display arrangement (including HDR, SDR white and VRR
fields), native overview, touchpad toggle and the Mouse, Touchpad and Pointer
rows are done. The refresh rate is converted from Umbriel's millihertz to
hertz with the fraction preserved. Values the config cannot express are
dropped and reported unhonoured, so the generated files validate after every
apply.

The full parity pass then mapped every neutral key the other providers
consume where Umbriel has an equivalent: blur, borders (including the live
palette act), corners, shadows, dimming, fullscreen opacity, gaps, the layout
choice, window style, wobble, opacity rules, window rules, app overrides
(with shadow, which niri cannot write), layer rules, cursor theme and size,
gestures, environment, default apps and autostart. Hyprland-only keys with no
Umbriel equivalent (snap, glow, xray blur, resize corner) are reported with a
reason and left unmodelled, so their rows stay hidden as on niri. Exclusive
rows cover layout (struts, per-layout options, stacking drop zones), the
per-kind animation tables, input extras (tablet, touch, hover focus, drag
behaviour), overview, hot corners, effects selectors, general and screencast
options; every schema row is checked against the defaults tree and a writer
in tests. Known remaining gaps: the `tameMaximizeOnOpen` watch tamer,
per-workspace layout declarations and scratchpad declarations (both need a
list editor), effect preset/pool definitions (selectors only), and the
appearance keys listed above.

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

Registration is complete: the installers and the Hub switch offer Umbriel,
the variant packages pull the compositor from the repositories listed
above, and doctor repairs it like the other variants. The Ryoku-built
compositor packages (Arch PKGBUILDs, Fedora RPMs, Void templates) are gone;
the Void ISO fetches the UniversalRepository binaries into its offline
repository at build time instead.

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
| Generated keybind actions ignored by Umbriel 1.0.0 (colon dialect) | fixed, template converted and rendered tree validates clean |
| Permutation rebinds and rebinds onto switched-off chords reported as collisions | fixed, niri-parity claim resolution, regression tests |
| Deploy never laid the Umbriel tree, session ran built-in defaults | fixed, wm config query covers all providers |
| follows_mouse written as a boolean | fixed to the off/sloppy enum |
| Hub hid every modelled row on Umbriel (picker, gaps) | fixed, daemon canvasses all known providers for dead keys; offers stay gated |
| Hub/Settings sometimes opens slowly | reported repeatedly, not yet measured |
| `RYOKU_WM=niri` returns after a compositor switch and breaks the desktop | fixed and verified live after a switch |
| Ryoni's chats got no `LIBEI_SOCKET`, so OMP `/computer` had no input | fixed in Ryoni, verified on a nested 1.1.0 |
| Hub shortcuts page and Super+K ignored the user's rebinds and custom binds | fixed, the legend reads the store, regression test |
| Oni Helper's `--shortcuts` wrote niri config, so Umbriel had no Super+/ | fixed, see below |
| `window.fullscreen` always failed on 1.1.0 (`unknown field "window"`) | fixed, act test and nested checks |
| Agent keys lost from a new virtual keyboard (wtype and `ryoku agent eis`) | fixed with a keymap settle, nested checks |
| Programs Umbriel starts itself (keybind spawns) get no `LIBEI_SOCKET` | fixed for terminals and apps through `ryoku-app`, test and nested check |
| On Void, the runit session start runs from Umbriel's autostart, so the shell and every app it opened got no `LIBEI_SOCKET` | fixed, the session start puts it back before publishing; runit test and a nested autostart check |
| Custom `exec` binds, user autostart entries and `Mod+Alt+E` (yazi) spawn without `ryoku-app`, so they get no `LIBEI_SOCKET` | fixed: every rendered bind spawn puts it back while the socket is up, and every autostart entry puts it back before the socket exists; provider tests and nested checks |
| Fedora's Terra nightly pair stayed on a snapshot from before 1.1.0 | fixed: the RPM takes Terra's stable 1.1.0 pair and obsoletes the nightly one with its shell completions; Fedora 44 and 45 container upgrade and fresh-install checks |
| Session helpers (keyring, welcome tour, night light) never ran | fixed in `autostart.toml`, parity test |
| With two displays, `window.fullscreen` hit the other display's window, and "this window" or the quiet move's focus return could pick a window on a hidden workspace | fixed: the provider reads `active`, act and state tests, nested two-display check |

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

### App shortcuts

An app that installs its own shortcuts adds them with `ryoku-hub desktop keybind
add <keys> <command>` and takes them back with `remove`. They land in the neutral
`desktop.keybinds` list, so Umbriel, niri and Hyprland all render them. Add
refuses a chord the effective legend already uses. Oni Helper's `--shortcuts`
works this way, checked on a nested Umbriel 1.1.0 by pressing Mod+/ (Alt+/ there,
since a nested Umbriel moves Mod to Alt) and typing a question.
Umbriel 1.1.0 still has no pointer query, so `pointerPosition` stays unclaimed and
Oni places its menu from AT-SPI extents or its own pointer probe.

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
- a full apply from a long-lived niri-era store (10 rebinds, disabled chords
  and a custom bind) validates with zero diagnostics on Umbriel 1.0.0, and
  the nested smoke passes rendered validation, caps/state, an act
  round-trip and a virtual-output round-trip on a private instance
- after the parity pass, the same store and a fresh defaults-seeded store
  both validate with zero diagnostics; the fresh store reports nothing
  unhonoured, and the long-lived store reports only Hyprland-only keys with
  reasons; schema rows, defaults leaves and writers are cross-checked
- layout switching measured live on a nested instance: the generated
  Super+Shift+L cycle bind and the neutral `workspace.layout` act (the bar's
  layout menu) both set the active workspace's layout, state reports the
  effective layout back, and a non-active workspace or monocle is refused
  with a reason; `perWorkspaceLayout` stays unclaimed as on niri, because
  Umbriel's set-layout action carries no workspace selector
- on a nested Umbriel 1.1.0, the environment Ryoni gives OMP reached
  `ryoku agent eis` and its libei click landed; `ryoku agent` screenshots,
  clicks and MCP worked from that environment without `UMBRIEL_SOCKET`, and
  an agent started before the session found it through the user manager

Still to check before a PR: the packaging and delivery registrations in Phase 3.
The compositor-switch fix is a separate change from the port.

