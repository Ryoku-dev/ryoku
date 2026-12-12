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

## Wayland and material checkpoint

Frame commit d403326d3. Added Lens.qml, lens.frag and its qsb. This shader samples an output-local wallpaper texture for each visible widget, bends the sample at the rounded boundary and adds specular lighting and grain. Rebuild in the qml folder with qsb --qt6 -o lens.frag.qsb lens.frag using Qt 6.11.1. No desktop capture. The dock and island use a tinted fallback. Tested Optics with an existing Ryoku wallpaper and inspected screenshots. Fixed drifting source position during zoom, clipped calendar digits in narrow cards and half rows at 720p. Keyboard presets, group gathering via workspace id and live notification actions added. Notification ownership now uses the same shared card inside the island. Confirmed a real notify-send appeared on the test bus, expanded to body and history. No custom daemon. Corrected inactive FileView reload by using a dedicated import reader, then exercised export, reset, restore and import.

The isolated harness now uses real Frame, Launcher and UniversalDockHost. Tested two headless outputs including 720x1280 at 125% and 1440x900 at 150%. Nested Niri 26.04 winit and separate Umbriel 1.0.0 headless at 1280x720 both displayed the actual island, shelf and grid. The nested Wayland backend of Umbriel failed allocator setup. WLR_BACKENDS=headless with WLR_RENDER_DRM_DEVICE set to the available render node succeeded and compositor logs reported the RTX 5060. This does not establish GPU execution of the Qt shader. Tests used no full WM provider or daemon. Do not infer hardware latency, full WM support or physical hotplug from these.

Eight-second process samples via ../.desktop-qa/measure, CPU in percent of one core. Same process after toggles, warm caches. Includes the harness and shared Ryoku services, excludes compositor. Measurements precede final spacing and notification tweaks.

|Session|State|CPU|RSS KiB|PSS KiB|
|---|---|---:|---:|---:|
|Niri|launcher open|6.87|402140|272352|
|Niri|closed|0.00|340768|218627|
|Niri|Orpheus after switch|0.00|348304|225238|
|Umbriel|launcher open|0.25|344376|232514|
|Umbriel|closed|0.00|342856|230994|

Different renderers, widgets and wallpapers. No direct speed comparison. Zero is below sample resolution. No sustained GPU, battery or leak measurement.

node --test tests/ui/desktop-experience.test.mjs passed six tests. From ryoku/shell/ipc, go test -mod=vendor -c -o "$Q/ipc.test" then bash "$Q/ipc-check" passed 693 top-level tests, 10 skipped. Q is the absolute sibling .desktop-qa path. On bare NixOS the suite expects /usr/bin tools. The first compatibility run failed three lock tests because multi-call sleep rejects a changed argv[0]. Used Bubblewrap with private proc, tmp and dev, read-only tree, only test utilities mapped under /bin and /usr/bin, standalone GNU sleep built with singleBinary=false. No test source or host system changes. Logs in fullfinal. Static qmllint reports module metadata warnings for the split Qt and Ryoku import path. Actual qs loading and runtime checks are required.
