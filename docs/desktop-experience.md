# Desktop experience development handoff

## Gokko enhancement checkpoint, 13 December 2026

This section supersedes the standalone instructions below. The [contributor guide](desktop-experience-contributing.md) includes reproducible build and recovery checks.

| Area | Implemented and exercised | Limits |
|---|---|---|
| Host | Gokko settings, opt-in replacement, per-output surface routing, Spotlight, separate Launchpad and stock recovery | Requires paired releases. A globally hidden dock stays hidden on return to stock. The standalone Notch is inactive. |
| Material | WidgetAppearance shared with Gokko FaceHost. WidgetMaterial inherits CardWidget and keeps its wallpaper mapping, preblur, shader, rim, border, padded rendering and fallback. Applied to the dock, tiles, menus, gallery, search, widget backings and controls. | Gokko supplies a still wallpaper to this host. No sampling through other windows. Explicit solid and clear designs retain their own treatment. |
| Interactions | Added a clock via the gallery, used Spotlight and Launchpad, reordered by dragging on four edges, searched for a fixture desktop entry and launched with Enter. Moved edit handles outside the dock. | Compact side layouts prioritise cover art and weather status. Audit other narrow variants, long labels, fractional scale and multi-output hotplug. |
| Music | Fullscreen sleeve and record with adjusted label, player controls, seek and Escape to Launchpad. Tested against local mpv with MPRIS and synthetic artwork. | Native Pro unavailable. No independent verification of exact animation, audio visualisation or lyrics parity. |
| Catalogue | Existing instance model and saved Spaces retained. Gallery showed 89 enabled Dock designs. | No claim of 99 finished designs, 30 fully audited presets or full LaunchMe parity. |

Ryoku commits `ec7b4be2e`, `25c4361bb`, `29a07726c` and `1273f071e` follow `2b006f97c` on `feat/desktop-experience`. The paired catalogue worktree on `feat/gokko-enhanced` follows `c89b731a` with `a3f62479`, `5d9fe073`, `c9bfee01` and `2e7b7fa1`. Deployment needs both changes. The switch belongs to MacDock settings. Enhanced layouts remain in the existing Ryoku data file. No independent shell entry, launcher contribution or standalone selection remains.

### Evidence

- Built the Nix desktop-data output. Source and packaged shell tests verified isolated installation and two switch and recovery cycles. Passed 23 Node tests, the independent city forecast test, 8 Gokko component tests and catalogue verification covering 22 releases, 15,408 manifest files and 18 installation categories.
- Used a dedicated 1280 by 720 Umbriel 1.0.0 output at scale 1 on NVIDIA, Qt 6.11.1 and Quickshell. Compared the original installed 0.6.1 FaceHost and CardWidget with the new host at equal coordinates on the same wallpaper. Two 358 by 168 cards within each 790 by 210 crop produced zero differing pixels after settling at four positions. This tests the card backgrounds only. It does not establish whole-screen or motion parity.
- Ten consecutive toggle pairs produced one stock window when off and none with the replacement loaded. Compared the enhanced JSON byte for byte. Restarted and checked persistence. Also tested older shell data and a missing enhancement entry. Both returned to stock with the opt-in flag preserved. Gokko's Spotlight remained usable. The isolated launch test used the normal per-user systemd bus for the exact marker command only.
- Two eight-second process samples with the player paused measured 403,619 KiB PSS enabled and 395,717 KiB disabled. RSS was 515,440 and 507,468 KiB respectively. Both CPU deltas rounded to zero in this pair. Other short runs varied. These are whole harness measurements, insufficient for a CPU or memory guarantee. No sustained GPU profiling.
- A temporary NixOS preview uses the paired package on the existing desktop. Verified stock and enhanced dock crops on the live output, preserved widget and layout files and retained the user's switch choice. The preview can be replaced by NixOS materialization. Live recovery and private fixture locations are in the machine-local handover.

The Mac was offline for this pass. Used the existing audit and public LaunchMe demonstrations. Repeat native comparisons when available. Keep personal files, QA images and reference assets outside the repository.

## Historical standalone work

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

## 2026-12-12 hover and motion correction

Island opens on pointer entry without a click, closes after the existing 100 ms exit grace, and keeps content loaded during the collapse animation. The expanded content uses a stable width to avoid reflow during the transition. Width/height transitions use matched 460 ms base durations and cubic easing rather than overshooting. The subshell now uses independent motion speed, default 80 percent (575 ms island transition), while retaining global reduced-motion support. The live global scale was 0.45 and remains untouched. Launcher fade and scale transitions are longer, the closing window remains alive for the transition, and icon bounce/magnification is reduced. Dock hide defaults to Never; saved explicit preferences remain respected.

Validation: nine layout tests and two shell-switch recovery tests passed. Fresh isolated Sway profile verified hover-only expansion, staying open over widgets, exit collapse, reentry, and dock visibility with focused windows. Launcher open/close captured as well. Screenshots in ../.desktop-qa/motion-{hover,inside,left,reopen,launcher,dock}.png. No new subshell QML errors in checked logs. Live bundle backed up at ~/.local/state/ryoku/desktop-experience-motion-backup.q78fsznq and reloaded. Physical desktop feel and animation frame pacing still require user validation. No reboot or global motion changes.

## 2026-12-12 modular layouts and Gokko glass

User requested drag-and-drop customisation across all three surfaces and genuine Liquid Glass for the dock, based on the installed Gokko widgets. Located Gokko 0.5.0 in the Ryostore unpacked cache, inspected MacWidgets.qml, MacDock.qml, GlassSlab.qml, GlassCapture.qml and dockglass.frag. Reused the actual MIT-licensed MacShell dockglass shader and QSB from upstream a4144b3db29f9c075545524efc268e6f66e77ba5, preserving copyright and provenance in LICENSE-MacShell and NOTICE-MacShell. Added a wallpaper-region capture with mipmaps and the imported refraction shader, shared by dock and pinned widgets. Current integration samples the still wallpaper, not live windows; no cross-compositor window capture mechanism added. Material controls: tint, refraction strength and blur. Fallback is a frosted plate if effects are disabled/unavailable.

Added ModuleEditor and ModuleGrip, separate ordered lists and optional size overrides per monitor/Space, live widget catalogue previews for supported types, drag reorder on the editor and displayed dock/island/launcher widgets, and movable Launcher/Apps modules in the dock. Legacy shelfWeather/shelfMusic values seed the default module list and existing layout data remains compatible. Horizontal dock supports the live widget modules; side docks currently retain the launcher/app modules only. Pinned desktop widgets keep existing drag positioning. No arbitrary free-form Launchpad grid or multiple instances of the same module yet. Improved compact weather and system tile readability.

Validation: ten Node tests and two shell-switch recovery rounds passed. In isolated Sway replayed the real still wallpaper topic to inspect dock rendering. Verified persisted order after pointer drags in the shared editor and directly on all three surfaces. Verified Island Weather size change, adding System, then removing it using actual editor controls and inspecting the saved JSON. Captures include ../.desktop-qa/modules-dock.png, modules-final-editor.png, modules-direct-after.png, modules-dock-reorder.png, modules-launchpad-reorder.png, modules-{resize,add,remove}.png. No new subshell-specific load errors found in the checked logs. Live copy updated, service active and IPC available. Backup: ~/.local/state/ryoku/desktop-experience-modules-backup.z4rywxxm. Physical GPU visual quality, sustained performance, live window glass, vertical dock widgets, all small display sizes, and full LaunchMe customisation parity remain unverified or unfinished. No reboot or merge.

## 2026-12-12 styled widget gallery

User supplied five Dock reference screenshots and rejected generic cards and the prior settings UI. Official LaunchMe Dock widgets documentation confirms a wider catalogue of clock, calendar, music, system and decorative designs. Added 22 independently selectable styled modules: flip/dot/analog/modern clocks, date, month dots, agenda, CPU/RAM rings and charts, network speed, temperature, disk ring, vinyl/cover players, Pomodoro, GIF, original pixel cat, Files, Trash and App Folder. Existing choices remain valid. Uses real shared system/MPRIS/event readings. Focus and break state are shared across surfaces; daily session totals are in memory, not persisted. GIF takes a local absolute file path; App Folder uses an existing Launchpad group. Files and Trash use system handlers and do not delete data. Rebuilt module editor as a larger gallery with categories, search, draggable layout preview and selected-module sizing/removal controls. General settings have grouped control rows. No changes to existing live user layout choices.

Validation: 11 layout tests, two recovery rounds, inspected isolated runtime captures of new Dock/Island/Launchpad layouts and the redesigned gallery. No new subshell errors found in checked logs. Test profile had no MPRIS player or calendar events; real artwork, populated agenda, local GIF decoding, app-folder actions, full Pomodoro completion, and new gallery pointer editing regressions need further validation. Remaining parity: full clock/weather/music style catalogue, duplicate widget instances, multi-city weather, original-style seasonal animations (no proprietary art), true file stacks, persisted focus history, backgrounds and sound widgets, direct resize handles/free-form grid and live window glass. Live backup: ~/.local/state/ryoku/desktop-experience-gallery-backup.yuehoop2. Captures: ../.desktop-qa/variant-{dock,notch,launchpad}.png and gallery-final-editor.png.

## Native audit continuation from 84531c50d

Rechecked clean baseline, 11 Node tests and both recovery cycles. Read the native audit and handover, Mac 3.04.1 previews and official direct help. Clock is also multi-instance per current help. Weather shows two Horizon widths. The free Mac install cannot demonstrate live Notch behaviour. Use window proportions instead of the unusually large test Dock. Keep system pins in Ryoku, separate Dock collections from per-output launcher layouts and retain the old layout for recovery. No vendor artwork or code enters the bundle. The pre-change backup path is recorded in ../.desktop-qa/native-backup.

Checkpoint after 3b7639bb9. Added the instance registry, separate Dock gallery, settings, inspector, component renderers, opt-in sounds and presets. Fixed Qt JS incompatibility with flatMap. With the private Sway harness, migrated the old gallery-pass fixture and compared the saved backup byte for byte. Applied Morning Tide, verified the old Home Dock remained, changed the first clock to Matrix and medium size, searched Clock and added a second Standard clock in 12-hour mode. IDs w1 and w9 kept distinct options through a restart. Captures in ../.desktop-qa/studio1.png, presets1.png, applied.png, inspector1.png, duplicate.png. The reference gallery shows 99 slots. Ten require business accounts and remain disabled. No live deployment at this checkpoint.

Checkpoint after 9cd5d1f8b. Launchpad uses an eight by five default with adaptive limits, a paged grid and selectable shapes in a right-side gallery. Existing names remain valid. New cards use a numbered key with optional photo, note, GIF, shape and slot. Checked two-page layouts after adding Weather#1 to the old fixture, search for Firefox, Escape, Page Down, pointer page change, and persistence of application drag. Fixed the jump to page one after moving apps. Captures addpanel.png, paneladd.png, searchtest.png, pgd2.png and dragstay2.png. Node coverage now includes four viewport shapes with 137 apps, no overlapping slots and independent image configuration.

## Native fidelity checkpoint, 12 December 2026

This section supersedes earlier coverage claims. Worktree ~/Projects/Ryoku-Desktop-Experience, local feat/desktop-experience, starting at 84531c50d. No push, PR, merge, live package or preference replacement. The previous developer installation is still active where selected. Use the data package and daemon together. A QML-only copy cannot supply weather.city.

Read both local audit documents, inspected the native Mac captures directly and checked [direct help](https://launchmeapp.com/help/direct/dock/widgets/). Reference captures remain on the Mac. The oversized Mac Dock is useful for relative spacing only. Gallery count and names are evidence of inventory, not proof of equivalent functionality. Native Pro-only interactions, exact motion curves and preset internals remain unverified. No LaunchMe assets or binaries were imported.

### Coverage

| Area | Delivered and checked | Limits and next work |
| --- | --- | --- |
| Storage | Version 2, atomic file writes, mandatory backup before migration, per-output launcher, Notch options and independent Dock spaces. Node migration of a private snapshot, actual QML migration of a test file and restart. Unknown version remained unchanged. | Launcher widgets use legacy names plus numbered keys. Notch still uses ordered unique types. Fully unify surfaces, inject disk failures and exercise repeated import and restore. |
| Dock | Gallery, search, inspector, per-Space settings, reorder handles, duplicate, presets, pins, system windows and item controls. Two independent clocks and two differently sized copies of the same calendar verified. | Apps still occupy an ordered block. No freely interleaved individual pins, Finder-style stacks, global shortcut editor or separate native nonmodal window. Side docks and crowded configurations need more layout work. |
| Presets | 30 names in native order checked against audit. 30 valid independent compositions with original palettes. Applied Morning Tide and kept Home. | Approximated contents from visible previews. No verification of 30 exact native settings. Most use common Files, Apps, Downloads and Trash items. |
| Launchpad | Paged, responsive grid, folders, multi-selection, search, card shapes, drag, right panel, per-Space appearance, workflow actions, Glowing and optional glass. Settings persisted after restart. | Nine featured widget families plus legacy cards. No additional source scan, arbitrary desktop window restore, exact folder editor, cross-page drag, or exhaustive keyboard and touch parity. |
| Notch | Per-output geometry and materials, shared or per-layout widget selection, session Pocket, timed focus and existing event queue. Hover, leave, shape setting, Pocket opening and a one-minute focus completion tested. | File references only. No claim of full Pro equivalence, complete device controls or notification priority validation under load. Timer state shared. Completed daily totals persist, running countdown does not. |
| Glass | Existing Gokko-derived material for Dock and desktop cards. Launchpad uses one output-local texture across opt-in icon and card lenses with displaced samples, lighting and grain. Fallback if Optics unavailable. | Samples launcher wallpaper and effects, never windows beneath a Wayland surface. No screen capture. Wallpaper resolution is bounded for Cover, Fill and Contain. Inspect mixed-DPI edge mapping and artefacts on AMD and Intel. |
| Distribution | Existing optional manifest discovery. Nix desktop data built, packaged switches and isolated daemon booted. Existing shared Qt, Quickshell, Multimedia, Ryogami, Ryoku services and Go weather provider. No new daemon or login service. | No fresh OS install, production upgrade, Hub walkthrough, Arch, Fedora or Void package build in this pass. No NixOS activation. Use a matching declarative package revision. |

### Dock inventory

Catalogue.js defines 99 slots, of which 89 are selectable. These use shared renderers with varying geometry and options. Rendering all slots in batches did not test every action or establish visual parity.

| Family | Count | Implementation and remaining differences |
| --- | ---: | --- |
| Clock | 17 | Sixteen drawn faces plus Pomodoro. Multiple clocks, 12-hour option and quarter-hour UTC offsets. Fixed offsets do not track daylight saving. Pomodoro copies share one timer. |
| Weather | 15 | Real current and forecast data, two Horizon widths, city override and units. Tested cache with mocked requests and unavailable UI. Live network and all weather states unverified. |
| Music | 13 | Existing MPRIS, cover, hover, adaptive and vinyl forms. Pause, resume and seek checked on mpv with null audio. Vinyl sizes inferred. No extra Valen backend, floating player, beat matching or new lyric provider. |
| Calendar | 10 | Date, month, four agenda layouts, year and month dot variants. Classic and Modern day changes displayed two distinct local test events. No external calendar sync. |
| System | 10 | CPU, memory, traffic, temperature and disk. Shared sample history. No top process hover or comprehensive hardware sensor checks. |
| Animations | 18 | Six original pixel cat colours with three costume states. Independent artwork. Timing and expressive detail approximate. |
| GIF | 3 | Local images with framing and pan. Stress tests with malformed and large media pending. |
| Tool Bar | 1 | Six basic audio, mic and shell actions. Partial control set. Physical devices untested. |
| Mindfulness | 1 | Two original generated Ogg loops, lazy playback and volume. Physical sound and loop quality unverified. |
| Wallpaper | 1 | Opt-in Glowing for the current Launchpad Space. Animated at Optics with motion enabled. Does not change the system wallpaper. |
| Business | 10 | Disabled account-required rows for five providers. No credential collection, live feeds, payment data or simulated revenue. |

### Implementation history

- 3b7639bb9 migrate dock widget instances and preserve per-output spaces
- 9cd5d1f8b render dock gallery, widget inspector and space presets
- c1ae4fabf pack launchpad widgets into pages and split the side panels
- 6a6edbffb separate notch preferences and stage local file shortcuts
- 238974ef3 cache independent city forecasts for dock weather widgets
- 03a51d711 reduce media redraws and adapt widgets for narrow outputs
- 041db840e validate widget settings and preserve sparse grid placement
- 22cc200db save Launchpad appearance and shader background per space
- 22a0a2b04 share a wallpaper texture across refractive Launchpad tiles
- 777efb1ab group, hide and add multiple apps to a workflow
- edf86a97b navigate local agendas and duplicate configured dock tiles

The main paths are under ryoku/shell/quickshell/shell/subshells/desktop-experience. Catalogue.js, Layouts.js and Preferences.qml own data. DockStudio, DockInspector, DockSettings, DockTile, Shelf, Faces, Instrument and Samples handle the Dock. Desktop, AppTile, LaunchGrid, LaunchPanel, Editor, Backdrop, Lens, GlassSurface and lens.frag handle layout and materials. Scene, NotchSettings, ConsolePanel, Pocket and Chronometer handle live activity. See git diff --name-status 84531c50d..HEAD for the complete file inventory including weather_city.go and tests.

### Reproduction

Run in the branch root. QA paths are on the development NixOS PC and are intentionally outside Git.

```bash
Q="$HOME/Projects/.desktop-qa"
node --test tests/ui/desktop-experience.test.mjs
bash tests/ui/desktop-experience.sh
nix build --no-link --no-write-lock-file --max-jobs 1 --cores 3 --print-out-paths .#ryoku-desktop-data >"$Q/native.path"
bash tests/ui/desktop-experience.sh "$(head -1 "$Q/native.path")/share/ryoku/config/quickshell/shell"
(
  cd ryoku/shell/ipc
  go test -mod=vendor -run TestIndependentCityForecast .
  go build -mod=vendor -o "$Q/ryoku-shell-native" .
  go test -mod=vendor -c -o "$Q/native-ipc.test"
  bash "$Q/native-ipc-check" >"$Q/native-ipc-results" 2>&1
)
```

21 Node tests passed. Two package switch and recovery cycles passed. IPC suite passed 694 top-level tests and skipped 10. The helper provides conventional bin directories inside Bubblewrap on NixOS. The daemon smoke test used native-daemon, nativebox, private paths and an existing QA Lithic compatibility copy. It returned settings via IPC, removed the target under Orpheus and restored it after reapplying. Repeated packaged settings and byte comparison at edf86a97b. No claim that the real Hub was regression tested. Missing PipeWire, portals and IPC endpoints are expected in partial harnesses. Use Qt 6.11.1 qsb --qt6 -o lens.frag.qsb lens.frag from the qml directory to regenerate the shader.

For the manual harness, check the private Sway socket first. Use a separate shell and the existing private runtime only. Do not run Sway commands against a login session. The native-wall fixture replays one wallpaper record. If it is stopped, the harness has no Ryogami background. Use native-dist-env and substitute the package root in normal-native.qml for a package run. Reference names below are PNGs in the QA folder.

```bash
cd "$HOME/Projects/.desktop-qa"
S="$(realpath ../Ryoku-Desktop-Experience/ryoku/shell/quickshell/shell)"
D="$S/subshells/desktop-experience"
source ./native-env || exit 1
test "$XDG_RUNTIME_DIR" = "$PWD/run" && test -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" || exit 1
qs -p "$PWD/native.qml" list
# Only start with no existing harness
start
call toggle
sleep 1
shot resumed-grid
errors
stop
```

The native harness uses the real Frame, Launcher and UniversalDockHost. Native v1 migration backup matched the input. Check studio1, presets1, inspector1 and duplicate. Search Clock, add twice, change just one, restart and compare JSON. Morning Tide appends a new space. Right-click a widget and use Duplicate, then resize. Events-a and events-b (lowercase filenames) show two isolated fixture events after selecting tomorrow. calinspect shows the inspector. batch0 to batch2 are the earlier 99-slot batch review. Preview chart and Sysinfo reference counts returned to zero. Retest with more data providers.

Desktop checks included Firefox search, Escape, keyboard paging, pointer paging, drag order surviving restart, Weather card placement, Ctrl-click grouping of two temporary apps, and launch of a touch marker through the restricted QA wrapper. bulk1, bulk2, dragstay2, paneladd, glow-now, looks, restoredlook, appearance2 and glass2 capture these stages. tall2 and tallgallery show the adaptive portrait layout on a secondary 750×1800 surface at 125%. nsmall1 through nsmall3, pocket-small and notchprefs-small cover hover and options. The focus fixture recorded one session and 60 seconds after restart. A synthetic future-version file stayed byte-identical.

Nested Niri 26.04 displayed the package on winit under private Sway. dist-niri-grid and dist-niri-dock show launcher and right-click gallery. Umbriel 1.0.0 ran on a private headless backend with WLR_RENDER_DRM_DEVICE pointing to the render node. dist-umbriel-qs.log confirms NVIDIA RTX 5060 OpenGL ES. umb-verified-full shows glass. umb-edit and umb-wide show editing Music from Cover player to Full player. Verified Playing → Paused → Playing in Launchpad with playerctl, Dock pause and seek from 87.09 to 90.11 seconds. No real sound output. Niri and Umbriel were stopped after testing. These checks preceded the final calendar and control contrast patch.

### Measurements

Eight-second process samples from /proc, CPU as percent of one logical core. PSS includes the Quickshell host, not just the subshell. Local mpv fixture active. These are short samples, not a leak test, a latency measurement or physical-monitor benchmarks.

| Configuration | CPU % | PSS KiB |
| --- | ---: | ---: |
| Sway software 1600×900 no wallpaper, Dock before and after | 14.36 → 1.25 | 183164 → 209020 |
| Same open grid before and after | 185.88 → 28.97 | 341877 → 299235 |
| Software Optics with 7020×4680 source before and after decode limit | 21.59 → 18.48 | 585069 → 316882 |
| Umbriel RTX 5060 headless 1280×720, Dock | 0.37 | 225476 |
| Umbriel RTX 5060 headless 1280×720, glass grid | 0.50 | 264574 |

GPU process monitoring showed 67 MB framebuffer and no usable utilization figure. Recheck longer sessions and high refresh. Raw logs are native-metrics, native-perf2, glass-perf2, glass-perf3 and gpu.stats. The first GPU sample included the compositor help overlay and was excluded.

### Resume and recovery

Start with git status, git log 84531c50d..HEAD and the tests above. Compare against the Mac gallery again after each family. Prioritize vertical and overflow layouts, unifying instance options across surfaces, real weather and sound failure states, preset-specific controls and physical mixed-scale sessions. Keep Business disabled until read-only integrations and secure credential handling exist. Verify live Hub navigation and both package components together before deployment.

The development PC backup location is recorded in ~/Projects/.desktop-qa/native-backup. It contains the pre-work bundle and preferences. Installed code matched the baseline except its README. Keep this backup private. A live rollback is unnecessary for this pass. For a later downgrade, switch to the previous shell, preserve newer data separately and restore the matching v1 JSON with the subshell unloaded. Revert the package through the previous declarative generation. Never edit the Nix store. Do not restore stale backups over intervening user edits.

## 2026-12-12 visual and interaction refinement after Astra

User rejected the visual fidelity across the catalogue, opaque widget backgrounds, repeated unavailable business cards, incorrect launcher backdrop and hover edit handles. Compared native clock, music and All gallery captures on the Mac. Preserved Astra's version 2 data architecture. The live DP-1 Space contained glow: 1; launcher now always follows current Ryogami wallpaper, ignores legacy Glowing overrides, removes the Glowing launcher toggle and uses the existing blur control with a stronger effect. Glowing remains a decorative Dock tile rather than switching the launcher background. Default Dock material is translucent neutral tint rather than 97 percent opaque black. Explicit solid and clear modes remain supported. Launchpad and Notch cards use a translucent shared treatment. Improved canvas font hierarchy, text fitting, rounded flip cells, music progress/time labels, ring and graph styling, date and weather cards, invalid GIF fallback, and gallery spacing. The gallery lists 89 selectable entries, puts usable Clock/Music/Weather families first, and moves ten unavailable business integrations to a single explanatory section. Music, weather and system previews use labelled illustrative data; live widgets continue using the shared services.

Explicit edit mode: right-click the Dock or a Dock widget and select Edit dock; right-click again and choose Done editing. Dock widget context also exposes its inspector. Launchpad right-click empty area and Edit layout, Done button or Escape exits. App and module dragging are gated by edit mode. Island right-click toggles its edit handles. Hover alone no longer reveals them.

Validation: 21 Node tests and two switch/recovery rounds passed. Isolated Wayland profile copied current live layout, deliberately set legacy glow: 1, replayed current wallpaper and verified blur visually. Actual pointer captures confirm both context menus, Dock edit/done, Launchpad edit mode and gallery opens; inspected Clock and Music gallery previews. Latest checked subshell logs contain no new QML errors. Live 18 changed QML/JS files compared to edf86a97b, backed up and deployed, service active and IPC target registered; version 2 preference bytes unchanged on both outputs. Backup ~/.local/state/ryoku/desktop-experience-polish-backup.zd0ddrb4. Captures in ../.desktop-qa/polish-*.png. This is a shared rendering and interaction refinement, not an exhaustive 89-widget parity audit. Remaining: individual design fidelity, full weather and other gallery categories with real provider data, physical GPU/monitor review, live-window refraction, full instance model across all surfaces. Existing daemon unchanged, custom-city weather limitation still applies.


## 2026-12-12 shared glass, Launchpad catalogue and vinyl experience

Replaced opaque menu, search, control and settings backgrounds with shared GlassPanel, GlassMenu and GlassComboBox components. Launcher menus and panels sample the launcher scene texture. Search and category tiles sample the wallpaper texture. Standalone surfaces use current wallpaper sampling where available. The improved lens shader is baked for Qt 6, with translucent fallbacks when graphics effects are disabled. Category card dimensions respond to the number of applications.

Launchpad exposes the same 89 enabled Dock designs plus seven launcher extras, with search, category filters, independent instance design/options, shape selection and preview data. Existing schema 2 layouts remain valid without a migration. Business entries remain excluded. Larger music instances use a dedicated portrait composition. Other families reuse their existing rendering and need further individual layout review.

Replaced the full-screen player with a stationary sleeve, spinning procedural burst record, tonearm, artwork-dependent palette, and compact bottom transport. The pattern is independently generated, not an extracted original asset. ArtworkPalette handles embedded MPRIS artwork with a small canvas colour histogram and file artwork with the native quantizer. Glowing Beats and classic record modes are available. Added a scrolling timer ruler and compact music/timer activity capsules; the music activity bars indicate playback, not measured audio amplitude.

Validation: 22 Node tests passed, both switch/recovery rounds passed, and git diff --check passed. Isolated Umbriel headless RTX 5060 captures show glass launcher, context menu, 96-design gallery and fullscreen player with embedded artwork-derived colours. No matching new QML errors in the checked logs. Timer and activity interaction coverage is not complete. Live 36 changed/new files were installed after checking modified files against d474b200a. Service and IPC confirmed active, preferences byte-identical. Backup: ~/.local/state/ryoku/desktop-experience-glass-music-backup.2m88zrbj. Captures: ../.desktop-qa/glass-gpu-*.png.

Remaining: true external-window compositor refraction, individual widget fidelity and portrait layouts across every family, full shared registry for Island, complete timer/activity interaction validation, sustained performance and physical mixed-scale testing. Existing daemon unchanged; custom-city weather still requires compatible backend. No claim of exact LaunchMe parity.

### Native-reference regression pass (2026-12-12)

Revisited LaunchMe 3.04.1 on macOS. Native reference captures are retained on the Mac in `~/LaunchMe-reference/regression/`. The free application permits inspecting the launcher and widget gallery, but adding the music widget leads to the Pro purchase screen. Fullscreen reference geometry is therefore based on the public LaunchMe music and help pages, not a claim of direct access to its Pro player.

The original Gokko/MacShell MIT liquid glass fragment shader and corner border are retained verbatim, with an adapted crop, preblur and mipmapped sampling host. Defaults follow the inspected Gokko settings (56% tint, 250% liquid strength, 80 blur plus the widget-specific offset). Foreground UI no longer passes through a downscaled whole-scene texture. Gallery families retain all 96 designs and use shape controls with independently selectable variants.

Player sleeve sizing follows the reference proportions, with the record partly exposed to its right and a shallow tonearm angle. Glowing Beats is separate from artwork mode and reads the shared PipeWire/Cava audio analysis. The isolated null-sink playback test measured nonzero energy while playing and zero with silence after suspending playback. Hardware-rendered captures are in `~/Projects/.desktop-qa/` (regression-gpu-*.png, reactive-playing.png, reactive-silent.png). All 23 model tests and two switch/recovery checks passed.

Remaining differences include macOS compositor integration, exact record materials and particle behaviour, Auto artwork mode and the remaining individual widget designs. The native Pro player was not purchased or bypassed. Pixel parity is not established. The live preference file was preserved byte-for-byte and the prior installed bundle retained for rollback.


### Surface-specific widget materials (2026-12-13)

User correction: retain the successful Gokko desktop-widget material for the enhanced Dock, but Launchpad cards must not refract the unblurred wallpaper. Launchpad retains its blurred wallpaper. The separate Launchpad widget backing has been removed; Catalogue.material selects a solid, plain translucent/frosted, clear or self-painted surface. The frost composites over the already blurred Launchpad scene, not a second wallpaper capture. Dock instances can independently select Gokko Liquid Glass, solid colour, frost or clear. Native Gokko desktop widgets and the shared glass host are unchanged. Existing artwork-bearing styles retain their own backgrounds.

Both galleries expose three additional music presentations (Minimal, Minimal Art Color, Vinyl Art Color) with stable keys Music:13–15. The art-color presentations use the existing artwork palette extraction; no artwork uses a fallback colour. The same existing catalogue designs may now use a colour fill, opacity and material through their inspectors. Legacy launcher cards use plain translucency; they do not receive per-instance palette editing in this pass. The catalogue now contains 92 selectable Dock designs and 99 Launchpad designs including seven extras. This is not complete visual or feature parity: e.g. the native Lamp and seasonal animation catalogue remains incomplete. References: https://launchmeapp.com/help/direct/launcher/widgets/, https://launchmeapp.com/help/direct/music/launcher-and-notch-widgets/, https://launchmeapp.com/help/direct/dock/appearance/.

Validation: 24 model tests pass, including material precedence, validation and catalogue completeness for the available entries. Both paired Gokko switch/recovery checks pass. Isolated Umbriel RTX 5060 screenshots in .desktop-qa/materials-qa show opaque dot clock, coloured CPU and cream calendar, frosted weather and flip clock, art-color music fallback, and mixed material Dock. Enable/disable and Spotlight checks pass. Weather and MPRIS were unavailable in this fixture, so live data-dependent artwork colour transitions and all widget combinations have not been visually verified. Mac offline. Twelve modified/new module files deployed to existing Gokko preview; preferences byte-identical, shell active, Gokko and Spotlight selection unchanged. Backup ~/.local/state/ryoku/gokko-widget-materials.g887_wmr. Temporary NixOS preview, not a new system generation. New options are backward-compatible when reading existing version 2 files, but older builds may reject newly saved options/designs; back up before downgrading.


### App folders and record widget framing (2026-12-13)

App Folder is now an independently configurable item in the Dock and Launchpad galleries. The Dock context menu exposes Create folder with apps; the editor stores the name and selected desktop-entry IDs, retaining compatibility with legacy named Launchpad groups. Folder previews display app icons and a separate transient panel opens the selected apps. Dock-created folders are scoped to their Dock Space. Filesystem Folder still opens a chosen directory externally; embedded file browsing and app-on-app folder creation remain outstanding.

Added Rounded numeral and Wide numeral clock designs, Half Cover, Vinyl Compact and Vinyl Compact Art Color music variants. Rebuilt the two Horizon weather variants with a separate sun/moon and curved horizon treatment. Widget records now display circular track artwork at their center, with horizontal cards framing a partial disc at the lower-right edge. Portrait/square vinyl cards retain their full disc, and the fullscreen record retains its printed center label. The existing playback-driven rotation is preserved.

Validation: 25 model tests and two paired Gokko switch/recovery checks passed. RTX 5060 headless Umbriel captures in ../.desktop-qa/folder-qa/ show the new cards, centered-above-Dock folder panel, creation inspector and selected apps. Actual pointer-based creation and selection persisted to the isolated preference file; outside click closed the folder. The paused music captures are byte-identical, while playing captures differ. Live data-dependent Horizon weather and every variant/shape combination are not exhaustively verified. Mac offline; the reference is the supplied screenshots and official LaunchMe documentation (Dock Apps and folders, Dock players, launcher and notch widgets). No claim of pixel parity. Previous live module retained at ~/.local/state/ryoku/gokko-folders-vinyl.bo34o0sf; existing preferences preserved.


### Dot clock and folder consistency (2026-12-13)

Centered the complete four-digit matrix on its actual dot extents. The two separator dots share the center column and symmetric rows. Both Dots and Matrix use the corrected layout. Folder previews, opened folders and the app picker now use Dock.iconFor, the same reactive icon-theme resolver as the Dock. The folder panel uses the host's existing Gokko widget material with screen-relative backdrop coordinates. The active Dock Space filters folder members from the standalone app strip using canonical desktop-entry identities, including running apps, without changing saved pins. Removing a member restores its ordinary visibility if pinned or running. Drag reordering translates visible app indices to the complete pin list. Empty app strips use no space outside edit mode.

Validation: 26 model tests and both paired switch/recovery checks pass. Isolated compositor captures in ../.desktop-qa/folder-polish/ verify clock placement, folder opening and glass, and icon consistency with the fixture's theme. The user's live WhiteSur appearance has not been individually compared after deployment. Live settings preserved; backup ~/.local/state/ryoku/macshell-folder-polish.3pruduwj. Temporary preview only.


### Spotlight glass and Launchpad activation (2026-12-13)

Spotlight in the paired MacShell catalogue now uses the existing WidgetMaterial/CardWidget renderer for the search pill, navigation discs, search results, applications, clipboard, emoji and clipboard menu. The previous Spotlight-specific dark veil and reduced-refraction backdrop are no longer used for these surfaces. This uses the widget wallpaper material, not live window capture. The original Spotlight search logic and primary launcher selection are unchanged.

Enhanced Dock settings now offer Launchpad activation: Hot corner (default), Dock button, or Both, stored independently per Dock Space. An eight-logical-pixel bottom-left trigger waits 160 ms before opening. The trigger is scoped to the active enhanced Dock output and is unloaded with Enhanced Customization. An input region preserves the corner during Launchpad display; repeated activation is suppressed while open. Configured launcher items are retained but hidden in hot-corner mode. The fallback button uses a new stacked-panel SVG and the Dock context menu can always open Launchpad.

Validation: 28 model tests, 12 catalogue component tests and both switch/recovery checks passed. Headless Umbriel GPU tests in ../.desktop-qa/spot-corner/ confirmed pointer activation, short-pass rejection, Dock-button click, Both mode, dismissal by clicking empty space, deactivation and a real Firefox Spotlight query. Inspected idle and results screenshots. Escape while the pointer remained in the corner did not reliably dismiss in the headless harness; keyboard dismissal on the physical session and additional compositor/output combinations remain unverified. The existing live preferences were preserved byte-for-byte. Live backup: ~/.local/state/ryoku/macshell-spotlight-corner.g1ohobcr. Temporary preview, not a declarative NixOS deployment.
