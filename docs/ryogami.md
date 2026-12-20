# Ryogami

Ryogami owns wallpaper selection, restore, live playback, and the wallpaper
frames consumed by the shell. The picker and Stage Editor send requests to its
Unix socket; they never write wallpaper state themselves.

## Targets

A wallpaper can target every display, one display, or one workspace. The picker
exposes **All**, **This monitor**, and **This workspace**. The workspace choice
shows the active workspace name for the monitor where the picker opened. With
**Apply only on the picker monitor** on, a plain pick and its hover preview
both stay on the picker's monitor.

Random rotation keeps per-display choices: once a display has its own
wallpaper, each display gets its own pick on every tick.

`ryogami wallpaper set PATH` without `--screen` follows the picker monitor
setting: on a desk with more than one display it sets the focused display
only. `--screen '*'` always sets every display.

`ryogami wallpaper import PATH` copies a picture or clip from anywhere into the
library (the wallpaper or video folder the picker scans), then sets it the same
way. A file already in the library stays where it is, an identical copy is
reused, and a different file with the same name is kept beside it as
`name-1.ext`. Dolphin's **Set as Ryoku Wallpaper** uses it, so the picture is in the
picker afterwards.

The effective wallpaper on each display is resolved in this order:

1. the active workspace assignment;
2. that display's assignment;
3. the all-display `*` assignment;
4. the shipped default wallpaper.

Workspace assignments live in
`~/.cache/ryogami/workspaces.json`, beside `outputs.json`. The file is
versioned and daemon-owned. An entry records the window-manager provider's
stable workspace id plus its last name and output. The id is authoritative. If
a dynamic workspace is recreated with a new id, Ryogami uses the matching name
as a fallback and moves the assignment to the new id. Consumers only provide
neutral workspace frames from the window-manager seam.

`wall.apply` accepts `target: "workspace"` and a workspace object. The explicit
`wall.assign` and `wall.unassign` methods use the same target. The command-line
forms are:

```text
ryogami wallpaper set --workspace [--screen OUTPUT] PATH
ryogami wallpaper assign [--screen OUTPUT] [PATH]
ryogami wallpaper unassign [--screen OUTPUT]
```

`assign` without a path pins the wallpaper currently inherited by that
workspace. This is what the Stage Editor's **Use for this workspace** action
uses.

## Switching and restore

Workspace activation is handled per output. The first workspace frame after
startup restores with a cut. Rapid workspace cycling cuts intermediate choices,
then performs one reveal after the active workspace settles. Static images,
videos, and Wallpaper Engine scenes all use the same precedence. Videos publish
their poster first and keep at most one player on each output; changing one
output does not restart another output's player. A newly connected output first
restores its display fallback, then its active workspace assignment.

Stage scenes remain keyed by wallpaper path. Assigning the same image to more
than one workspace shares its Depth, Parallax, and layer scene.

## Preview

The picker previews a still through `wall.preview` before committing it. A
preview paints on the target outputs without recording anything: no
assignment changes, no apply count moves, no applied event fires, and the
palette stays with the committed wallpaper. The frame entries a preview
publishes carry a `preview` flag, so the shell and its readers can tell the
paint apart from a commit. Previewing another still replaces the preview,
and applying a wallpaper supersedes it. An apply that covers fewer displays
than the preview puts the committed wallpaper back on the rest. Closing the
picker clears the preview (`wall.preview.clear`, or `ryogami wallpaper
preview-clear`) and repaints each covered output's committed wallpaper. Only
stills preview; videos and Wallpaper Engine scenes apply directly.

## Transitions

Open **Settings > Wallpaper > Transitions**. Pick a family, then a transition.
The preview uses library thumbnails and the same renderer as the desktop. It
doesn't change the wallpaper. **Random** chooses from all 75 effects and skips
the previous random pick. Choosing a family selects its first effect. Selecting
an effect by name also selects its family.

- **Studio** stages a picture as a cutout, moving slats, a crop relay, a sunlit
  arcade or a framed paper heart. **Use preset timing** gives each effect its
  own duration between 3 and 3.9 seconds. Turn it off to use **Duration**.
- **Sand** has Bloom, Maelstrom, Murmuration, Donut, Globe, Helix, Galaxy,
  Möbius strip and Tornado. Give the grains at least four seconds to leave
  one image and form the next. **Low** reduces the grain count.
- **Ryoku** exposes the 22 original reveals by name. Each keeps its own easing
  and runs for 2.2 seconds. **Fade**, **Wipe**, **Warp** and **Break up** keep
  the earlier 39 effects and use **Duration**.

Set a transition to **Primary only** to animate one of the displays being
updated. Other targets switch immediately. If the primary is missing, the
first target animates. **Transition FPS** limits the reveal independently of
video playback. Disabling transitions or reducing desktop motion cuts directly
to the next picture. Turn off **Show preview** to stop the settings animation.

```sh
ryogami wallpaper settings wallpaper transitions
ryogami settings set transition.shader sand-mobius
ryogami settings set transition.shader paper-heart
ryogami settings reset transition.shader
```

The reset restores Random. An earlier `sand` selection becomes `sand-bloom`.
To open the picker ready for typing, turn on **Open search with the picker**
in **Settings > Picker > Filter and search**. The bar can stay visible,
appear at the top edge on hover, or stay hidden until **Shift+Up**. Search
and open filters keep it accessible. Opening the picker over a card no longer
requests a wallpaper preview before you move or navigate.

## Image optimisation

New PNG, JPEG and GIF wallpapers are re-encoded to WebP when they land in the
library (**Settings > Wallpaper > Library > Images and recovery > Auto-optimise new images**,
on by default). The original goes to Ryogami's trash for the configured number
of days. When the file on screen gets replaced, Ryogami moves its own state to
the WebP copy: display and workspace assignments, library entries, playlists
and the recorded wallpaper that rice saves read.

## Downloading wallpapers

The Download browser (Ctrl + D) searches Wallhaven, Steam Workshop, Unsplash,
Pexels, YouTube, Bing, MoeWalls, MotionBGs, Ryostore and GitHub repos. Every
result card and the preview pane carry **Apply** and **Save**. Save downloads
into the library. Apply downloads when needed and sets the result at once,
stills and live wallpapers alike: a YouTube result applies its clip window and a
Workshop item applies as a scene. Enter applies the focused card. A source's
"Search only when I press Apply" setting is about filters only: changes wait for
the drawer's Apply button or Enter instead of searching on every change.

Workshop downloads go through the Steam client. Ryoku does not ship the
Steamworks helper, because it would mean redistributing Valve's library.

Ryogami looks for Wallpaper Engine in every library Steam lists in
`libraryfolders.vdf`, so an install on a second drive or under Flatpak Steam
shows its Workshop scenes, and scenes render with that install's `assets`
folder. **Workshop directory** and **WE assets directory** in Settings > Wallpaper > Sources
override both. Scenes, videos and web projects already on disk show up in the
Workshop tab as soon as the first scan after a fresh install finishes.

Web projects (Wallpaper Engine `type: "web"`, such as Matrix Rain) render
through one `ryogami-web`, a WebKitGTK host owning one layer-shell window and
`WebKitWebView` per output, covering the whole output including the gaps around
the bar islands. Each item is served from its own root-limited `ryogami://`
origin with file and universal file-origin access disabled, so page scripts can
load project assets without reading files elsewhere or bypassing CORS. A local
sink proxy blocks page requests outside `ryogami://`, so a project cannot reach
localhost services or the internet, and the picker's mute and volume controls
apply to its audio. Outputs share one `WebKitWebContext` and
`WebKitNetworkProcess` while each keeps its own `WebKitWebProcess`, so adding a
monitor does not duplicate the UI and network processes. If one output's web
process dies, its view is recreated in place after a short backoff without
disturbing the other outputs; after repeated crashes the helper exits cleanly
for the daemon to respawn. The item's still
stays painted until the view reports ready, including while playback is paused
or recovering after a crash. Each project's declared properties are exposed in
Scene properties and applied live through `applyUserProperties` (with
`applyGeneralProperties` for the configured FPS); scene and web property
overrides persist together. Pages that call
`window.wallpaperRegisterAudioListener` receive a 128-value stereo spectrum
(64 log-spaced bands per channel) captured from the default PulseAudio/PipeWire
sink monitor while a web wallpaper runs. `ryogami-web` pins `screen` metrics to
the CSS viewport and `devicePixelRatio` to the output's real physical/logical
scale so canvas wallpapers stay sharp without allocating four times the
pixels.

Scenes that follow the cursor (camera parallax, mouse-driven effects) react
while the pointer is over the desktop, the same way Stage's Parallax does. The
desktop surface sits above the scene, so the shell reports hover positions and
ryogami passes them to the scene renderer, at most 60 times a second and only
while a scene is on that monitor. This needs skwd-paper beta.27 or newer.

Searching never holds up the picker. The daemon answers slow requests
(provider and Workshop searches, semantic queries, colour previews) on their own
workers, a newer search from the same picker cancels the older one, a search
gives up after 20 seconds, and download progress is sent at most eight times a
second.

## Settings

The picker's settings have five tabs: **Wallpaper** (Library, Sources,
Playback and displays, Transitions, Automation), **Colours** (Source, Scheme,
Apps and outputs, Palette bridge, Desktop accents, Designer), **Lighting**,
**Picker** (Picker, Filter and search, Layout and position, Motion, Picker
keys) and **System** (Performance, Integrations). The interface language is
Ryoku Settings' (Time and language); the System tab links there.

```text
ryogami wallpaper settings [TAB] [SECTION] [CONTROL]
ryogami wallpaper collection wallpapers|themes|rices|workshop
ryogami settings get KEY
ryogami settings set KEY VALUE
ryogami settings reset KEY
```

`settings` opens the folio on a tab, section and control by key, for example
`ryogami wallpaper settings colours scheme theme.mode`; `-` skips a slot, and a
control alone finds its own section. The tab keys from before the regroup
(`theme`, `playback`, `performance`, `language` and the rest) still land on the
section their settings moved to. `collection` opens the picker on one
collection. `ryogami settings` reads or writes one setting through the daemon:
the value is JSON when it parses and plain text otherwise. The daemon is the
one writer of `matugen.json` (scheme, light or dark, contrast, leading colour,
the app roster) and of the theme keys in `theme.json` (`themeApps`,
`gtkTheme`, `gnomeAccent`), so other tools change them through this verb.

## Lighting

Settings > Lighting is the control for RGB hardware. OpenRGB covers USB
keyboards, mice and headsets plus SMBus memory and motherboards, `asusd` covers
ASUS laptop keyboards, and Ryoku covers QMK/VIA boards through `qmk_hid` or
VialRGB raw HID. Nothing is scanned or written until **Let Ryoku control
lighting** is on, and a device is touched only after it is adopted. **Follow
wallpaper & theme** adopts a device in a mode that can show a colour (its Static
mode, else a per-LED mode) and paints the current Matugen accent. Every later
palette change, from a new wallpaper or a fixed theme, repaints it. The picker
talks to the daemon, the daemon runs `ryoku-hub lighting`, and that command is
the only writer of `~/.config/ryoku/lighting.json`. QMK and Vial lighting is
re-applied when a board is plugged back in.

Arch, CachyOS and Void ship OpenRGB 1.0 (SDK protocol 6); Fedora ships
1.0~rc2 (protocol 5). The client speaks both and addresses devices by
controller ID on protocol 6, so a write lands on the intended device after a
hotplug. The OpenRGB server starts on demand through `ryoku-host transient`: a
systemd user unit, or a runit service on Void.

## Video codecs per edition

Fedora's `ffmpeg-free` has no x264 or x265. Ryogami encodes live wallpaper
clips and previews with OpenH264 there (the `openh264` package from Fedora's
Cisco repository), refuses HEVC sources it cannot decode with a clear message,
and disables the video optimiser with the reason shown beside it. Arch, CachyOS
and Void keep x264 and x265.

## skwd-wall v2 port review

Reviewed 13 December 2026. The latest public release was
[1.0.0-beta.29](https://github.com/liixini/skwd-wall/releases/tag/v1.0.0-beta.29)
on 10 November. The [v2 branch comparison](https://github.com/liixini/skwd-wall/compare/92202807ba4edc239ef723edeed2026b832bbc62...79fdbd6bc43084b38d4388280468c8f4d6f052cc)
changes only the README. Its [December preview](https://github.com/liixini/skwd-wall/blob/79fdbd6bc43084b38d4388280468c8f4d6f052cc/README.md)
shows subject-aware transitions, animated Wallpaper Engine previews and
another view mode. Recheck those against the next public source snapshot.

### What runs in Ryogami

The [Deck catalog](https://github.com/liixini/skwd-deck/blob/2f7ea97a6e3a9c3802696fa94313740da16c5303/crates/wall-proto/src/transitions.rs)
has 44 named effects plus Random. Ryogami already had 30 of those IDs, nine
older effects and 22 local masks. The Sand menu used to save a single
unrecognised ID, and the preview approximated whole families. All 44 IDs now
resolve, including the five Studio and nine Sand ports. The older effects
remain available so saved choices continue to work. Matching an ID does not
guarantee pixel-for-pixel agreement with Paper.

Ryogami owns selection and publishes the transition with each wallpaper
frame. The shell reveals the framed images, including the poster before
playback when one is available. Updating the separate Wallpaper Engine player
alone cannot change this step. The [daemon catalog](../ryoku/shell/ryogami/daemon/transition_catalog.go)
supplies `settings.schema`, the selector and the switch logic. The picker embeds
[WallpaperReveal.qml](../ryoku/shell/quickshell/shell/modules/wallpaper/WallpaperReveal.qml)
and the same compiled shaders that the shell loads from disk.

- [Studio](https://github.com/liixini/skwd-paper/tree/ab6d71d6abaeb0f519003c11ff968c9dc296ed11/crates/paper-shaders/src/effects/resources/studio)
  keeps the scene transforms and [preset timings](https://github.com/liixini/skwd-paper/blob/ab6d71d6abaeb0f519003c11ff968c9dc296ed11/crates/paper-control/src/transitions.rs).
  Procedural lighting and desktop palette roles replace the 5.9 MiB environment
  texture. Highlights and reflections differ.
- [Paper's Sand renderer](https://github.com/liixini/skwd-paper/blob/ab6d71d6abaeb0f519003c11ff968c9dc296ed11/crates/paper-shaders/src/sand.rs)
  starts with a 1920 × 1080 grid per image. Ryogami loads the Qt Quick grain
  module on demand. The vertex shader moves a fixed mesh with at most 24,000,
  64,000 or 150,000 grains per layer on Low, Auto or Full. The three paired
  styles overlap briefly. The other six use one mesh. Only the reveal needs
  the two captured images. Idle wallpapers release both captures.

### Other changes worth carrying forward

1. **Picker and library.** The beta.29 visibility, startup search and browse
   behavior are included. For the next picker change, exercise resize, scroll
   and wraparound in each local layout, including Duel and Deck. Upstream's
   Arrange geometry and [beta.28 looping rules](https://github.com/liixini/skwd-wall/releases/tag/v1.0.0-beta.28)
   assume different layouts. Keep placement per output. For [beta.25 library
   profiles and exclusions](https://github.com/liixini/skwd-wall/releases/tag/v1.0.0-beta.25),
   first give each library root a stable identity. [The scanner](../ryoku/shell/ryogami/daemon/scan.go)
   derives keys and thumbnails from relative paths. Two roots containing
   `sky/night.jpg` would otherwise share a key. Migrate favourites, tags,
   thumbnails and saved assignments together.
2. **Scheduling and colour.** The [schedule engine](../ryoku/shell/ryogami/daemon/schedule.go)
   already matches time, weather, dates, power and connected outputs. Expose
   its rules and playlists in the picker before adding an outdoors preset.
   [PickerState](../ryoku/shell/ryogami/picker/qml/PickerState.qml) still marks
   those editors, effects and the theme designer as unfinished. Keep colour
   editing on the existing daemon and palette bridge. Use Stage's depth and
   widget placement for foreground layers over stills and playback.
3. **Playback and scanning.** Benchmark a duplicate video on two displays
   and a cold library scan before adopting renderer sharing or GPU thumbnail
   encoding. Preserve independent mute, volume, pause and framing. Retain a CPU
   path for unsupported codecs. Check Workshop search filters separately from
   local scene playback when upgrading Paper.
4. **Drawing.** [Beta.27](https://github.com/liixini/skwd-wall/releases/tag/v1.0.0-beta.27)
   introduced a separate preparation pipeline with an optional model over
   500 MB. It needs a resumable cache, resource controls and a fallback for
   unprepared images. It is separate from the 44 named effects. This port
   downloads no models and starts no additional daemon.

### Verification

Run `go test ./...` in `ryoku/shell/ryogami/daemon`. For the renderer, build
the picker and run the [Qt test](../tests/qml/tst_wallpaperreveal.qml) from the
repository root with a Qt 6 shader backend. The test checks both endpoints,
the middle frame, particle coverage and switching away from Sand.

```sh
build=$(mktemp -d)
RYOGAMI_PICKER_BUILD="$build/build" ryoku/shell/ryogami/picker/build.sh "$build/qml"
QML_IMPORT_PATH="$build/qml:$PWD/docs/lithic/library/qml" \
  /usr/lib/qt6/bin/qmltestrunner -input tests/qml/tst_wallpaperreveal.qml
```

For a display check, change Studio to Sand mid-reveal, then choose a Ryoku
mask. Try **Primary only** with both outputs selected and again with only the
other display selected. Check that reduced motion skips the animation and
that the preview stops when the settings page closes.
