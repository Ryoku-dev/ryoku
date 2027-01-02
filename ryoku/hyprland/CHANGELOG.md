# Changelog: ryoku/hyprland/

## Unreleased
- **Dialogs and subwindows no longer trap the mouse cursor at their center.**
  With `follow_mouse = 1` and Hyprland's default cursor warping on focus, a
  dialog that reclaimed focus snapped the pointer straight back inside whenever
  you tried to move it out. `modules/input.lua` now sets
  `cursor.no_warps = true`.
- **Super+Ctrl+1 to 0 switch desktops.** A desktop is the block of ten
  workspaces Super+N works in, and getting to another one took the overview or
  stepping through with Super+Page Down. The shortcut goes back to the window you
  last used there, or to the first workspace when the desktop is empty. An empty
  workspace is not remembered.
- **Custom shortcuts work again if you had changed `hyprland.lua` yourself
  (#1342, #1353).** Every moved or switched-off shortcut showed
  `bind: bad argument #1` after 2.1.1 and did nothing.
- **A Hyprdrive that stops loading after a system update no longer floods the
  screen with "Version mismatch" (#1337).** It is tried once a session, and a
  rebuild from Ryoku Settings is picked up right away.
- **Bodycam no longer tears, so its picture does not freeze on laptops with
  Intel and NVIDIA graphics (#1332).** Only this game changes. An "Allow
  tearing" rule of your own still wins. Nobody could try it here on such a
  laptop.
- **Arc A-series (Alchemist) cards no longer draw to an uncompressed screen
  buffer.** Ryoku set `AQ_NO_MODIFIERS=1` on every machine without nvidia; on an
  Arc A380 that made the final copy to the screen 4-5x slower in an offscreen
  benchmark. `modules/env.lua` now leaves it unset when only Alchemist cards
  drive the connected monitors, from the next login. Every other machine keeps
  it. It was added for a black or inverted screen after a capture, and also cures
  some refused modes: if either shows up, set it back in `user.lua`.
- **Spotify opens tiled like any other window.** Its float rule dated from when
  Ryoku floated its music players; Ryotunes already chooses for itself. A window
  rule in Ryoku Settings floats Spotify again.
- **A monitor that reconnects while the screens are idle-off stays dark.**
  Hyprland brings it back powered on, which lit up the lock screen every few
  minutes with a monitor that drops its link in standby. `modules/idle.lua` runs
  `ryoku-idle output-sync` on every hotplug. Covered by
  `tests/hyprland-idle-hooks.lua`.
- **Moving onto the other screen no longer focuses a hidden scrolling column
  (#1267).** The scrolling layout keeps a few pixels of the next column on the
  screen edge, and passing over them focused it, so a click on the other screen
  slid the first one. `modules/scrolling_focus.lua` gives the focus back to the
  column on screen. Remove the module once Hyprland ignores hover there.
  Covered by `tests/hyprland-scrolling-focus.lua`.
- **Your keyboard shortcuts keep priority when Ryoku adds a default.** On
  Hyprland, a shortcut from Settings takes over the same chord from the
  defaults. A bind in `user.lua` takes priority over both in the same submap.
- **Next and previous go to the player the bar shows.** The keys run
  `ryoku-media`, like play and pause, instead of bare `playerctl`.
- **Turning HDR off no longer leaves the monitor in HDR (#1202).** Hyprland
  only clears the monitor's HDR signal while the output still allows HDR, so
  `ryoku-monitor` now changes the colours first and turns HDR support off after.
- **Oni Helper's overlay no longer slides in over its own motion.** The
  `ryoku-oni-helper` layer and its pointer probe now carry `no_anim`, like the
  launcher, the frame overlay and the wallpaper picker. On Hyprland the pill
  finished its 160 ms arrival and then drifted to its place, because the default
  `layers` popin animated the whole full-output surface on top of it.
- Group tabs follow the desktop palette and align with the window edges.
  They use the same colour source and Tint as the rest of the desktop, without
  resetting a hand-written tab colour, height or font when the palette changes.
- Game Mode respects tearing and variable refresh rate settings. Parsec
  and Unreal Editor windows stay opaque.
- **Caps, Num and Scroll Lock ask the shell to show their pop-up.** The bind
  does not consume the key, so the lock still changes, and it runs on the
  press because a Caps Lock release bind does not fire (`modules/binds.lua`).
- **A hand-edited touchpad gesture cannot break the generated config.** Every
  field of a gesture row is written as a quoted Lua string
  (`../wm/hyprland/config_settings.go`).

### Changed
- **The brightness keys step by the Ryoku Settings value.** `modules/binds.lua`
  passes `ryoku-cmd-brightness up`/`down` instead of `+5`/`-5`, so the size
  lives in `display.brightnessStep` and the generated config never has to be
  rewritten when it changes.

### Added
- **Touchpad gesture config writer.** `genGesture()` emits one `hl.gesture(...)`
  line per configured gesture. A store that still has only the old workspace-swipe
  toggle, and an empty gesture list, keeps that one left/right swipe. Up and down
  are not added. A later row on the same fingers and axis is left out, because
  Hyprland would reject it and stop reading the rest of the config. A live preview
  clears the triggers the Hub itself registered (the saved store and the
  previous preview) and the ones it is about to add, then adds the draft.
  A gesture that only `user.lua` registered stays. A removed, disabled, or
  moved Hub row stops without a reload. A zoom level that is not a usable
  number is left out. A special-workspace name is written as a Lua string.
  Live cursor zoom omits `zoom_level` (`../wm/hyprland/config_settings.go`,
  `../wm/hyprland/config_store.go`).
- **Per-output tiling layout on Hyprland.** `ryoku-output-tiling` sets the live
  layout of one output's workspaces and remembers it. While the display link is
  off it re-applies at login and follows new workspaces and displays through
  `ryoku-output-tiling-watch`, which starts only then and ends when the link is
  back on (`scripts/ryoku-output-tiling`, `modules/autostart.lua`).
- **Super+Alt+Space opens the Rashin app.** The companion window summons the
  single-instance way: a second press focuses the open window instead of
  spawning a twin, and a window rule floats and centres it like the other
  app windows (`modules/binds.lua`, `modules/window_rules.lua`).
- **Super+= and Super+- grow and shrink the window on every layout.** On the
  scrolling layout they step the column through its preset widths, elsewhere
  they resize the tile; niri and Wayfire get the same pair (#797).

### Changed
- **Blur and shadows follow Window style.** `modules/decoration.lua` stops
  reading `performance.json` `disableBlur` / `disableShadows`; Window style's
  Blur and Shadows are the switches, and low power still strips both.
- **The key sounds plugin points at the new Settings page.** A plugin built for
  another Hyprland says to rebuild it from Ryoku Settings > Windows > Window
  manager (`plugins/keysounds/main.cpp`).
- **Workspace keys run in Lua.** Super+1..0 with Alt, Shift and the number
  pad, Super+H and Super+Alt+H no longer run the `ryoku-workspace` helper; the
  per-desktop slots and the scratchpad live in `modules/workspaces.lua`, so a
  press starts no process. `scripts/ryoku-workspace` stays as a front end for
  Kit's commands.
- **Super+Q follows the active subshell or bar style.** The close goes through
  the shell only when the active item takes over window closing, and the volume
  keys read the shared `audio.boost` (`modules/binds.lua`).
- **Super+Q still closes the window when the owning item cannot answer.** The
  close goes through `ryoku-shell ipc call closeConfirm trigger` and falls back
  to the native close when that fails (`modules/binds.lua`).
- **Login raises the reload cover.** The session autostart chain calls
  `ryoku-reload-cover begin boot` after the environment push and before
  `session-start` restarts the shell services, so the desktop is covered from
  the greeter handoff until the loaded shell releases it
  (`modules/autostart.lua`).
- **Super+Q asks first when iRiS is set to.** The close bind reads
  `shell.json` in place and only goes through the shell when the iRiS bar
  style is active with its close confirmation on; every other close stays a
  native dispatch (`modules/binds.lua`).
- **Super+Shift+S and Print open the ryoshot region front on every bar style.**
  ryoshot now carries the iNiR-style front (Shot, Edit, OCR, Search, Record,
  colour pick) itself, so the screenshot binds always launch it rather than
  routing to the iRiS region toolbar when iRiS is the bar style
  (`modules/binds.lua`, `modules/ryoshot.lua`).

### Removed
- **The Settings window no longer reads `settings_window.lua`.** Ryoku
  Settings always opens at the full-page work-area fit
  (`modules/window_rules.lua`, `user.lua`).

### Fixed
- **Every game Steam launches is treated as a game, whatever its window
  class.** The steam-native props (opaque, no blur or shadow, tearing, idle
  inhibit while fullscreen) matched only `steam_app_<id>`, so a native game
  that keeps its engine's class turned translucent as soon as it lost focus.
  A window whose process descends from Steam's reaper now gets the
  `steam-game` tag and the same props; the client and terminals are left out.
  The process walk lives in `modules/process_tag.lua`, a shared tagger other
  rules can reuse (`modules/window_rules.lua`).
- **Ryostore floats at the size it was designed for.** Both of its rules used
  the name `float-ryostore`, so the later class rule replaced the title one and
  nothing matched the Quickshell window; the class rule now matches the app id
  the store carries and keeps its 1180x760 geometry
  (`modules/window_rules.lua`).
- **A mirrored display is saved by the name of the screen it copies.**
  Hyprland reports a mirror's source as a monitor number, and `ryoku-monitor`
  carried that number into `list`, `monitors.lua` and the Super+P snapshot, so
  a saved mirror could point at another screen after a replug. It now reads
  the source's output name (`scripts/ryoku-monitor`).
- **Two monitors of the same model keep their layout after a reboot (#960).**
  Two units of one panel can report the same EDID identity, so both saved
  displays matched the first output, the applied layout was never recalled,
  and each login re-laid the desk at highrr, which a slow link resolved to
  1024x768. Each display now claims its own output, the connector breaking the
  tie; Apply adopts a changed identity; a login before any output is up keeps
  `monitors.lua`; and a recalled layout re-asserts its modes like the DPI path.
- **Unplugging the external monitor no longer leaves an invalid layout.** A
  panel turned off in Displays was saved with the 0x0 at -1x-1 placeholder
  Hyprland reports for a disabled output, and the hotplug fallback woke it with
  that geometry. `ryoku-monitor` now swaps the placeholder for preferred/auto on
  every apply, save and recall, which also repairs layouts saved before (#854).
- **Taking headphones off no longer starts paused music.** The pause media key
  now only pauses on Hyprland, niri and Wayfire, while the play key still
  toggles, and one tap that sends both keys still acts once (#764).
- **Headphone pause works on the first tap.** The pause media key is bound on
  Hyprland, niri and Wayfire, and play and pause both go through
  `ryoku-media`, so a tap that sends both keys toggles once (#764).
- **Translucent tiled windows blur again.** The default near-opaque tiles keep
  their cheaper path while lower opacity from the Hub restores blur.
- **Hyprland 0.57 desktops keep drawing on older Intel and NVIDIA displays.**
  Ryoku keeps compatible render formats available and ignores a monitor's HDR
  claim until HDR is selected for that output (#705, #706).
- **Fullscreen browsers no longer switch HDR on automatically.** Automatic HDR
  starts off because the display-mode switch can blank some AMD DisplayPort
  panels; users with a working HDR path can turn it back on in Settings
  (`modules/render.lua`, `../wm/hyprland/`).
- **A docked lid close keeps the laptop panel off.** The clamshell turned the
  covered panel off, the hotplug autoscale that followed recalled the saved
  layout and turned it back on, and every rewrite of `monitors.lua` reloaded
  the config, whose lid sync turned it off again. The loop flapped the panel
  several times a second, stalled the compositor and queued hundreds of lid
  syncs. Autoscale, Apply, save and profile load now keep a panel the
  clamshell covers disabled while the lid stays shut (the saved layout keeps
  its preference). Migrated or hand-written panel pins no longer restart the
  reload loop. After a clamshell restart clears its edge, the firmware switch
  or the shared UPower fallback keeps the panel held. `monitors.lua` is written
  only when its content changes, follows an existing user-owned symlink, and
  keeps that target's permissions. A display that returns while the lid stays
  shut (a resume or re-dock) runs the lid sync itself instead of relying on
  that rewrite's reload (`scripts/ryoku-monitor`, `modules/lid.lua`,
  `tests/monitor-persist.sh`, `tests/hyprland-lid-hooks.lua`).
  its preference). After a clamshell restart clears its lid state, the
  firmware lid switch keeps the panel held. `monitors.lua` is written only
  when its content changes. A display that returns while the lid stays
  shut (a resume or re-dock) now runs the lid sync itself instead of
  relying on that rewrite's reload (`scripts/ryoku-monitor`,
  `modules/lid.lua`, `tests/monitor-persist.sh`,
  `tests/hyprland-lid-hooks.lua`).
- **Super+P restores the layout it mirrored.** Mirroring keeps each display's
  current mode and scale, stays temporary, and the next press restores the
  exact saved arrangement instead of replacing it with automatic defaults
  (`scripts/ryoku-monitor`, `tests/monitor-persist.sh`).
- **A sleeping external monitor no longer wakes an unsafe laptop panel.**
  The fallback waits for a transient disconnect to settle, coalesces repeated
  hotplug hooks, and leaves an internal panel off when it belongs to a GPU other
  than the primary renderer (`scripts/ryoku-monitor`,
  `tests/monitor-profiles.sh`).
- **Game Mode keeps compositor blur, shadows and animations off across reloads.**
  The live action and config both load one strip; tiled windows keep their faint
  tint without blurring the moving desktop, while floating glass still blurs
  (`hyprland.lua`, `modules/game_mode.lua`, `modules/decoration.lua`).
- **Super+Escape always opens Controls while an app holds the keyboard.** The
  Hyprland bind bypasses keyboard-shortcut inhibition from apps such as VM
  viewers, leaving Lock, Log out, Restart and Power off reachable without
  stealing normal guest shortcuts (`modules/binds.lua`,
  `../wm/hyprland/legend_test.go`).
- **A display turned off in Settings stays off.** The Hyprland provider and
  `ryoku-monitor` both read an output as disabled only when it reported no
  resolution, but Hyprland 0.56 keeps a disabled output's last mode. A
  turned-off display, typically an EDID-less phantom such as an idle HDMI port
  at 1024x768, therefore showed as on again in Displays, the next Apply turned
  it back on, and every login autoscale wrote it back into monitors.lua
  enabled. It is now off when Hyprland flags it disabled and it holds no
  workspace and mirrors nothing. Commands that change the layout also run one
  at a time, so the autoscale an apply's own hotplug event starts can no longer
  recall the previous layout over it (`../wm/hyprland/watch.go`,
  `scripts/ryoku-monitor`, `tests/monitor-persist.sh`).
- **A custom Settings size is no longer overwritten after open.** The generated
  Settings window module drives both its opening rule and work-area fit hook, so
  custom percentages stay centred while Full page keeps the existing fit
  (`modules/window_rules.lua`, `user.lua`, `../wm/hyprland/`).
- **Undocking cannot leave every connected output disabled.** If a saved layout
  enables only a monitor that is no longer connected, login and the existing
  monitor hotplug hooks temporarily restore the built-in panel with its saved
  mode, position, scale and colour settings. Reconnecting the enabled monitor
  restores the user's panel-off preference
  (`scripts/ryoku-monitor`, `wm/hyprland/outputs.go`).
- **Hyprland reloads no longer duplicate `~/.local/bin` in PATH.** Reapplying
  the environment keeps the directory first without growing PATH on each
  config reload (`modules/env.lua`).
- **Arrow keys still move focus when a window is maximized.** Super+D
  maximizes, and with the compositor's default the direction focus binds then
  refuse to leave a maximized or fullscreen window: on the scrolling layout
  the maximized window covers the tape, so the neighbour beside it becomes
  unreachable until the state clears. Direction focus now moves to the
  neighbour and leaves the maximized window maximized (`modules/binds.lua`).
- **Ryoku Settings opens inside the work area.** Its full-page float was sized
  from the whole monitor, so it slid under whatever the shell reserves (the
  iRiS frame's edges, a bar). It now fits the work area with the same gaps and
  border a tiled window gets (`modules/window_rules.lua`).
- **The update and rollback log floats above Ryoku Settings.** Both are
  launched from the Settings window itself, and a tiled terminal always
  renders under a float, so the run's output hid behind the 99% page until
  it finished (#288). The launches name the `dev.ryoku.update` window class and
  a rule floats, sizes and centres it like every other tool terminal
  (`modules/window_rules.lua`).

### Changed
- **`binds.lua` carries the shared catalogue's new shortcuts.** Page Up/Down
  workspace navigation and sending, screen focus and send with Super+Alt and
  its Shift/Ctrl variants, Alt+Tab for the last window, Super+T group toggle,
  Super+D maximise, Super+C centre, Super+[ ] move-window-or-group, and the
  number pad for workspaces with both NumLock keysyms. Every one goes through
  `K()` so it stays rebindable. The provider's `binds` verb now parses this
  file itself and reports the legend to the Hub (`modules/binds.lua`).
- **`scripts/` keeps only Hyprland's own helpers.** The compositor-neutral leaf
  scripts (`ryoku-app`, the `ryoku-cmd-*` tools, the recorder helpers, folder
  tinting, sysinfo, clamshell) moved to the shell payload and the base hardware
  helpers so every box ships them; `ryoku-monitor`, `ryoku-workspace` and the
  new `ryoku-cursor-track` stay here because they speak Hyprland's IPC. The
  touchpad lock and the game-mode decoration strip are provider actions now
  (`modules/binds.lua`, `modules/touchpad.lua`).
- **`hypridle.conf` is generated, not shipped, and covers idle timers alone.**
  `ryoku-idle` renders it from the Hub's idle policy into `~/.config/ryoku`, with
  screen power routed through the window-manager seam and hypridle's own sleep
  inhibitor off. Suspend timers call the shell's fail-closed transaction, which
  owns qylock, login1 protection, output wake and lighting recovery.
- **The lid switch runs the shared secure policy before a docked panel handoff.**
  Both binds go through `ryoku-clamshell lid close`/`lid open`. A non-docked
  close calls `ryoku-shell suspend` and performs no late panel change after
  resume. Verified live docked clamshell deliberately remains unlocked and
  awake because closing the panel is only an output handoff; opening clears only
  the panel's disabled flag, so its configured mode, scale and position survive
  the round trip. The binds stay live while the session is locked
  (`modules/lid.lua`).

### Fixed
- **Output power goes through the seam as an explicit on/off, and re-enabling a
  panel keeps its layout.** The idle policy's screen-off stage used to shell out
  to `hyprctl dispatch dpms`; it now runs the `output.power` action with an
  explicit `on`/`off`, so the same policy serves every compositor and the shell's
  wake guard can re-assert "on" idempotently. Hyprland's native key-press and
  pointer-motion DPMS wake options are enabled too, so a dead or late idle client
  cannot strand a black panel (`modules/misc.lua`). `output.enable` used to
  re-enable a connector by authoring a fresh `preferred, auto, 1` monitor rule,
  which reset the mode, position and scale the user had saved for it. It now
  toggles only the rule's `disabled` state and leaves every layout field intact
  (`wm/hyprland/act.go`).
- **Maximize keybinds work again.**
  Ryoku no longer resets every Hyprland mode-1 fullscreen state to normal.
  The old handler worked around Hyprland #13322, which is fixed upstream in
  Hyprland 0.56.0. Removing the workaround restores native maximize behavior
  while leaving fullscreen handling to Hyprland (`hyprland.lua`; removed
  `modules/fullscreen.lua`).

- **Hiding the scratchpad no longer makes the next bar panel pop it open.**
  Super+Alt+H toggled the special workspace through Hyprland directly, which
  leaves keyboard focus on the window it just hid. Any surface that then takes
  and releases a keyboard grab (a qsbar panel, the bar settings menu, a menu
  dismissed by clicking outside) hands focus back to that window, and focusing a
  window on a special workspace shows the workspace: closing a panel revealed the
  scratchpad. The bind now goes through `ryoku-workspace scratch`, which hands
  focus to a window that is actually on screen when it hides the scratchpad, the
  same care the `hide` command already took. It focuses a window rather than the
  workspace on purpose: focusing an empty workspace leaves Hyprland with nothing
  to take the focus, so it keeps the hidden window and re-reveals the scratchpad
  on the spot (`modules/binds.lua`, `scripts/ryoku-workspace`).

- **A chosen icon theme survives login and wallpaper changes.**
  `ryoku-cmd-folders` (run at login and on every palette change) set the
  icon theme back to `ryoku-folders` whenever it differed, so a theme picked
  in the Hub or with gsettings reset on the next login. It now takes the
  setting over only from the shipped defaults (Papirus, Adwaita, hicolor, a
  stale generation name) and leaves any other choice alone
  (`scripts/ryoku-cmd-folders`).

