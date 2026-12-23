# Applying a palette

Lithic assigns jobs to colours, not fixed values. A **role** says what a
colour is for (the page, the ink, the accent, a failed state); the palette
the reader chose fills it in. The reader chooses once, for the whole desktop,
in Settings › Appearance › Style: Ryoku's own colours (the ryoku.dev palette
with its orange sun accent, the default) or the wallpaper's Matugen palette.
Light or dark, contrast and tint are chosen on the same page. The design style
(Lithic, Material, Adwaita or Fluent) is a separate choice and never changes
the colours ([styles.md](styles.md)).

The layers and their numbers are in [look.md](look.md#layers). This page says how a palette becomes roles and which role goes on which part
of the window, as Ryoku Settings (the Hub) does it. Colour values live in one
place, [tokens.json](tokens.json); nothing here or in an app repeats them.

Paths: the Hub is `ryoku/hub/quickshell/`, the QML library is
`docs/lithic/library/qml/Lithic/` (`Lithic.qml`, and `LithicTokens.qml`, which
is generated from `tokens.json`). The Go (`library/go/palette`) and web
(`library/web/palette.js`) resolvers implement the same recipe, and
`library/parity/check.sh` proves the three agree.

## 1. The roles

Every Lithic stack exposes the same roles (`Lithic.qml:15-40`):

| Role | What it is |
|---|---|
| `ground` | the darkest tone: the window, and the sidebar on it |
| `stone1` | a list between the side and the page |
| `stone2` | the page |
| `slab` | a card on the page: a group of rows, a search |
| `stone3` | a row, tile or plane under the pointer |
| `stone4` | what floats: menus, dialogs, popovers, the tree peek in the round styles |
| `field` | a control on a card: typed into, slid along, switched off, the chosen segment, a tonal plaque |
| `vein` | a hairline: a rule between rows, around a field and what floats |
| `edge` | the hairline of a control that must be found at rest, or the seam between adjacent panes that need a clearer boundary |
| `fg`, `fg2`, `fg3` | ink: what is read, what explains, what is quiet |
| `sel`, `onSel`, `onSel2` | the accent and the ink on it |
| `container`, `containerInk` | the accent's soft tone under what the reader picked, and its ink |
| `gold`, `goldInk`, `onGold` | the action colour: the one consequential plaque, gold type on paper, ink on the fill |
| `jade`, `lapis`, `amber`, `jasper` | the minerals: alive, becoming, needs you, failed |
| `scrim` | the shade under a dialog or a drawer |

`Lithic.dark` says which way the paper runs; `Lithic.source` says where the
colours came from (`signature`, `wallpaper`, `scheme` or `host`).

### Colour hierarchy on a screen

Set the hierarchy in lightness before assigning hue. Start with the
reading plane, its ink and the surrounding navigation. Keep large surfaces
quiet and use chroma in small areas for the current selection, the primary
action and named states. Put explanatory text in `fg2` and keep essential
labels and reading text at their intended contrast against the plane they
actually occupy. This follows the pairing of foregrounds with backgrounds
and the independent border roles in [shadcn/ui's theme](https://ui.shadcn.com/docs/theming).

Navigation and the reading area never share a tone: the step between them is
Lithic's look, and it carries the boundary without a line. Use `vein` for the
rules inside a plane, and `edge` for a mark that must be found at rest. In a
grayscale capture, check that the reading area, pane boundaries and primary action
still have a clear order. Then check the original colour and the actual
text and control composites against the contrast targets below.

## 2. Where the palette comes from

Settings writes the reader's choice through the shell daemon and ryogami
([styles.md](styles.md#where-the-choice-lives)); Lithic reads it
(`Lithic.qml:742-794`). An app never writes these.

| File | Key | Meaning |
|---|---|---|
| `$XDG_CONFIG_HOME/ryoku/shell.json` | `theme.colours` | `wallpaper` (what the desktop writes by default) or `ryoku` (also when the key is absent) |
| `$XDG_CONFIG_HOME/ryoku/shell.json` | `theme.contrast` | `standard` (default) or `high` |
| `$XDG_CONFIG_HOME/ryoku/shell.json` | `theme.tint` | `off` (default), `low` or `medium` |
| `$XDG_CONFIG_HOME/ryoku/shell.json` | `themePalette` | a fixed, named scheme's Material roles, when one is set |
| `$XDG_CONFIG_HOME/ryoku/matugen.json` | `mode` | `dark`, `light`, `smart` (Automatic) or `sun` |
| `$XDG_CONFIG_HOME/ryoku/theme.json` | `followWallpaper` | whether the wallpaper's palette is used at all (default true) |
| `$XDG_CACHE_HOME/ryoku/colors.json` | the whole file | the wallpaper's Matugen palette (Material role names) |
| `/etc/os-release` | `ID`, `ID_LIKE` | the edition, for its action colour (§6) |

`$XDG_CONFIG_HOME` defaults to `~/.config`, `$XDG_CACHE_HOME` to `~/.cache`.
Parse the files as plain JSON and ignore any key that is not a colour.
The daemon validates every value and loads an unknown one as the default
(`ryoku/shell/ipc/settings.go:686-692`).

Three environment variables override the files for one run (a gallery, a
test, a render): `LITHIC_MODE` (`dark`, `light` or `follow`),
`LITHIC_DESIGN` (a style) and `LITHIC_PALETTE_JSON` (a palette file)
(`Lithic.qml:746-749, 760-761, 783-790`).

### 2a. Which source the desktop chose

Lithic turns the files into a **mode** (`Lithic.qml:773-781`):

- `theme.colours` `wallpaper` is **follow**: the palette is read.
- `theme.colours` `ryoku` is **dark** or **light**: Ryoku's signature, and
  no palette is read at all. Light when `matugen.json` `mode` is `light`;
  dark when it is `dark`; with Automatic or Sun, light when the wallpaper
  palette's `surface` is light (luma above 0.5), else dark. The Style page
  describes Sun as following the time of day
  (`ryoku/hub/quickshell/schema/style.js:41-48`); Lithic itself reads only
  the palette's `surface`.
- Following, dark or light is the palette's own: dark when `surface` luma is
  0.5 or less (`Lithic.qml:732-734`).
- Following, the palette is the named scheme (`themePalette`) over the
  wallpaper's (`colors.json`, skipped when `followWallpaper` is false); a
  host palette from `LITHIC_PALETTE_JSON` or `setPalette()` wins over both
  (`Lithic.qml:643-659`). With no palette at all, following paints the
  signature.

So choosing Ryoku's colours **replaces the wallpaper scheme completely**:
dark and light paint the signature whatever `colors.json` and
`themePalette` hold (`Lithic.qml:662-666`). Only the edition accent (§6)
and, under Automatic or Sun, the paper's direction come from outside.

## 3. Mapping palette roles to Lithic roles

One function turns the source into roles. It runs the same in every stack
(`Lithic.qml:550-640`; `library/go/palette`; `library/web/palette.js`).

### Ryoku's colours (the signature)

Dark and light take the signature table for the mode and contrast as it
stands: `signature.dark`, `darkHigh`, `light` or `lightHigh` in
`tokens.json` (`Lithic.qml:562-571`). It is the ryoku.dev palette: warm
near-black paper with bone ink in dark, warm grey paper in light, and the orange sun as
both the accent (`sel`) and the action (`gold`). Only Lithic wears it as it
stands; Material, Adwaita and Fluent wear the same colours as Material roles
([material/palette.md](../material/palette.md#7-ryokus-own-colours)).

Both sources lay the planes on the same ladder. In dark each layer is lighter
than the one under it: `ground`, `stone1`, `stone2`, `slab`, `stone4`, with
0.08 of OKLCH lightness from sidebar to page and 0.05 from page to card
([look.md](look.md#layers)). 0.04 is the least that reads as a layer on a dark
screen without a line (`TestPlanesReadAsLayers`). Every step carries the
wallpaper's hue, so none of them turns grey. In light the card is the whitest sheet
and `stone3` and `field` step down from it.

### The wallpaper's colours in Lithic

In the Lithic style a palette **only dyes**. Lithic keeps every lightness
from its tone ladder (`tone.dark`, `darkHigh`, `light`, `lightHigh` in
`tokens.json`) and takes only the OKLCH hue and chroma of a Matugen role,
lowering the chroma until the colour fits sRGB (`Lithic.qml:574-623`). A
wallpaper changes what colour every plane is, never how far apart the planes
sit, so contrast holds on any wallpaper.

| Lithic role | Dyed by | Chroma cap (`tokens.json`) |
|---|---|---|
| `ground` | `surfaceVariant` | `dye.chroma.ground`, `dye.boost.ground` |
| `stone1` to `stone4`, `slab`, `field` | `surfaceVariant` | `dye.chroma.stone` |
| `vein`, `edge` | the stone dye | `dye.boost.vein` |
| `fg`, `fg2`, `fg3` | `onSurface` | `dye.chroma.ink` |
| `gold`, `goldInk` | `primary` | `dye.chroma.gold` |
| `onGold` | the gold hue | `dye.chroma.onGold` |
| `sel` | `primary` | `dye.chroma.sel` |
| `onSel` | the selection hue | `dye.chroma.onSel` |
| `onSel2` | `onSel` mixed toward `sel` by `alpha.onSel2` | |
| `jasper` | the hue of `error` | `dye.chroma.jasper` |
| `scrim` | the palette's `scrim` at `alpha.scrimDark` or `alpha.scrimLight` | |

A palette without `surfaceVariant` dyes the neutrals with `surface`. Any other role
it lacks takes its dye from `dye.fallback`.

### The wallpaper's colours in Material, Adwaita and Fluent

The round styles take the Matugen roles as they are (`Lithic.qml:671-700`):

| Lithic role | Matugen role |
|---|---|
| `ground`, `stone2`, `slab` | `surface` |
| `stone1` | `surfaceContainerLow` |
| `stone3` | `surfaceContainer` |
| `stone4` | `surfaceContainerHigh` |
| `field` | `surfaceContainerHighest` |
| `vein`, `edge` | `outlineVariant`, `outline` |
| `fg`, `fg2` | `onSurface`, `onSurfaceVariant` |
| `fg3` | `onSurfaceVariant` mixed toward `surface` |
| `sel`, `onSel` | `primary`, `onPrimary` |
| `gold`, `goldInk`, `onGold` | `tertiary`, `tertiary`, `onTertiary` |
| `jasper` | `error` |
| `container`, `containerInk` | `secondaryContainer`, `onSecondaryContainer` |

A role the palette lacks keeps its Lithic value. On Ryoku's colours, and in
Lithic on any source, `container` is `sel` at 0.21 alpha in dark and 0.16 in
light, and `containerInk` is `fg`.

### Contrast and tint

**Contrast high** reads the high ladder and the high signature tables
(`Lithic.qml:551`): the sheets step further apart, and the hairlines and
the inks move further from them. It applies to every source and
every style.

**Tint** low or medium multiplies the neutral dye's chroma by `dye.tint`
(`Lithic.qml:579-581`), so the paper and stones take more of the wallpaper's
hue. It changes no lightness, so it never moves a contrast. It applies only
in the Lithic style on the wallpaper's colours: the Hub's Style page shows
the Tint row only when Colours is Wallpaper
(`ryoku/hub/quickshell/schema/style.js:55-60`) and drops it in the other
styles (`ryoku/hub/quickshell/pages/Style.qml:45-46`).

### What a step and a hairline carry

Tone says which layer a thing is on; a hairline only parts what lies on one layer:

- **A pane or a group** is one step above what it lies on. In Lithic a fine line
  of the ink over its own tone goes round it as well (`paneStroke`, `cardStroke`). The Hub's page pane lies on
  the sidebar's ground (`ryoku/hub/quickshell/Hub.qml`), and a plain `Slab` is
  the style's card (`Slab.qml`). The toned slab of something that needs the
  reader (`Slab { tone: "attention" }`) is set off by its mineral field.
- **Rows** are separated by a `vein` hairline (`SettingRow.qml:122-130`).
- **A change** is seen because it happens: a setting row under the pointer
  lights its cut plane with `fg` at `alpha.hoverPlane`
  (`SettingRow.qml:46, 132-146`), and a tree row with the `Tone.hover` wash
  (§4). Neither adds a line.
- **A field** is `field` in a `vein` hairline, `fg2` with keyboard focus and
  `jasper` when invalid (`FieldSurface.qml`). It stands on its card as every
  other control does.
- **What floats** (a dialog, a popover, a menu) is `stone4` with a `vein`
  hairline over its scrim.

### Layering and interaction states

A tonal step says something about a surface's job, not its distance above
the screen. Sidebar, page and card are three steps, and a window shows all
three: use space and a `vein` hairline to group inside a card, `field` for the library's
control fills, `stone3` for a step off a plane on interaction, and `stone4` for
what opens over it. Do not tint every nested block or stack accent overlays to
simulate elevation.

| State | Treatment |
|---|---|
| Selected or on | `field` / `fg` for the open place, view, tab or chip, `container` / `containerInk` for a picked row or tile; the component's `sel` / `onSel` for a switch or slider. Keep a second cue, such as a check, knob position or the current page heading. |
| Hovered | Use the component's wash on its existing plane. Hover must not look like selection or erase it. |
| Pressed | Deepen the wash or cut briefly. Do not change the control's width, text position in the layout or accessible state just for a press. |
| Keyboard focus | Draw a distinct `fg2` ring or cut stroke that stays visible on a selected or hovered control. Never use the hover wash as its only cue. |
| Disabled or failed | Distinguish a control that cannot act from one that tried and failed. State the reason where it matters; use the mineral with a word for failure. |

Read important text in `fg` or `fg2`, with `fg3` for quiet metadata that still
passes contrast. Compare actual ink against the final, composited surface in
each state, including selection plus focus. The
[contrast floors](#contrast-targets) cover the role pairs, not every custom
wash over them. If a label disappears on hover in one palette, fix its role
or state recipe rather than introducing a second palette. Palette changes
snap; only interaction feedback animates.

### Fixed minerals

`jade` (alive), `lapis` (becoming) and `amber` (needs you) never come from a
palette, so "alive" reads the same on every wallpaper. Their dark and light
values are in `tokens.json` `minerals` (`Lithic.qml:626-631`). `jasper`
(failed) takes the palette's `error` hue at its ladder step. A mineral field
(`Lithic.mineralField(tone)`) is the mineral's hue at the `mineralField`
step with chroma `dye.mineral` (`Lithic.qml:632-636`).

### Derived tones

Compute these from roles; never pick them. Alphas are in `tokens.json`
`alpha`.

| Derived | Recipe | Source |
|---|---|---|
| hover on a filled plaque | `mix(fill, white, alpha.hoverFill)` | `Lithic.qml:242-245` |
| hover on a plane | one step toward `stone3`; on `stone4`, `mix(stone4, fg, alpha.hoverPlane)` | `Lithic.qml:252-257` |
| press on a row | `mix(fill, fg, alpha.pressRow)` | `Lithic.qml:259-262` |
| hover on a field | `mix(field, fg, alpha.hoverPlane)` | `FieldSurface.qml:12` |
| disabled | the whole control at `alpha.disabled` | `Lithic.qml:154` |
| ink on a danger fill | `inkOn(jasper)`: black or white, whichever reads better | `Lithic.qml:227-234` |

## 4. Which role goes where

The Hub reads roles only; its chrome holds no colour value
([design.md](design.md#2-vocabulary) names the parts). The planes come from
`Lithic.planes()` for the style in use, through `Tone`
(`ryoku/hub/quickshell/Singletons/Tone.qml:16-22`):

| Surface | Role | Source |
|---|---|---|
| window, sidebar | `Tone.side` (Lithic: `ground`) | `Hub.qml:905-908`, `components/nav/HubSidebar.qml:23` |
| page pane | `Tone.pane`, `Tone.paneStroke` (Lithic: `stone2`, no stroke) | `Hub.qml:912-924` |
| a page section's slab | `Tone.card` (Lithic: `slab`, no stroke) | `components/SettingsPage.qml:803` |
| registration sheet ornaments | fixed alphas of `fg`, separate for dark and light | `components/sheet/RegSheet.qml:24-44` |
| ink | `fg` for what is read; `detail` type defaults to `fg2`; a row's detail is `fg2`, or `fg3` when the row is unavailable | `Label.qml:7`, `SettingRow.qml:202` |
| the spec strip's counts | `fg3`, a lit fact in the accent | `components/PageHeader.qml:128-135` |
| the tree's hairline, guide, lit guide | `Tone.line`, `Tone.guide`, `Tone.guideLit` | `Tone.qml:23-25` |
| a tree row under the pointer, pressed | `Tone.hover`, `Tone.press` | `Tone.qml:26-27` |
| the open page in the tree | `Tone.select` = the style's `navOn` (Lithic: `field`), ink `navOnInk` | `Tone.qml:31-32` |
| a mark of place | `Tone.accent` = `sel` | `Tone.qml:28` |
| a control that is on (toggle, slider) | `sel` with `onSel` | the Lithic components |
| the chosen segment | `field` with `fg` | `Segmented.qml` |
| a placard | `stone4` in a `vein` hairline, its action in `goldInk` | `Placard.qml` |
| a chosen tile or card in Settings | `Tone.chosen`, `Tone.chosenInk` (Lithic: `container`) | `Tone.qml` |
| actions | plaques by tier, below | `PlaqueRecipe.qml:6-28` |
| a claim: alive, becoming, failed | `jade`, `lapis`, `jasper` | `components/Home.qml:772-777` |
| what needs the reader | `Slab { tone: "attention" }` on the amber field | `components/Home.qml:798-815` |
| an error | `jasper` detail text | `components/SettingsPage.qml:973-980` |
| a dialog, the narrow drawer | `stone4` on `scrim` | `Dialog.qml:43`, `Hub.qml:1024-1035` |

Each tree wash is an alpha of `fg`:

| Wash | Dark | Light | Used for |
|---|---|---|---|
| `Tone.line` | 0.08 | 0.10 | the hairline under the tree |
| `Tone.guide` | 0.16 | 0.20 | the tree's guide, branch ticks and leaders |
| `Tone.guideLit` | 0.36 | 0.42 | the guide of the open page's folder |
| `Tone.hover` | 0.06 | 0.07 | a row under the pointer |
| `Tone.press` | 0.10 | 0.12 | a pressed row |

**The accent marks place and nothing else.** `sel` is the `§ NN` numeral in
the masthead, the numeral, mark and kanji of the open line and folder, the
branch tick of the open leaf, the masthead's scroll marker, the outline node
of the section being read, the tategaki rule, the peek card's glyph, a lit
fact in the spec strip (for example `CHANGED` above zero) and the Updates dot
(`components/sheet/Masthead.qml:57-62, 154`;
`components/nav/NavRow.qml:91, 128, 147, 192, 228-236`;
`components/nav/NavOutline.qml:85`; `components/PageHeader.qml:133-136`).
In the round styles the open line is inked `containerInk` on its wash
instead (`NavRow.qml:128`).

**Gold is the action.** It fills the `gold` plaque, the one consequential
action of a view (Home keeps "one gold on the plate: the first thing that
waits", `components/Home.qml:838-841`). Beyond actions the Hub also uses it
on Home's motto tick lead and carved word (`Home.qml:476, 757-760`), on card
rarity rims and stamps, and on the binder's header glyph and compare winners
(`components/about/Binder.qml:334-344`; `BinderCompare.qml:45-64`).

**Plaques** take their roles from their tier (`PlaqueRecipe.qml:6-28`):

| Tier | Fill | Ink | Hairline | Uses in the Hub |
|---|---|---|---|---|
| `quiet` | none | `fg2` | none | 206: almost every action |
| `line` | none | `goldInk` | `goldInk` | 40: a secondary action |
| `gold` | `gold` | `onGold` | none | 39: the one consequential action |
| `tonal` | `field` | `fg` | none | 18 |
| `dangerLine` | none | `jasper` | `jasper` | 14 |
| `danger` | `jasper` | `inkOn(jasper)` | none | 3: the action of a destructive confirm |
| `on` | `container` | `containerInk` | none | 0 |

Counts are every `kind:` literal in Hub QML, including dialog actions.

On hover a filled tier mixes toward white, a transparent one takes its ink
at `alpha.hoverInk`, and `tonal` mixes toward `fg`.

**Shades** are alphas of a role: the binder `ground` at 0.96 dark and 0.90
light (`Binder.qml:315-322`), the certificate `ground` at 0.97
(`components/badge/Certificate.qml:34-48`), the card viewer black at 0.82
dark and 0.60 light (`CardViewer.qml:31-32`).

**Not themed:** the badge's role inks are fixed art, the same on every
palette (`components/badge/Emblem.qml:21-27`).

## 5. Light and dark

Both modes use the same roles; only the tables differ. Where the Hub draws
something that must read differently on light paper, it says so in the
code:

- Ornament inks carry separate dark and light alphas (`RegSheet.qml`,
  `Folio.qml`, the `Tone` washes).
- Home's carved word is the paper mixed toward `gold` in dark and toward `fg`
  in light, "cut into the stone" (`components/Home.qml:461-476`).
- Home's figure is inked `fg` in dark and `stone4` in light, "never a
  negative" (`Home.qml:524-526`).
- Home's light is `sel` at 0.55 in dark and `fg` at 0.32 in light
  (`Home.qml:496`).

Compare `media/hub-home-dark.png` with `media/hub-home-light.png`: the paper
turns, the Needs you slab is a pale amber field, and the plaques keep the sun.

## 6. The edition colour

On Ryoku's colours, `gold` is the host edition's signal where it has one.
Lithic reads `ID`, then each word of `ID_LIKE`, from `/etc/os-release`.
Fedora, NixOS and Void have an entry in `tokens.json` `edition`; Arch,
CachyOS and other hosts keep the sun. The edition replaces `gold` and
`goldInk`, `onGold` becomes `inkOn(gold)`, and `sel` stays the sun
(`Lithic.qml:566-570`).

## 7. Following changes live

The Hub watches the four files and calls `Lithic.reload()` when one changes
(`ryoku/hub/quickshell/ShellBody.qml:55-78`). A new palette snaps: the roles
are recomputed and every binding takes the new value at once. Do the same in
any QML app ([library/qml/README.md](library/qml/README.md#palette-lifecycle)).
In Go, `palette.Watch` watches the parent directories and calls back only
when the resolved roles change. A browser page cannot read `~/.cache`; the
host must hand the palette in.

## 8. Verifying the hookup

A surface is wired correctly when, on a Ryoku desktop:

1. On Ryoku's colours, changing the wallpaper repaints nothing.
2. On the wallpaper's colours, a new wallpaper changes the paper, panes,
   fields, accent and gold; jade, lapis and amber stay.
3. A named scheme, while following, wins over the wallpaper.
4. Contrast high moves hairlines, steps and inks away from the paper. Tint
   low and medium give the Lithic paper more of the wallpaper's hue; on
   Ryoku's colours and in the round styles it changes nothing.
5. Changing the style changes no colour ([styles.md](styles.md)).
6. A source search finds no colour value outside `tokens.json` and its
   generated files.

`library/parity/check.sh` proves the QML, Go and web resolvers paint the same
roles for every case ([parity guide](library/parity/README.md)).

The [catalog sampler](examples/catalog/) selects a wallpaper hue by area
with a capped chroma weight, then runs the existing web resolver. A tiny
vivid patch should not replace a broad wash; a nearly neutral image gets
the signature fallback. This is a browser study, not the desktop extraction
path. Desktop evaluation also needs the visible crop, cross-stack parity
and a live check that the cursor recolours without resizing.

### Contrast targets

These floors hold for every hue at the capped chroma and every tint, and for
the signature tables; the Go palette tests enforce them around the whole hue
circle (`library/go/palette/palette_test.go:204-243`).

| What | On | WCAG ratio |
|---|---|---|
| `goldInk`, `jasper`, `fg2`, `fg3` | the sheets (`ground`, `stone1`, `stone2`, `slab`) | 4.6:1, 5:1 at high contrast |
| `fg2` | `field` | 4.6:1, 5:1 at high contrast |
| `jade`, `lapis`, `amber` | the paper | 4.6:1 |
| `sel` | every plane | 3:1 |
| `onSel`, `onSel2` | `sel` | 4.5:1 |

The role tests cover these combinations. Check the final composite where
an app places text over a tint or a state wash. For visual information
needed to identify controls and their states, use the WCAG 3:1 non-text
contrast criterion. A divider that marks a region is a grouping cue, so
review it with its surrounding planes and their spacing.
[Text contrast](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)
· [Non-text contrast](https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast.html)
