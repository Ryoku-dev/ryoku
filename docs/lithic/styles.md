# Styles and colours

Every Ryoku surface wears the desktop's look. The reader chooses it once, in
**Settings › Appearance › Style**, and everything Ryoku draws follows at
once, without a restart. Ryoku Settings (the Hub, `ryoku/hub/quickshell/`) is
the reference: it is drawn entirely through the Lithic library and follows
every key on this page. This page is the rule, what the Hub does with each
choice, and how to meet it in each stack.

## The rule

An app made for Ryoku must:

1. **Draw in all four styles**: Lithic, Material, Adwaita and Fluent.
2. **Offer both colour sources**: Ryoku's own colours, the default, and the
   wallpaper's Matugen palette (or a fixed scheme set with the wallpaper).
3. **Work in light and in dark**, on both colour sources.
4. **Honour Contrast** (standard or high) **and Tint** (Lithic on the
   wallpaper's colours only).
5. **Follow a change live**, without a restart.
6. **Keep no copy of the choice.** Read the desktop's choice and never offer
   a style or colour picker of your own. To send the reader to it, open
   Settings › Style (`ryoku-shell hub open style`).

### Optional authored desktop designs

Settings > Appearance > Style also offers **Desktop component design**.
**Ryoku style** is the existing default: subshells and independent components
follow the four styles above. **Subshell design** preserves each selected
component's authored shapes and typography. A mixed bar, dock and launcher each
use their own design. This is `theme.subshellDesign`: `system` or `original`.

This choice applies to desktop components, while Settings and other Ryoku
applications keep `theme.design`. Both modes keep the Settings palette,
light/dark and contrast choices; original design introduces no private colour
source. Shell contributors use `shell.barkit.StyleRect`, with authored radii,
and `Theme.designRadius(authored, shared)` or `Theme.designFont(authored)` for
tokens that differ between the two modes. Explicit shape overrides continue to
work. Do not add `native` to the global application-style list.

The state minerals (jade, lapis, amber) never change with the style or the
colours ([palette.md](palette.md#fixed-minerals)).

## The four styles

A style is a file. It answers, for every shared part, which corner it has, which
role paints it, how it shows state, how big it is and how it moves. An app draws a
part by name and never asks which style is on.

| Style | File | What it is | Its pages |
|---|---|---|---|
| **Lithic** (default) | [style.json](style.json) and [tokens.json](tokens.json) | Ryoku's own: cut corners, panes drawn in hairlines, one colour for the action | this folder |
| **Material** | [material/style.json](../material/style.json) | Material 3 with the Expressive parts: pills, tone instead of lines, springs, ripples | [docs/material](../material/README.md) |
| **Adwaita** | [adwaita/style.json](../adwaita/style.json) | GNOME: grey washes, boxed lists, short cross-fades | [docs/adwaita](../adwaita/README.md) |
| **Fluent** | [fluent/style.json](../fluent/style.json) | Windows 11: corners of 4 and 8, a 1 px outline, layered planes | [docs/fluent](../fluent/README.md) |

### What a style file says

All four files have the same keys. The generator refuses a file that lacks one or
has one of its own.

| Key | Says | Example |
|---|---|---|
| `shape` | `cut` (45 degrees) or `round` | `"round"` |
| `palette` | `own` (Lithic's ladder) or `desktop` (Material roles), see [below](#style-and-colour) | `"desktop"` |
| `steps` | for a shape an app draws from a cut: cuts up to the first number get the second as radius. Empty in Lithic | `[8, 12]` |
| `corner` | the corner of each named part, in px; 999 is half the height | `"menuItem": 4` |
| `paint` | the role each named part wears | `"switchOff": "fg@0.15"` |
| `look` | which face a part has, as a word or true and false | `"rows": "segmented"` |
| `shadow` | drop, blur and strength of a part that floats | `[2, 6, 0.3]` |
| `spring` | damping ratio and stiffness; 0 stiffness means a curve and a duration do the job | `[0.8, 380]` |
| `size` | heights, insets, gaps and icon sizes, in px | `"plaqueHeight": 40` |
| `motion` | durations in ms, and the curves | `"switchMove": 213` |
| `alpha` | strength of hover, press, disabled and the scrim | `"hoverInk": 0.08` |
| `type` | family, weight, size and line of each type role | `"row": { ... }` |

Lithic's `size`, `motion`, `alpha` and `type` are [tokens.json](tokens.json) itself. The
other three files list there only what they change, and all three list the same keys.

A **paint** is a role from [palette.md](palette.md) (`stone4`), a share of one
(`fg@0.1`), `none`, or two of those as `dark|light` (`stone4|ground`): the first on a
dark palette, the second on a light one.

### The generator

`docs/lithic/library/go/cmd/lithic-tokens` checks the four files and writes them into
every stack. Never edit what it writes.

```sh
cd docs/lithic/library/go
go run ./cmd/lithic-tokens          # write
go run ./cmd/lithic-tokens -check   # fail if anything is stale
```

| Reads | Writes, under `docs/lithic/library/` |
|---|---|
| `tokens.json` | `go/tokens/tokens.go`, `qml/Lithic/LithicTokens.qml`, `web/tokens.css`, `web/tokens.js` |
| the four `style.json`, `docs/material/colours.json` | `go/design/styles.go`, `qml/Lithic/LithicStyles.qml`, `web/styles.css`, `web/styles.js` |
| `docs/material/loading.json` | `go/design/loading.go`, `qml/Lithic/loading.js`, `web/loading-shapes.js` |

### What an app names

Use the library's control first: it already knows its part. To draw a shape of your own,
give it the name of the part it is.

| Family | Parts (`corner` keys) |
|---|---|
| buttons | `button`, `iconButton`, `fab`, `splitInner`, each with a `...Press`; `key` |
| fields | `field`, `fieldPress`, `search` |
| choices | `chip`, `chipOn`, `chipPress`, `segmentTrack`, `segment`, `segmentOn`, `segmentPress`, `switchTrack`, `switchKnob`, `slider`, `tab`, `tabMark`, `swatch` |
| rows and planes | `row`, `rowInner`, `rowHover`, `card`, `tile`, `pane`, `nav`, `railItem` |
| floating | `menu`, `menuItem`, `menuItemEdge`, `dialog`, `drawer`, `snackbar`, `tooltip`, `toolbar` |
| small | `badge`, `progress`, `thumb` |

`paint` has more names than `corner`: a part's stroke (`cardStroke`), its ink (`rowInk`)
and its chosen form (`rowOn`, `rowOnInk`) are paints of their own. Read them in
[style.json](style.json).

### Lithic's ornaments stay in Lithic

Rulers, ticks, registration marks, section numbers, hatching, wedge notches, the sliding
liquid mark, the sink on press and the draining blade are Lithic's. `look.engraved` is
true only there, and a surface draws an ornament only where it is true. The parts with
a face per style have their own flag: `look.badge` (wedge or dot), `look.mark`,
`look.progress`, `look.working`, `look.snackbarLife`. If an ornament told the reader
something, such as a count or an order, say it with a part the style has.

### What an app never does

- Set a radius or a colour value.
- Name a style, in a condition or a file. It names a part, or asks a `look` flag.
- Keep a style or colour picker of its own.
- Change a generated file, or put a style's number in its own code.

Some surfaces still name one: the OSD and the notification pop-ups load a whole layout per
style (`OsdLook.qml`, `NotificationLook.qml`), and ryoshot, Ask and Orpheus have a `Look.qml`
of their own. That is work to do, not a pattern to copy.

## Style and colour

The style is `theme.design`; the colours are `theme.colours`, a separate key. Changing one
never changes the other choice: a reader who picks Material keeps Ryoku's colours or the
wallpaper's, light or dark, and contrast. What a style does decide is **which role** a part
wears, and how the roles are filled:

| | Ryoku's colours | The wallpaper's |
|---|---|---|
| **Lithic** (`palette: own`) | its signature table | its own lightness ladder, dyed with the palette's hue; takes Tint |
| **Material, Adwaita, Fluent** (`palette: desktop`) | Ryoku's colours as Material roles, [material/colours.json](../material/colours.json) | Matugen's Material roles as they are |

The three set planes apart by tone, and Lithic's table is drawn for lines: four of its
planes are the same black. So they take Material roles on both sources, with Ryoku's accent
kept. [material/palette.md](../material/palette.md#7-ryokus-own-colours) has the values and
the method, [palette.md](palette.md#3-mapping-palette-roles-to-lithic-roles) both recipes.

The planes a window lays out are paints too (dark, then light where it differs):

| Style | Sidebar (`side`) | Page (`pane`) | Page stroke | Group of rows (`card`) | Group stroke |
|---|---|---|---|---|---|
| Lithic | `ground` | `stone2` | `vein` | `slab` | `vein` |
| Material | `stone3` | `ground` | none | `stone3` | none |
| Adwaita | `stone3` | `ground`, `stone1` | none | `stone4`, `ground` | none |
| Fluent | `ground`, `stone3` | `stone3`, `stone1` | `vein` | `stone4`, `ground` | `vein` at 0.7 |

## Where the choice lives

Apps only read these. Settings writes the `theme.*` keys through the shell
daemon, which validates every value
(`ryoku/shell/ipc/settings.go:78-90, 699-704`), and light or dark through
`ryogami settings set theme.mode` (`ryoku/hub/quickshell/schema/style.js:41-48`).

| File | Key | Meaning |
|---|---|---|
| `~/.config/ryoku/shell.json` | `theme.design` | `lithic`, `material`, `adwaita` or `fluent` |
| `~/.config/ryoku/shell.json` | `theme.colours` | `ryoku` or `wallpaper` |
| `~/.config/ryoku/shell.json` | `theme.contrast` | `standard` or `high` |
| `~/.config/ryoku/shell.json` | `theme.tint` | `off`, `low` or `medium` |
| `~/.config/ryoku/shell.json` | `theme.motion.reduce` | reduce motion ([motion.md](motion.md#reduced-motion)) |
| `~/.config/ryoku/shell.json` | `themePalette` | a fixed scheme's roles, when one is set |
| `~/.config/ryoku/matugen.json` | `mode` | `dark`, `light`, `smart` (Automatic) or `sun` |
| `~/.config/ryoku/theme.json` | `followWallpaper` | whether the wallpaper's palette is used at all |
| `~/.cache/ryoku/colors.json` | the whole file | the wallpaper's palette (Material roles) |

A missing or unknown value is the default: Lithic, Ryoku's colours, standard
contrast, tint off. Watch the files and reload when one changes; the Hub
watches `shell.json`, `theme.json`, `matugen.json` and `colors.json`
(`ryoku/hub/quickshell/ShellBody.qml:55-78`).

For a run that must not follow the desktop (a gallery, a test, a render), set
`LITHIC_MODE=dark|light|follow` and `LITHIC_DESIGN=<style>`; they win over
the files.

## What the Hub does when the style changes

The Style page (`ryoku/hub/quickshell/pages/Style.qml`) draws the four styles
as tiles over a live preview:

- Resting on a tile previews that style; choosing it writes `theme.design`
  through `Changes`, with the notice "Design set to %1" and Undo
  (`Style.qml:24-36`).
- The preview is a real piece of Settings (tree lines, a card of rows with a
  switch, a choice and a slider, the page's buttons) drawn inside a
  `DesignScope` with that style's roles and planes
  (`components/style/StylePreview.qml:7-22`). A "Picture" chip and a caption
  say nothing in it can be clicked, and a pane of glass over it keeps hover and
  clicks off
  (`Style.qml:80-117`). It fades in from 0.35 over 240 ms when the style
  shown changes (`Style.qml:119-130`).
- The Tint row is shown only in Lithic (`Style.qml:45-46`) and only on the
  wallpaper's colours (`schema/style.js:55-60`).
- "Palette in use" shows the colours being worn, with a line saying whether
  they are Ryoku's, a fixed scheme or the wallpaper's
  (`components/style/PaletteStrip.qml:38-44`).

When `shell.json` changes, `Lithic.reload()` runs and the whole window takes
the new style in one pass:

- `Tone` reads the new planes and `Tone.engraved`, which is `look.engraved`
  (`Singletons/Tone.qml`).
- Every shape is a `CutRect` and every control the library's, so each takes the new
  style's corner, paint, size and motion.
- The sheet shows only in Lithic: the registration sheet, masthead, folio, colophon,
  plate and numbering ([design.md](design.md#2-vocabulary) names them) and the kanji gloss
  ask `Tone.engraved`. In the other three a plain bar stands over the page
  (`components/TopBar.qml`), and the sidebar takes the style's own row height, icon and
  wash (`components/nav/NavRow.qml`).

## How to do it

### QML (Quickshell), with the Lithic library

The library does all of it. Your part:

1. `import Lithic` and use its controls (`Plaque`, `Toggle`, `Segmented`, `SettingRow`,
   `Menu`, ...). Each already draws all four styles.
2. Draw a shape of your own with `CutRect`, never a `Rectangle` with a `radius`. Name the
   part and take its paints:

   ```qml
   CutRect {
       part: "card"
       fill: Lithic.paint("card")
       strokeColor: Lithic.paint("cardStroke")
       strokeWidth: 1
   }
   ```

   `partTo` and `morph` (0 to 1) change one part's corner into another's, `shadow` names a
   shadow, and `pressSource` gives it the ripple where the style has one. A row of a list
   lies on a `RowPlane`, which knows how the style builds its lists. A shape that is no
   part names a `cut` from the scale ([design.md](design.md#5-shape-the-cut-scale)) instead
   of a `part`, and `steps` turns it into a radius.
3. Read the rest from the style: `Lithic.style.size`, `Lithic.style.look`,
   `Lithic.style.alpha`, `Label { typeRole: "row" }`, and
   `Lithic.duration(Lithic.style.motion.select)`, never a number. Hover and press are
   `Lithic.stateFill(base, ink, hovered, held)`. A value that moves is a `Spring` or a
   `ChiselNumberBehavior`, which follow the style's spring or curve.
4. Call `Lithic.reload()` when one of the files changes. The snippet to copy
   is in [library/qml/README.md](library/qml/README.md#palette-lifecycle).
5. `Lithic.reduceMotion` follows `theme.motion.reduce` on its own, read with the palette.
   Bind it only when the surface has more reasons to stop, as the shell does for low power.
6. To show a style that is not in use (a preview), wrap real controls in a
   `DesignScope { lithicDesign: "material" }` and take their colours from
   `Lithic.rolesFor("material")`, as `StylePreview.qml` does. A part that can stand in
   one reads `Lithic.styleOf(this)` instead of `Lithic.style`, and passes it on:
   `Lithic.paint("card", s)`, `Lithic.typeStyle("row", s)`.

Do not set `Lithic.mode`, `contrast` or `tint` yourself: the library reads
them from the desktop.

### Shell surfaces on `Ryoku.Ui` Tokens

`Tokens.radius` follows the style, but only as a rounded radius: it is 6 in
Lithic, 12 in Adwaita and 16 in Material (`ryoku/ui/Singletons/Tokens.qml:138`),
so a Tokens surface cannot cut. Its colours come from its own palette chain,
and it watches `theme.design` but never `theme.colours`, `theme.contrast` or
`theme.tint` (`Tokens.qml:319`). A Tokens surface meets the rule by moving to
the Lithic library ([working.md](working.md#upgrade-a-ryoku-qml-surface)).

### Go with Gio, and the terminal

Use the Lithic Go library ([library/go/README.md](library/go/README.md)). It
reads the choice as the QML library does. Your part:

1. Read the desktop once with `palette.ReadDesktop()` and build the theme with
   `theme.NewFor(desktop)`: it carries the roles, the style
   (`theme.Theme.Design`) and reduced motion.
2. Run `palette.WatchDesktop` for the life of the window, not only while
   following the wallpaper: it calls back only when the look changed, and the
   window's goroutine swaps in `theme.NewFor(next)` and invalidates.
3. Draw every shape through `kit` (`kit.Fill`, `kit.Stroke` and the controls). For a part
   of your own, `th.Spec()` is the style file (`Corner`, `Paint`, `Look`, `Size`, ...) and
   `th.Paint(th.Spec().Paint.Card, under)` the colour; `th.Corner(gtx, cut, bounds)` sizes
   a shape that is no part. Never a radius of your own. A
   card that is one button answers through `kit.PressPlane`.
4. Take the window's planes from `th.Planes()`, as the Hub's `Tone` does.
5. For a preview of a style not in use, take its roles from
   `desktop.RolesFor(design.Material)`.

Do not offer a mode, contrast or tint of your own. The terminal (`term`)
draws only in Lithic: `term.NewThemeFor(desktop)` gives it the desktop's
colours, light or dark, contrast and tint.

### Web and Wails

Use the Lithic web library ([library/web/README.md](library/web/README.md))
and follow the same [motion contract](motion.md#stack-notes) as QML and Gio.
The web library does not read the desktop's choice itself: the host passes the style
(`?design=`, `setDesign()` or `data-lithic-design`), the palette and the reduced-motion
setting. `styles.css` holds every style's values (`--lithic-corner-*`, `--lithic-paint-*`
under `[data-lithic-design="..."]`) and `styles.js` the same as data; a page names a part's
variable, never a number. An app with its own components can take only the variables
([library/web/README.md](library/web/README.md#use-only-the-variables)).

## Add a part, a key or a style

**A part or a key.** First look for one that already means it.

1. Name it in all four `style.json`: `corner`, `paint`, `look`, `shadow` and `spring` are
   spelled out in each. A `size`, `motion`, `alpha` or `type` key goes into `tokens.json`
   with Lithic's value (a size also into `sizeNotes`) and into the other three files.
2. Take each number from that style's own pages, and add it there with its source if it is
   new. Lithic's value must draw what Lithic draws today.
3. Run the generator, then use the key in QML, Go and the web. A new `look` word needs a
   face in each stack. A paint may only name a role in `paintRoles`
   (`cmd/lithic-tokens/styles.go`).
4. Run `go test ./...` in `library/go` and the stack's tests, and look at the part in all
   four styles, dark and light.

**A style.** It is a folder `docs/<name>/` with the same pages as the others and a
`style.json` with every key. Then add its name where the four are listed:

- `styleNames` in `library/go/cmd/lithic-tokens/styles.go`;
- `designs`, `_iconFaces` and `_types` in `library/qml/Lithic/Lithic.qml`;
- `names` and the constants in `library/go/design/design.go`;
- `designValues` in `ryoku/shell/ipc/settings.go`, or the daemon refuses the choice;
- `designs` in `ryoku/hub/quickshell/schema/style.js`, the tile in Settings;
- the folders the vault ships: `release/packages/ryoku-desktop/payload.sh` and
  `nix/packages/ryoku-desktop-data.nix`.

## Where each stack stands

Be honest about it in a review: a surface is only done when its stack can
meet the rule. The surfaces named are from the system audit of every Ryoku
UI against the Hub (2026-11-16).

| Stack | Surfaces on it | Four styles | Ryoku and wallpaper colours from the desktop | Light, dark, contrast, tint |
|---|---|---|---|---|
| QML Lithic library | the Hub, quick settings, Quick Ask, the clipboard, Kit, the dictation card, the game bar, the OSD, notification pop-ups, ryoshot, welcome | Yes | Yes | Yes |
| `Ryoku.Ui` | Ask, launcher, ryopin, keys hint, the Stage Editor pages, the session confirm, Orpheus's settings, store shells | Yes: its controls are the library's own parts under their old names | Yes: `StylePalette.qml` reads the library's | Yes |
| Shell `Theme` singleton | the bar frame, popouts, the notification history, the Ryoku dock, the sidebar | Yes: corners and paint come from the style, unless a subshell keeps its own look | Yes, through `StylePalette` | Yes |
| A surface's own `Theme` | the launcher, workspace overview, desktop widgets, the Ryogami picker | Yes: each is a set of names over the library or `Ryoku.Ui` | Yes | Yes |
| Looks of their own | Kairos, store bar styles, the plugin kit (`plugins/kit`) | No, on purpose: a bar style or a plugin is a look the reader picked | Their palette follows the desktop's accent | Light and dark from the palette |
| Go library (Gio, terminal) | Ryofiles, Ryoport, Ryostore, Ryotunes | Yes: every part draws in all four. The terminal stays Lithic | Yes: `palette.ReadDesktop` and `WatchDesktop` | Yes |
| Web library | RyoManager, Ryoku web pages; Ryoni maps its own parts from the same style files | Yes: every part draws in all four; the host passes the style | Both exist, but each page picks | Yes |
| Matugen app templates | terminals, GTK, Qt, editors | n/a | The wallpaper's palette whatever `theme.colours` says; the Hub tells the reader so (`components/style/PaletteStrip.qml:41`) | Light and dark from the palette |

A stack marked "No" or "Not yet" is the next work, not an exception: an app
on it does not meet the rule until its library does. When you bring a
library up, move it to "Yes" here in the same commit.

## Check it

Before calling a surface done, look at it in:

- each of the four styles,
- Ryoku's colours and the wallpaper's (on a colourful wallpaper),
- dark and light,
- standard and high contrast, and each tint in Lithic on the wallpaper's
  colours.

Change each one while the surface is open: it must follow without a restart,
and nothing may keep the old shape or colour. Compare it with the Hub in the
same look. The full review is [checklist.md](checklist.md#styles-and-colours).
