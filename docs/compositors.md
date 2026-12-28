# Compositors

Ryoku is one desktop that runs on more than one window manager. The shell, the
Hub, the CLI and the lockscreen are the same code on every compositor; only a
provider underneath differs.

Today there are three supported compositors, Hyprland, niri and Umbriel.
Umbriel's compositor and portal come from distribution and third-party
repositories (Arch extra, Terra on Fedora, and the third-party
UniversalRepository on Void), never built by Ryoku; the seam's
package-source table names the source per distribution so switch flows can
say so (`docs/umbriel.md`).
Adding one more is a new provider and a new package, and nothing else.

This page is the contract in table form. The same job as a walkthrough, with the
traps that cost time on the second compositor, is in
`docs/adding-a-window-manager.md`.

## The seam

`ryoku/wm/` is the contract. Nothing outside it may name a compositor:
`bin/ryoku-dev-verify-wm-isolation` fails the build on `hyprctl`, an instance
signature, or an `isNiri`-style test anywhere else. Consumers ask what the
compositor *can do*, never which one it is.

A provider is one binary, `ryoku-wm-<name>`, shipped by
`ryoku-desktop-<name>`. It implements twelve verbs:

|Verb|Answers|
|---|---|
|`caps`|the capability manifest, workspace model, foreign shell interfaces, owned files, and package set|
|`state`|one snapshot: outputs, workspaces, windows, keyboard|
|`watch`|the same as a stream of frames, one JSON object per line|
|`act <id>`|one neutral action (`window.close`, `workspace.focus`, ...)|
|`serve`|`act` and `caps` as JSON lines on stdin, one reply line each, until EOF|
|`apply <store>`|write the compositor's config from the neutral settings store|
|`defaults`|the provider's baseline subtree of that store|
|`schema`|the settings rows only this compositor has, for Ryoku Settings to render|
|`binds [store]`|the effective keybind legend resolved against the store (the saved `~/.config/ryoku/desktop.json` when none is given, as the cheatsheet and the Hub ask), for the cheatsheet, the Hub and Kit's Keys tab|
|`outputs <layout>`|apply a display layout|
|`session`|the `wayland-session` desktop entry|
|`environment <pid>`|export the provider's opaque handle from one verified session process|

`serve` keeps a provider warm for the shell daemon. Each stdin line is
`{"id":N,"argv":["act",...]}` (or `["caps"]`); the provider answers in request
order with `{"id":N,"ok":bool,"out":"...","err":"..."}`, where `out` is what the
one-shot verb prints and `err` its error. Verbs that stream or write config
(`watch`, `apply`, ...) are refused and stay one process each. `wm.Client`
uses it only after `EnableServe()`: the daemon calls that, so a keybind costs a
pipe write instead of a provider start. A busy, dead or older provider falls
back to the one-shot exec for that call; a dead one is restarted on a later
call with backoff, a replaced binary (a package update) is restarted on the
next call, and a call whose context ends kills the child. The child starts on
the first call and leaves after 30 s without a request (the client closes its
stdin), so an idle desktop runs only the `watch` process; the next call starts
it again at once.

The shell daemon owns the session watch. `wm.Client.WatchSession` sets
`RYOKU_WM_SESSION_WATCH=1` and writes a `keyboard` line to stdin on lock and
resume. A provider with per-device layout groups can reconcile matching
keyboard maps on this stream. Ordinary watches and snapshots remain read-only.
An empty keyboard frame clears the current label until the provider confirms
the layout again. On Hyprland, the latest changed keyboard already known to
the session takes precedence over hotplug announcements in the same event
batch. Virtual keyboards and boards with a different layout or variant list are
left as they are. Unconfirmed layouts are rechecked with backoff, even without
new input.

Ordinary workspace frames carry a one-based `index` inside their output. The
handle in `id` remains the only action argument; `index` is presentation order,
and consumers preserve frame order when an older provider omits it.

`ryoku wm compat <plugin-dir>` is the neutral plugin gate. It scans QML,
JavaScript, shell, Python and executable files without running them, then
compares any foreign shell interfaces it finds with `caps.foreignApis`. A
completed scan always exits zero and prints `{ok, requires, reason}` as JSON,
including `ok: false` when the active provider cannot serve every requirement.
An incomplete scan, a path error or a provider error exits non-zero, so plugin
hosts fail closed. The scan rejects symlinks that leave the plugin directory
and bounds per-file bytes, tree entries and total source bytes to keep enable
and load paths fast.

The Hyprland provider serves `quickshell-hyprland`, `hyprctl` and
`hyprland-ipc`. The niri provider serves no foreign shell APIs. A plugin
that imports `Quickshell.Hyprland`, calls `hyprctl`, or reaches Hyprland IPC
through `HYPRLAND_INSTANCE_SIGNATURE` or `.socket2.sock` therefore loads on
Hyprland and is refused on niri, with the missing APIs in `reason`.

`act window.place <id> <x> <y> <width> <height> <output>` is the neutral
floating-window placement contract. The id is copied unchanged from `state`;
coordinates are output-relative logical pixels. A provider makes the window
floating, moves it to the named output, sizes it and positions it. Missing
windows, outputs and invalid dimensions are errors rather than a fallback to the
focused window.

`act window.setFloating <id> on|off` sets a named window's layout explicitly.
`act window.moveToWorkspaceQuiet <id> <workspace-id>` moves a named window and
keeps focus on the current workspace. The provider advertises both through
`targetedWindowControl`. Consumers can find these live operations through
`ryoku agent manifest`.

`apply --preview` writes nothing and reports what it could not honour. That
report is what `ryoku wm use` and Ryoku Settings show before a switch, so the cost of
moving is known in advance rather than discovered afterwards. Ryoku Settings also
renders it as the "What this one cannot do" section of Windows > Window manager,
so a setting that is hidden reads as explained rather than missing.

`schema` is what keeps Ryoku Settings free of compositor vocabulary. A provider
declares its own exclusive rows, each tagged with a page, tab and group, and
`ryoku/hub/quickshell/registry/provider-map.js` places each row on the page and
section it belongs to, drawn through the one renderer every settings page uses,
so compositors cannot drift apart visually. The `ctl` field is the shared
control vocabulary; a row whose control needs a bespoke editor names the page
that draws it.

Custom shortcuts in Settings can run on press, on release, or repeat while
held, depending on provider capabilities. The recorded chord is checked again
when its timing changes. Ordinary release timing (Hyprland) does not promise
that another key cancels the action. For Alt+Shift layout switching, the
shipped Hyprland XKB rules and niri builds with native release shortcuts switch
only on release when the chord is used alone. Older niri builds retain the
regular XKB layout switch and report that custom release shortcuts are
unavailable.

Use `Super+Shift+[` and `Super+Shift+]` for the previous and next window in
a tabbed group. On column layouts these move focus up and down. Both
shortcuts can be reassigned in Settings.

`binds` is `schema`'s keybind twin: the provider declares the chords only it
offers and Ryoku folds them into a section in Kit's Keys tab titled with the
compositor's name, so a scrolling-tiler action niri has and Hyprland lacks is
listed without the shell naming either. It resolves the store the way `apply`
does, so a chord a user displaced is already gone from the list. A compositor
whose binds are all shared prints an empty list and gets no section. Kit opens
with Super+K and keeps Downloads, Keys, Commands, Phone, Dev tools, Typing
test and Bots as tabs beside one field.

Hyprland adds one more verb, `plugins`. niri has no plugin system and says so
in `caps` instead of shipping a verb that would fail.

niri adds `nest <dir> <width>x<height>` and claims `nestedSession` for it: a
hidden niri inside a headless weston, with `dir` as its runtime dir and a config
of its own, so none of its sockets, apps or settings meet the user's session.
It prints `{"display":"wayland-N"}` once the nested session is up and stops it
when stdin closes or on a signal. An agent runs it through `ryoku wm nest` to get
a screen of its own, which it drives with a virtual pointer and keyboard and
reads with screencopy.

## Capabilities

A capability is a promise the provider keeps in `act` or `apply`. Claiming one
it cannot perform is worse than omitting it: the desktop would offer a control
that does nothing. Ryoku Settings gates settings rows on these, so a row is never shown
with nothing behind it.

Shared by both:

    animations  focusHistory  keyboardLayoutSwitch  layerRules  monitorConfig
    nightLight  outputPower  outputVrr  paletteBorder  popupsAboveWindows
    sessionExit  touchpadToggle  windowFloat  windowRules  windowWorkspaceMap
    workspaces  workspaceMoveToOutput


Hyprland only:

    cachedWindowBlur  configReload  cursorSet  focusGrab  globalShortcuts
    liveConfigEval  outputHdr  outputMirror  persistentScreenCapture  plugins
    pointerPosition  releaseBinds  screenShader  specialWorkspace  submap
    tiledLayout  windowGeometry  workspaceFullscreenState  workspaceSlideStyle

niri only:

    columnFill  keyboardGrabSharesPointer  nativeOverview  nestedSession
    overviewBackdrop  overviewState

Umbriel claims the shared set except `focusHistory`, `outputVrr` and
`popupsAboveWindows`, and also:

    blursEveryWindow  cachedWindowBlur  cursorSet  keyboardGrabSharesPointer
    nativeOverview  outputHdr  overviewState  persistentScreenCapture  releaseBinds  stackingLayout
    targetedWindowControl  tiledLayout  titleBar  windowGeometry

`docs/umbriel.md` says why each of the others is left out.


The absences are each compositor's design, not gaps to fill later. The ones
that change what a user sees:

- **`nativeOverview`** is why the shell's own overview stands aside on niri:
  `Super+Tab` runs `ryoku-shell overview` on every compositor, which opens a
  selected overview component and otherwise the compositor's own overview.
- **`windowGeometry`** is absent on niri because tiled windows do not expose an
  on-screen position. Floating windows do expose their output-local tile
  rectangle; the provider converts it to global logical geometry so native
  move/resize placement can be persisted without claiming general geometry.
- **`workspaceFullscreenState`** is absent on niri because its window IPC has
  no fullscreen field. The shell joins niri's per-output window frames to the
  compositor's foreign-toplevel fullscreen signal, so fullscreen-aware surfaces
  such as the dock still step aside on the correct monitor.
- **`globalShortcuts`** is absent on niri, so keybinds reach shell surfaces by
  running `ryoku-shell <verb>` instead. Every shell surface remains reachable.
- **`liveConfigEval`** and **`configReload`** are absent on niri: its config is
  file-only and watched on save. Ryoku Settings applies on save rather than
  previewing live.
- **`persistentScreenCapture`** is absent on niri because any whole-screen
  capture there can crash the shell, a one-shot one included. niri has no
  ext-image-copy-capture yet, so Quickshell captures through wlr-screencopy and
  binds a second `wl_output` to do it. Qt files that object as one of its own
  screens and reads it after the capture is gone (quickshell#1094). The
  launcher therefore uses a solid drawer on niri and LiveDraw offers no zoom.
  The ii dock's live window preview captures a window rather than the screen,
  but it hangs on the same capability and says it is unavailable instead of
  capturing. Once a niri release ships ext-image-copy-capture, Quickshell
  captures through Qt's own `wl_output` and the capability can return.
- **`keyboardGrabSharesPointer`** is absent on Hyprland because a layer surface
  holding the keyboard exclusively takes every pointer event too. The Stage
  Editor's canvas holds the keyboard on niri, so Escape and the arrows reach it
  from the moment it opens; on Hyprland it asks on demand and takes the keyboard
  as the pointer crosses the desktop, which keeps the editor's toolbar and
  catalogue clickable.
- **`popupsAboveWindows`** is absent on Umbriel, which draws a layer's popup at
  the layer's own height. The dock lies under the windows, so the name of the app
  under the pointer is a popup elsewhere and a layer surface of its own there.
- **`submap`**, **`specialWorkspace`**, **`screenShader`**, **`plugins`** and
  **`cursorSet`** have no niri equivalent, so the binds and settings that need
  them are reported by `apply` rather than silently dropped.
- **`nestedSession`** is niri's alone. Hyprland cannot open inside the headless
  weston a nest starts on, because its backend needs a newer `wl_compositor`
  than weston offers, so an agent gets no nested screen on Hyprland.
- **`pointerPosition`** is Hyprland's alone, and only Hyprland needs it.
  Hyprland sends no pointer enter to a layer surface it maps under a pointer
  that is not moving. An overlay that needs the stationary pointer's position
  can ask `pointer.locate`. niri sends that enter the moment the overlay maps
  and has no pointer query, so the overlay learns it there.
- **`releaseBinds`** is absent on niri, whose binds run on the press alone, so
  a shortcut there offers no choice between pressed and released.

`nightLight` is the one shared capability the desktop drives through named
actions rather than a settings row:

- `nightlight.on <K>` warms the screen to a colour temperature; the provider runs
  its own detached backend (`hyprsunset` on Hyprland, `wlsunset` on niri).
- `nightlight.off` stops that backend, and the compositor restores the gamma when
  it goes away.

`touchpadToggle` is the other shared capability the desktop drives through a
named action, plus a Hub switch that reads it live:

- `input.touchpad on|off|toggle` locks or unlocks the touchpad the FN touchpad
  key drives; `status` prints `on` or `off`, and `restore` re-asserts a stored
  off after a config reload. Hyprland flips the device live through `hyprctl
  eval`; niri, which has no runtime input IPC, records the intent in a state
  file and re-emits `off` into the config it watches.

`paletteBorder` is the shared capability that keeps the window border tracking
the wallpaper, driven by a named action every provider honours:

- `decoration.borderColors <active> <inactive>` recolours the border from the
  live palette. The shell daemon sends the palette's accent (Matugen `primary`)
  as the active colour and its `background` as the inactive one, the same roles
  `~/.cache/ryoku/hypr-colors.lua` carries for the config-time border. Hyprland
  pushes the colours into the running config through `hyprctl eval`; niri,
  which has no runtime config IPC, records them in a state file and regenerates
  the config it watches. Both are a no-op when the store pins a fixed colour
  (`desktop.appearance.borderFollowsPalette` off), so a wallpaper change never
  overrides a border colour the user chose.

`monitorConfig` adds two output actions beside the display settings it gates:

- `output.cycle` steps the output arrangement one position. Hyprland runs its
  display engine (`ryoku-monitor toggle`); niri walks the outputs over IPC,
  keeping the cycle position in a state file.
- `output.enable <connector> on|off` turns one named output on or off.

`workspaces` also backs `window.summon`, which the desktop's summon keybind
drives on every compositor:

- `window.summon <title>` raises an already-open window to the current
  workspace and focuses it, matched by exact title. A single-instance app
  strands its window on the workspace it first opened on, and a title is the
  only handle when every window of an app shares one app id; no match exits
  non-zero, so the keybind falls through to launching the app.

`liveConfigEval` drives one named action of its own, gated so a file-only
compositor is left alone:

- `decoration.gameMode on|off` strips the compositor's decorations for a
  latency-first gaming pass and reloads the config to restore them. A compositor
  that cannot evaluate its config live has no equivalent, so game mode still
  boosts power there and leaves the look untouched.

## Lock, lid and sleep

This stack is deliberately almost all compositor-neutral, and the one part that
cannot be sits behind the seam like everything else. Four owners, no overlap:

|Owner|Owns|
|---|---|
|**qylock**|the lock surface only, through Quickshell's `WlSessionLock` -- the Wayland session-lock protocol every provider serves, so the same lock runs on any compositor. The greeter is SDDM rendering the same skin; both halves are qylock.|
|**the shell daemon**|the fail-closed login1 transaction behind `ryoku-shell suspend`: the foreground-bound daemon owns one delay inhibitor and hard `sleep` block, secure lock-before-suspend, a confirmed guard release before the `Suspend` call (login1 must stop reporting the block, so the daemon's own inhibitor can never deny its own transaction), output wake on resume, and lighting restore. Before the singleton moves it proves the outgoing session's qylock; all other online same-user sessions have direct session-scoped qylock clients and login1 observers. Only the foreground session may request sleep or unlock. Lost login1 signal or owner connections reconnect in-process without dropping valid protection. Display work reaches the compositor solely through the seam's `output.power`, with a deadline on each wake attempt.|
|**`hypridle`**|the idle timers only -- dim, lock, screen-off, suspend. A suspend timer calls `ryoku-shell suspend`; hypridle never talks to login1 itself.|
|**`ryoku-clamshell`**|lid ownership for the active graphical session: a `handle-lid-switch` inhibitor, the docked AC-plus-external decision, and routing every non-docked close through `ryoku-shell suspend`. With `ryoku-power lid set keepRunningOnAc true` and AC attached, a non-docked close instead locks through `ryoku-shell` and blanks the internal panel; battery always suspends. It drops ownership when that session becomes inactive, reacquires it when active, and recovers across login1 restarts.|

The lid's panel handoff is the one compositor-shaped piece. Hyprland binds the
lid switch to `ryoku-clamshell lid close|open` from
`ryoku/hyprland/modules/lid.lua`; niri sends both native `lid-close` and
`lid-open` switch events to the helper and retains its native output topology.
The panel handoff reaches the compositor only through the neutral
`output.enable` action, and the keep-running close blanks a covered panel
through `output.power`.

Only the active Ryoku session inhibits logind, so without a live owner logind's
safe fallback suspends on lid close. A provider-delivered edge remains
authoritative when UPower is lagging. An open edge cancels a close still
waiting on dock or power state.

The logind drop-in that backs the sessionless lid fallback and the delay budget
is delivered by both lanes: the package ships it and a checkout deploy seeds
it, and an unowned copy is adopted on the next update rather than left to
collide with the package. A system watcher selects one confirmed active Ryoku
session per user and binds that user's target, idle and clamshell owners to its
login1 activity; stale compositor variables in a lingering user manager cannot
take ownership. Login plus live deploy, update, and package cutovers hold a
durable login1 sleep block, reload the active compositor config, replace the
shell, wait for its inhibitor readiness, verify idle and clamshell, and restore
Ryogami before releasing protection. Package hooks do that for every logged-in
Ryoku user. Doctor repair only stages a complete qylock generation under the
generation guard; the next managed shell activation performs the handoff. A
failed live cutover remains blocked until its retry succeeds or the machine
reboots. A staged checkout deploy does not reload live logind. See
`docs/updates.md`.

## Where the config lives

Each provider owns a directory under `~/.config`, and `ryoku/wm/detect.go` is the
only place that mapping exists. `ryoku wm config [name]` prints it, which is how
scripts read it without keeping a second copy.

|  |Hyprland|niri|
|---|---|---|
|Directory|`hypr/`|`niri/`|
|Repo payload|`ryoku/hyprland/`|`ryoku/niri/`|
|Entry|`hyprland.lua`, authored Lua|`config.kdl`, includes the rest|
|Generated by `apply`|`settings.lua`, `rebinds.lua`|`settings.kdl`, `rebinds.kdl`|
|Seeded, machine-owned|`monitors.lua`, `gpu.lua`, `keyboard.lua`, `user.lua`|the same names as `.kdl`, plus `monitors_user.kdl`|
|Portal backend|`hyprland`|`gnome`|


On Hyprland, a shortcut moved in Settings takes priority over a shipped
default on the same chord. A custom shortcut from Settings takes priority
over both, and a bind in `user.lua` takes priority over Settings. This applies
within each submap. Multiple actions from the same layer can share a chord.

Two niri rules shape its tree:

- A **missing include is a hard config error**, and a niri with an unreadable
  config has no session. Every file `config.kdl` names must exist, so all five
  seeds ship and `apply` always writes both generated files even when they would
  be empty. Hyprland's Lua can skip a missing drop-in; niri cannot.
- **The last include wins**, so the order in `config.kdl` is the override chain:
  seeds, then the generated config, then `user.kdl`. A value you set in
  `user.kdl` beats both.

niri has no unbind. A duplicate chord in one `binds` block is a hard error, so
`rebinds.kdl` is the single, total keybind set: the shipped defaults with
rebinds applied, unbinds removed, and one winner per chord. There is no seeded
bind block to subtract from.
`desktop.keybindDisabled` names a shipped chord the user switched off: Hyprland
never registers it, while niri releases it before rebinds resolve. A catalogue
bind marked `NoDisable` ignores its entry on every compositor. `Super+,`
(`shell.settings`, which runs `ryoku-shell hub open`) is one: it can move to
another chord but is never switched off, so Ryoku Settings stays reachable.
Compositors match a shortcut by the key's unshifted symbol, so a digit is never
seen on a layout whose top row types symbols. `wm.NumberRowFor` turns the digit
of any chord into what that key sends on the layouts in the store, and each
provider binds it after the user's own chords. Where `minus` is the 6 key, as on
AZERTY, Shrink window moves to the key right of 0; its legend row says so in
`layoutChord`, while a rebind is still recorded over the shipped chord.
A catalogue bind can also name the program it launches (`Needs`). While a
required program is not on PATH,
every provider registers no chord and keeps a legend row that names what is
missing, so removing an optional app does not leave a dead shortcut. The config
is authored
at apply time, so Ryoku Settings re-applies after it installs or removes such an app.

Two seeds are compositor-specific in practice. `ryoku-gpu` keeps its policy in
the Hyprland pin file (`gpu.lua`, the store Ryoku Settings > System > Graphics and doctor audit).
niri picks its own render device, so its `gpu.kdl` only carries the cursor
policy.
`ryoku-monitor` follows the same rule for each provider's monitor seed. Every
declared seed exists from first login, and each remains available for manual
overrides.

What a variant package ships is the same rule seen from the packaging side: a
compositor's payload dir holds only what speaks that compositor's own IPC
(`ryoku-monitor`, `ryoku-workspace` under
`ryoku/hyprland/scripts/`). Anything the shell, Ryoku Settings, the launcher or a
keybind calls by bare name on every compositor lives in `ryoku/shell/scripts/`
or `system/hardware/` and ships with the shell or the base package, and it
reaches the compositor only through `ryoku wm act`. A variant-only script called
from neutral code is exactly the bug that made a packaged niri box miss its
app keys while a dev checkout, which used to lay every provider's scripts, never
noticed; `deploy.sh` now lays only the live provider's own leaf scripts so the
checkout tells the truth.

The switch lays the target's leaf scripts on a checkout box before declaring it
ready (`syncLeafScripts` in `ryoku/cli/wm.go`, resolving the directory through
`wm.LeafScriptsDir`). It has to: a deploy under one compositor lays only that
compositor's scripts, so switching to the other without this left the next
session's bare-name calls falling through PATH to a stale copy: a `ryoku-monitor`
from before the display engine's `apply` verb existed, which silently failed
every display change in Ryoku Settings and recomputed the scale from DPI at each login. The
sync is additive because the running session still belongs to the compositor
being left; pruning stays deploy's and the package's job.

## Switching

    ryoku wm use <name> [--keep-previous|--remove-previous] [--upgrade]

In Ryoku Hub, open Windows > Window manager. **Install** adds a missing
session. **Switch** selects a session already on the machine. Both preview
which settings carry over and keep the current desktop by default. Sign out
when ready and the greeter has the new session selected. Settings that only the
previous compositor understands stay in the store for a return visit.

The switch publishes the target's session entry to
`/var/lib/ryoku/greeter-session`, and `ryoku-greeter` writes it into SDDM's own
`state.conf` before the login form reads it. A pick older than that file is
ignored, so a session chosen by hand at a later login stands. Two setups never
read it: another display manager, and an SDDM autologin, which starts its
`Session` from `/etc/sddm.conf.d` without showing a greeter.

When a local package index is too old, the host checks the configured Ryoku
channel without changing the machine's indexes. On Arch, a newly published
variant can require a full system update. The Hub asks for **Update and
install** in that case. The CLI requires explicit consent through
`--upgrade`. A failed install leaves the previous desktop in place.

A deployed session needs a working provider, its configuration directory,
the compositor executable and a greeter session entry. When all are present
the switch needs no download, even on a checkout with no variant package.
A new package installation lays down the configuration and checks session
readiness before Ryoku suggests logging out.

Keeping the old compositor installed means switching back needs no download, at
the cost of its packages staying on disk. Removing it reclaims those, which
`wm.Reclaim` (`ryoku/wm/reclaim.go`) computes from the outgoing provider's
package list: the compositor package and the satellites `ryoku-desktop-<name>`
installs (the provider declares them in `caps`, so nothing outside the seam
names one), plus the private dependencies that orphan with them. The switch
names how many packages and how much space that is, from the outgoing
compositor's own installed packages, so the choice is offered even on a checkout
box where the meta-package was never installed. A package the incoming
compositor also needs, or one another installed package still depends on, is
kept; and the removal is cross-checked against pacman's own plan and refused if
it would touch anything outside the reviewed set, so a switch can never break
the machine. Either way the settings survive, which is what makes removal safe.
Keeping is the default because it is the reversible choice.

Every `desktop.*` setting is compositor-neutral and carries over. Only
`wm.<name>.*` is compositor-exclusive, and it is never deleted, only left alone
while another compositor is active.

## Adding a window manager

This is the checklist. The walkthrough named at the top is the same job in
prose, with the traps; read that if you are doing this rather than reviewing it.

1. `ryoku/wm/<name>/`, a `package main` implementing the twelve verbs. Mirror
   the nearest existing provider rather than inventing a second shape. Pin the
   compositor's own dialect in a test: the argv or request a provider emits is
   its contract, and getting it wrong usually fails silently.
2. Register the name in `ryoku/wm/detect.go`: `Provider<Name>`, its env handle,
   its config directory, and its seeds. That file is the only place allowed to
   know any of it.
3. `ryoku/<name>/`, the shipped config payload.
4. Its `schema`, listing the settings only this compositor has. That is the
   whole of its Ryoku Settings presence: each row lands on the page
   `registry/provider-map.js` places it on (a tag the table does not know yet
   needs one line there), and anything it cannot express is reported by `apply`
   instead of being shown as a control that does nothing.
5. `release/packages/ryoku-desktop-<name>/`, providing the compositor virtual so
   it is mutually exclusive with the others, and depending on the compositor plus
   whatever it needs for Xwayland and screencasting.
6. Offer it in the installers' compositor question.

What you do not do is add a branch anywhere else. If the desktop needs to know
something new about a compositor, that is a new capability or a new field on
`caps`, not a name test. The isolation gate enforces this, and it is the reason a
second compositor was an addition rather than a fork.

The one thing this does not cover is rich bespoke tooling. Hyprland's plugin
manager, animation curve workshop and layer-rule editor are interactions no
settings row can describe, so they remain capability-gated sections of Ryoku
Settings pages (Windows > Window manager, Appearance > Animations, Windows >
App rules) that read their rows from the provider. A compositor arriving with
tooling of its own would want to ship its own Settings pages, the way
`ryoku/wm/hyprland/qml/` already ships a QML module; that needs Ryoku
Settings' component vocabulary published as a module first.
