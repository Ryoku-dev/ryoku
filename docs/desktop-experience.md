# Desktop experience development handoff

Temporary id desktop-experience. Work in ~/Projects/Ryoku-Desktop-Experience on feat/desktop-experience from Ryoku-dev/ryoku hyperion 7561099c2 (includes Umbriel). Use git -c core.hooksPath=../.desktop-qa/hooks commit in this linked checkout. Other worktrees have personal edits. Never deploy over them.

## Reference and decisions

Reviewed https://launchmeapp.com/ and its Dock, Notch, Music and Spaces feature pages and sampled the public images/demo.mp4 on 12 December. The demo moves between grouped mini grids and loose apps surrounding a large date widget with a small search field above. The Mac was offline. No reference assets ship. Use the shipped item discovery path documented in docs/subshells.md for this experimental branch. Hub reads the generated index. Use frame per screen, launcher contribution, shared Dock, Theme, Media and Wm. No new service. Keep preferences separate from managed QML. Avoid sampling other applications. Wayland clients can sample their own wallpaper. Device sharing, Apple message replies and Apple animated art need other providers.

|Area|Reference and Linux approach|Initial state|
|---|---|---|
|Desktop|file search, calculator, folders, free layout, widgets via DesktopEntries|pending|
|Spaces|per-output layouts, schedules, hotkeys, grouped launch via Wm|pending|
|Notch|prioritised activities, timers, pocket, conversion, devices via shared feeds|pending|
|Dock|grouped windows, widget strip, pinning and magnification via Dock|pending|
|Music|vinyl, artwork, particles, beats and lyrics via MPRIS|pending|
|Material|wallpaper optics, motion preferences, theme|pending|
|Delivery|Hub, switching, fallback, distro payloads|pending|

Baseline on NixOS under Umbriel from ps, existing Quickshell PID 114648 RSS 1663504 KiB and lifetime CPU 7.7%. Uncontrolled sample, unsuitable for measuring the increment. Quickshell 0.3.0. Test only under private headless Wayland with disposable HOME, state, runtime and session bus. No host configuration changes. Next inspect settings and launcher contracts, implement and exercise the bundle.

## Launcher checkpoint

Research commit 016c5ebf0. Added the item manifest and qml directory under ryoku/shell/quickshell/shell/subshells/desktop-experience. Layouts.js validates saved per-output layouts. Preferences owns the FileView. Launcher, Desktop, AppTile, SearchFiles, Editor, SettingsBody, WidgetRow and Player implement the interactive overlay. The scene and dock entries are next. The private NixOS harness at ../.desktop-qa uses a separate headless Sway test server, no runtime dependency. Ran RYOSTORE_SHIPPED_ROOT="$S" ryostore internal shells-sync --json in isolated XDG roots. All three entries discovered, default remained Orpheus. With qs, grim, wtype and a virtual Wayland pointer, saw 29 applications, filtered to Firefox, opened settings and idle vinyl, right-clicked an app and assigned Chat, dragged first app to fourth. Confirmed group and order in disposable JSON. PipeWire and Ryoku bus absent on purpose. Fixed paused animation warning and Escape focus path, retest pending.

## Frame and lifecycle checkpoint

Launcher commit 2d49bc0b0. Scene owns the island and conditionally loads Shelf plus the existing dock menu. ConsolePanel reads shared system services, Chronometer owns a timer and stopwatch. RangeControl replaces default sliders. A separate preset dock leaked on switching to Orpheus because otherSubshellParts in RyoStore clears only store items. Removed that preset and made the dock scene-owned. Existing selected dock contributions win. Re-tested via the real Frame, UniversalDockHost and Launcher with isolated state and ryostore internal shells-apply followed by shells-sync. Switching back reported only subshells/orpheus in use and preserved the disabled Ryoku dock. Reapplying loaded all three surfaces. No live user edits.

The first host harness wrongly prioritised installed QML. Confirmed fallback to Orpheus and okshell and observed a Quickshell crash on IPC exit during concurrent hot reload. Corrected import precedence and separated edits from restarts. No repeat so far. The harness uses a private D-Bus with mpv MPRIS, null audio and a generated 125 second test tone. Clicking Pause and timeline yielded playerctl Paused and 86.81 seconds. Tested Escape back, restored order, /Orbit filename search, injected OSD signals, expanded system controls. A harmless desktop entry launched touch through AppLaunch and ryoku-host with host systemd scope access restricted by a test wrapper to that marker command. Full session daemon not running. Added findutils to the Arch, Fedora and Void recipes and pinned the Nix executable in the existing data derivation. nix-instantiate --parse succeeded. No distribution builds yet.
