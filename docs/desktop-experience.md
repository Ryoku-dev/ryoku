# Desktop experience development handoff

Temporary id desktop-experience. Work in ~/Projects/Ryoku-Desktop-Experience on feat/desktop-experience from Ryoku-dev/ryoku hyperion 7561099c2 (includes Umbriel). Use git -c core.hooksPath=../.desktop-qa/hooks commit in this linked checkout. Other worktrees have personal edits. Never deploy over them.

## Reference and decisions

Reviewed https://launchmeapp.com/ and its Dock, Notch, Music and Spaces feature pages and sampled the public images/demo.mp4 on 12 December. The demo moves between grouped mini grids and loose apps surrounding a large date widget with a small search field above. The Mac was offline. No reference assets ship. Use the shipped item discovery path documented in docs/subshells.md for this experimental branch. Hub reads the generated index. Use frame per screen, launcher contribution, shared Dock, Theme, Media and Wm. No new service. Keep preferences separate from managed QML. Avoid sampling other applications. Wayland clients can sample their own wallpaper. Device sharing, Apple message replies and Apple animated art need other providers.

|Area|Implemented and exercised|Remaining or unverified|
|---|---|---|
|Desktop|Grid drag order, named folders, search, shortcuts, restored layout, real app launch probe|No free icon coordinates or dedicated pack browser. Per-app overrides use installed theme or image. Simple arithmetic only.|
|Widgets|Configurable strip, time, calendar, storage and system cards rendered. Clipboard and timer services exercised.|Photo, weather, notes, network, battery and shortcuts need broader interaction tests.|
|Spaces|Per-output layouts. Group creation. Wm hooks for workspace focus and explicit moves of matching open windows.|No schedule, geometry restoration or new-window placement. Verify moves on both actual WM providers.|
|Island|Prioritised OSD, notification and media events. Clipboard copy, timer and stopwatch on private bus.|No file pockets, conversion, Apple services or replies. Hardware controls not tested.|
|Dock|Shared pins, drag reorder, launcher, magnification, switch cleanup.|Grouped windows, smart hide and workspace indicators need active client tests. No independent dock widget library.|
|Music|MPRIS play/pause and seek. Vinyl rendered. Artwork palette, sleeve, artwork view and lyrics consume existing feeds.|Real cover and lyrics feeds untested. No beat particles, provider animated covers or dedicated Valen adapter.|
|Materials|Wallpaper lens shader on cards, original folds shader, shared theme, motion and quality settings.|No sampling of other windows. Test physical GPU, theme changes and low-end fallback.|
|Delivery|Opt-in discovery, switching, settings IPC and recovery. Nix data build and isolated daemon.|Hub navigation and live installs, upgrades and other distribution builds outstanding.|

Baseline on NixOS under Umbriel from ps, existing Quickshell PID 114648 RSS 1663504 KiB and lifetime CPU 7.7%. Uncontrolled sample, unsuitable for measuring the increment. Quickshell 0.3.0. Test only under private headless Wayland with disposable HOME, state, runtime and session bus. No host configuration changes.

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

## 2026-12-12 visual redesign checkpoint

User feedback: the first live version was functional but did not match the LaunchMe reference screenshots. Reworked the shared typography, dark glass surfaces, wallpaper dimming, launcher composition, category cards, date/weather/music widgets, and expanded island. Keep the reference images as visual acceptance criteria. The island overview now uses a compact horizontal dashboard; notifications have their own tab. Default Folds background is indigo with violet, teal and theme alternatives; explicit saved background choices are preserved. Existing preference schema, app folders, search, launch, dock hooks and shell switching are retained. Category cards are derived from desktop-entry categories and exclude hidden applications.

Validation: eight node layout tests and both shell switch/recovery rounds passed. Used the existing headless Sway harness in a separate visual-pass HOME and private session bus. Confirmed the launcher, category-card button via virtual pointer, expanded island and live test MPRIS metadata/progress; inspected screenshots and corrected island clipping. The Qt JS engine rejected object spread during the initial runtime test; replaced it with Object.assign and verified loading. Weather unavailable on the isolated bus; real cover art, narrower/multiple physical monitors, all interaction regressions and performance after redesign remain unverified. Category keyboard shortcut not independently confirmed; the button works. No proprietary DMG content used. The YouTube links were inaccessible via the web reader.

Live NixOS development copy updated after byte-for-byte validation against the prior commit. Previous bundle and preferences backed up at ~/.local/state/ryoku/desktop-experience-visual-backup.m8qoc4no. ryoku-shell reload succeeded; live service remains active, desktop-experience selected and IPC registered. No compositor restart, rebuild or reboot. Screenshots in ../.desktop-qa/visual-launcher4.png, visual-category-click.png and visual-island4.png. The live deployment is temporary, not a declarative NixOS release.

Remaining visual priorities: true free-form layout and folder styling, richer dock widgets and media layouts, real artwork and weather states, animation comparison, configurable widget sizes and placement, visual validation on physical monitors, and updated catalogue preview. Not full LaunchMe parity.

## 2026-12-12 fidelity correction

The user explicitly rejected loose visual inspiration: the goal is a close independent Linux implementation of LaunchMe, not a Ryoku-styled reinterpretation. Used the supplied launcher and Notch references for composition and control placement. Removed the wide launcher toolbar, footer buttons and generic icon outlines. Added the compact centered search field, corner tools menu, screen-relative six-column grid, enlarged date card, and vinyl music widget. Reworked the expanded Notch into a black horizontal surface with compact icon navigation, independent per-space widget selection/order, month progress, real calendar events, analog clock, and full-cover music. Added configurable weather and music widgets to the horizontal dock using existing services. Existing user layout/preferences remain intact.

Validation: nine Node layout tests and both shell-switch recovery rounds passed. Inspected isolated Sway captures of launcher, category view, expanded Notch, widget picker and always-visible dock with a live test MPRIS player. Weather was unavailable in isolation; cover art was absent from the test track. Pointer navigation opened categories and the independent Notch picker. Physical desktop reload succeeded, service active and IPC available. No new subshell QML load errors found in the checked journal. The exact original animation timings, physical monitor interactions, real weather and artwork, full widget editing/positioning, remaining Dock/Notch features and sustained resource use still require validation. The widget picker is functional but not a final visual match. No proprietary code or assets used.

Live deployment backup: `~/.local/state/ryoku/desktop-experience-fidelity-backup.db5f8bko`. Captures: `../.desktop-qa/fidelity-final-{launcher,categories,notch,dock,picker}.png`. These are isolated runtime captures, not a claim of complete feature or visual parity. No reboot or compositor restart. Local development deployment only.

## 2026-12-12 interaction and wallpaper correction

User requested closer LaunchMe parity: expanded island closes on pointer exit and launcher uses the current wallpaper, blurred. Added a non-blocking hover handler with 100 ms exit grace; the collapsed trigger remains accessible and expanded widget content unloads. Launcher follows the per-output Ryogami wallpaper and fit mode, with independent wallpaper blur defaulting to 75 percent. Removed the generated background and per-space wallpaper selection from the launcher UI; retained old preference fields for compatibility. Video remains optional under Optics, with a still fallback for paused/reduced-motion use.

Validation: nine layout tests and both shell-switch recovery tests passed. In isolated Sway, replayed the live read-only Ryogami wallpaper frame and visually checked the blurred wallpaper capture. Persistent virtual pointer verified opening by click, staying expanded across widgets, leaving the surface, and repeating the cycle. Captures: ../.desktop-qa/wallpaper-blurred.png and hover-{click-open,click-inside,click-outside}.png. No new QML errors in the checked isolated logs. Physical pointer behaviour and animated wallpaper are not independently verified. Existing desktop copy backed up at ~/.local/state/ryoku/desktop-experience-behaviour-backup.mmxk82vc. Reloaded the live shell without reboot.
