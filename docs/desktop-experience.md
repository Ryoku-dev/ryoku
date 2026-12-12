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
