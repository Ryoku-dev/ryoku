# Material palette

Material names a colour by its job. A component asks for a **role**, and the scheme
decides which tone of which palette fills it. This page gives every role, what may sit on
what, which plane of a window takes which surface, and how Ryoku's own role names map to
Material's. It ends with Ryoku's own colours as Material roles and how they were computed.

Sources are named beside each table and listed in full in [sources.md](sources.md). Shape,
elevation, state and type are in [design.md](design.md); the role each shared part wears,
with its sizes, is in [components.md](components.md). Ryoku's own roles are in
[../lithic/palette.md](../lithic/palette.md).

Short names used below: **site** is m3.material.io, **Compose** is the token files under
`androidx/compose/material3`, **MCU** is `material-color-utilities`, the code that
computes schemes.

## 1. Tones and palettes

A scheme starts from one source colour and makes six **tonal palettes**: primary,
secondary, tertiary, neutral, neutral variant and error. Each palette keeps one hue and
one chroma, and varies only in **tone**, from 0 (black) to 100 (white). Colours are
measured in HCT (hue, chroma, tone).

Tone decides contrast. Two colours whose tones are far enough apart are legible together,
whatever their hues, so a role is defined by its tone and a wallpaper can change the hue
without breaking a pair. A gap of 40 tones gives at least 3:1; a gap of 50 gives 4.5:1 or
within a hair of it (computed with MCU `typescript/contrast/contrast.ts`; the worst case
is 4.48, tone 50 on white).

## 2. The roles

Tones for the standard contrast level. Source: MCU `color_spec_2021.ts`, checked against
the site's roles page and Compose `tokens/ColorLightTokens.kt` and `ColorDarkTokens.kt`.

### Accents

The same pattern repeats for `primary`, `secondary`, `tertiary` and `error`.

| Role | Light | Dark | Job |
|---|---|---|---|
| `X` | 40 | 80 | a fill, or text and icons on a surface |
| `onX` | 100 | 20 | text and icons on `X` |
| `XContainer` | 90 | 30 | a quieter fill |
| `onXContainer` | 30 | 90 | text and icons on `XContainer` |

| Group | Use it for |
|---|---|
| primary | the main action, the active state, a slider, a progress bar, a selected tab |
| secondary | recessive parts; its container is the selected item in navigation and lists |
| tertiary | a small contrasting accent; never the main action |
| error | a failure, a destructive action, a badge |

**A disagreement.** Compose's static light scheme puts `onXContainer` at tone 10; MCU, the
site and Compose's `expressiveLightColorScheme()` put it at 30. Ryoku follows 30: it is
the newer value and it is what matugen returns.

### Surfaces

| Role | Light | Dark | Job |
|---|---|---|---|
| `surface` (also `background`) | 98 | 6 | the window's body |
| `surfaceDim` | 87 | 6 | the dimmest surface in either mode |
| `surfaceBright` | 98 | 24 | the brightest surface in either mode |
| `surfaceContainerLowest` | 100 | 4 | the least emphasis |
| `surfaceContainerLow` | 96 | 10 | low emphasis |
| `surfaceContainer` | 94 | 12 | the default for a contained area |
| `surfaceContainerHigh` | 92 | 17 | high emphasis |
| `surfaceContainerHighest` | 90 | 22 | the most emphasis |
| `onSurface` | 10 | 90 | text and icons on any surface or container above |
| `onSurfaceVariant` | 30 | 80 | quieter text and icons on the same |
| `inverseSurface` | 20 | 90 | a surface that must stand apart: snackbar, tooltip |
| `inverseOnSurface` | 95 | 20 | text on it |
| `inversePrimary` | 80 | 40 | an action on it |

In the light ladder a container gets **darker** as its emphasis rises. Lithic's light
signature gets lighter as it rises, which is one reason Material does not wear it
([section 7](#7-ryokus-own-colours)).

### Lines and shade

| Role | Light | Dark | Job |
|---|---|---|---|
| `outline` | 50 | 60 | a boundary that must be seen: a text field, an off switch |
| `outlineVariant` | 80 | 30 | a decorative line: a divider, an outlined card or button, a chip |
| `scrim` | 0 | 0 | the shade under a modal, drawn at 32 % |
| `shadow` | 0 | 0 | shadows |

`surfaceVariant` is kept for old code; use `surfaceContainerHighest`. `surfaceTint` is
deprecated: depth is a container role now, not a tint of the primary (site, "tone-based
surface color" post).

### Fixed roles

Same tone in both modes. `XFixed` 90, `XFixedDim` 80, `onXFixed` 10, `onXFixedVariant` 30,
for primary, secondary and tertiary. The site warns against them wherever contrast
matters, because they do not move with the mode. **Ryoku does not use them**: every Ryoku
surface has a light and a dark form, so a container role always fits better.

## 3. Pairing

1. `onX` sits on `X`, and on nothing else. `onPrimaryContainer` on `secondaryContainer` is
   wrong even where it happens to be readable: it breaks at another contrast level.
2. `onSurface` and `onSurfaceVariant` sit on `surface` and on all five containers.
3. `primary`, `secondary`, `tertiary` and `error` may be text or icons on a surface. They
   may not be text on another accent or on its container.
4. `outline` is for a boundary that needs 3:1 to be found. `outlineVariant` has no minimum
   at standard contrast, so nothing may depend on seeing it.
5. `inversePrimary` belongs only on `inverseSurface`.
6. Never reach for a tone. If no role fits, the part is the wrong part.

Source: site, color roles page. The minimums MCU solves for, against the brightest surface
in dark and the dimmest in light:

| Role | Reduced (−1) | Standard (0) | Medium (0.5) | High (1) |
|---|---|---|---|---|
| `onSurface` | 4.5 | 7 | 11 | 21 |
| `onSurfaceVariant` | 3 | 4.5 | 7 | 11 |
| `primary`, `secondary`, `tertiary`, `error` | 3 | 4.5 | 7 | 7 |
| `onPrimary` and the other `onX` | 4.5 | 7 | 11 | 21 |
| `onXContainer` | 3 | 4.5 | 7 | 11 |
| `outline` | 1.5 | 3 | 4.5 | 7 |
| `outlineVariant` and the containers | 1 | 1 | 3 | 4.5 |

Source: MCU `color_spec_2021.ts`, the `ContrastCurve` of each role.

## 4. Contrast levels

Three levels are offered to people: standard, medium (3:1 and up for containers and lines)
and high (7:1 and up for text). High contrast is not a darker copy of the scheme. The
surfaces spread further apart, and the container roles flip from quiet fills to strong
ones.

| Role | Dark 0 / 0.5 / 1 | Light 0 / 0.5 / 1 |
|---|---|---|
| `surfaceContainerLowest` | 4 / 2 / 0 | 100 / 100 / 100 |
| `surfaceContainerLow` | 10 / 11 / 12 | 96 / 96 / 95 |
| `surfaceContainer` | 12 / 16 / 20 | 94 / 92 / 90 |
| `surfaceContainerHigh` | 17 / 21 / 25 | 92 / 88 / 85 |
| `surfaceContainerHighest` | 22 / 26 / 30 | 90 / 84 / 80 |
| `surfaceBright` | 24 / 29 / 34 | 98 / 98 / 98 |
| `surfaceDim` | 6 / 6 / 6 | 87 / 80 / 75 |

Source: MCU `color_spec_2021.ts`.

**Ryoku today.** `theme.contrast` does not reach Material on the wallpaper's colours: the
roles are taken as matugen wrote them, and matugen has its own contrast value, −1 to 1, in
`ryoku/shell/ipc/matugen.go`. High contrast must ask matugen for level 1 in both places.

## 5. Which plane takes which

Site guidance: the body of a window is `surface`, the navigation region is
`surfaceContainer`, and `surfaceContainer` is also the default for a contained area. Keep
a region's role the same at every window size.

| Plane | Role | Source |
|---|---|---|
| window body, the page pane | `surface` | site, color roles |
| rail or sidebar | `surfaceContainer` | site, color roles |
| group of rows, card on the page | `surfaceContainer` | site; Compose's segmented list samples |
| filled card, filled text field, switch track off | `surfaceContainerHighest` | Compose tokens |
| elevated card or button, bottom sheet, modal drawer | `surfaceContainerLow` | Compose tokens |
| app bar at rest | `surface` | Compose tokens |
| app bar with content under it, menu, rich tooltip, toolbar | `surfaceContainer` | Compose tokens |
| dialog, search, pickers | `surfaceContainerHigh` | Compose tokens |
| snackbar, plain tooltip | `inverseSurface` | Compose tokens |

**A disagreement.** Compose gives the docked rail and the standard drawer `surface`, the
same as the body; the site's colour guidance gives the navigation region
`surfaceContainer`. Ryoku follows the site: on a desktop the sidebar stays open beside the
page, so it needs its own edge, and tone is how Material draws one. With Compose's
`surface` on both, only empty space would separate them.

Two planes that touch must not share a role. A menu opening over a `surfaceContainer` card
does, so it keeps its level 2 shadow ([design.md](design.md#4-elevation)).

## 6. Ryoku's roles and Material's

Read on 2026-12-13 in `docs/lithic/library/qml/Lithic/Lithic.qml` (`_materialFrom`,
`planes()`, `paint()`) and `docs/lithic/library/go/palette/` (`material.go`, `planes.go`).
Both fill the roles the same way.

### The map

| Ryoku role | Material role | Verdict |
|---|---|---|
| `ground`, `stone2`, `slab` | `surface` | right |
| `stone1` | `surfaceContainerLow` | right |
| `stone3` | `surfaceContainer` | right |
| `stone4` | `surfaceContainerHigh` | right |
| `field` | `surfaceContainerHighest` | right |
| `vein` | `outlineVariant` | right |
| `edge` | `outline` | right |
| `fg`, `fg2` | `onSurface`, `onSurfaceVariant` | right |
| `fg3` | `onSurfaceVariant` 22 % toward `surface` | not a Material role, see below |
| `sel`, `onSel` | `primary`, `onPrimary` | right |
| `onSel2` | `onPrimary` 20 % toward `primary` | not a Material role, see below |
| `gold`, `onGold` | `primary`, `onPrimary` | right: one accent, so the action wears it too |
| `goldInk` | `primaryInk` where the palette has it, else `primary` | right; `primaryInk` is Ryoku's own role (section 7) |
| `jasper` | `error` | right |
| `container`, `containerInk` | `secondaryContainer`, `onSecondaryContainer` | right |
| `secondary`, `secondaryInk` | `secondary`, `onSecondary` | right |
| `primaryContainer` | `primaryContainer` | right |
| `accentContainer`, `accentContainerInk` | `tertiaryContainer`, `onTertiaryContainer` | right |
| `inverse`, `inverseInk`, `inverseAccent` | `inverseSurface`, `inverseOnSurface`, `inversePrimary` | right |
| `scrim` | black at 0.62 dark, 0.45 light | should be 0.32 in both, as `style.json` says; the libraries still take the strength from `tokens.json` |
| `jade`, `lapis`, `amber` | none | Ryoku's fixed state minerals; keep |

Material has two strengths of ink on a surface, not three. `fg3` and `onSel2` are blends
with no contrast promise, so Material draws both jobs in `fg2` and `onSel`.

### Roles the library lacks

| Missing | Who needs it |
|---|---|
| `onPrimaryContainer` | the ink of a FAB or an avatar |
| `onError`, `errorContainer`, `onErrorContainer` | a destructive button, a badge, an error banner |
| `surfaceContainerLowest`, `surfaceBright`, `surfaceDim` | nested panes in wide windows; optional |

`inkOn(jasper)` now picks black or white for a destructive button. That is legible but it
is not `onError`.

The palette on disk lacks some too. `~/.cache/ryoku/colors.json` carries no
`inversePrimary`, `surfaceDim`, `surfaceBright` or fixed roles, because `matugenRoleKeys`
in `ryoku/shell/ipc/matugen.go` does not list them. matugen does emit them. **Until
`inverse_primary` is added there, the snackbar's action does not get Material's colour
from the wallpaper.**

### Where each part went wrong

"Before" is what each part read for every style before `style.json` existed, kept to show
why a Lithic role is never reused by habit. The QML parts now take `Lithic.paint()`, which
reads the roles [style.json](style.json) names. Check a part against the last column.

| Part | Before | Real Material 3 |
|---|---|---|
| filled button | `gold` | `primary` with `onPrimary` |
| tonal button | `field` with `fg` | `secondaryContainer` with `onSecondaryContainer` |
| outlined button | ink and stroke both `goldInk` | `onSurfaceVariant` label, `outlineVariant` stroke |
| text button | `fg2` | `primary` label |
| destructive button | `jasper` with black or white | `error` with `onError` |
| filled hover | mixed 10 % toward white | `onPrimary` over the fill at 8 % |
| icon button | `fg2` | `onSurfaceVariant`; selected standard `primary` |
| switch, on | `sel` track, `onSel` handle | `primary` track, `onPrimary` handle |
| switch, off | `stone4` track, `vein` line, `fg2` handle | `surfaceContainerHighest` track, `outline` line and handle |
| chip, selected | `sel` with `onSel` | `secondaryContainer` with `onSecondaryContainer`, no line |
| chip, unselected | `fg2` | `onSurfaceVariant` label, `outlineVariant` line |
| rail item, selected | `sel` with `onSel` | `secondaryContainer` with `onSecondaryContainer` |
| list row, selected | a `sel` mark | `secondaryContainer` row with `onSecondaryContainer` text |
| segmented control, selected | `sel` with `onSel` in a `field` trough | see the note below |
| tabs | `fg` mark, `fg` label, `fg3` at rest | `primary` mark and label, `onSurfaceVariant` at rest |
| slider, progress at rest | `field` | `secondaryContainer` |
| slider, progress active | `sel` | `primary` |
| text field, outlined | `field` fill and `edge` line | no fill; `outline` line; `primary` when focused; `error` when invalid |
| text field, filled | not drawn | `surfaceContainerHighest`, a line under it only |
| menu | `stone4` with a `vein` line | `surfaceContainer`, no line, level 2 |
| dialog | `stone4` with a `vein` line | `surfaceContainerHigh`, no line, level 3 |
| modal drawer | `stone4` with a `vein` line | `surfaceContainerLow`, no line, level 1 |
| tooltip | `stone4` with a `vein` line | `inverseSurface` with `inverseOnSurface` |
| snackbar | `sel` with `onSel` | `inverseSurface`, `inverseOnSurface`, action in `inversePrimary` |
| focus ring | `fg2` | `secondary` |
| badge | `amber` | `error` with `onError` |

Source for the last column: Compose `tokens/*Tokens.kt` for each component, and
material-web `_md-comp-focus-ring.scss` for the ring.

**Outlined button.** Compose now labels it `onSurfaceVariant` with an `outlineVariant`
line, as does the site's button spec. material-web v0.192, older, uses `primary` and
`outline`. Ryoku follows the newer pair.

**Segmented control.** The baseline segmented button selects with `secondaryContainer`
inside an `outline` border. Expressive replaces it with the connected button group, whose
selected button is `primary` with `onPrimary` and whose others are `surfaceContainer`.
Ryoku follows the Expressive one, so on a plain page `sel` is right for the selected
segment, but the trough goes and each resting segment gets its own `stone3` fill. Inside a
`stone3` row that fill vanishes: use the tonal pair there
([components.md](components.md#connected-group-segmented)).

**The Hub's sidebar.** `ryoku/hub/quickshell/components/nav/NavRow.qml` fills the selected
row with `Tone.select` (`container`) and inks its label `containerInk`, which is right.
The numeral and the gloss on that row still use `Tone.accent` (`sel`): that is `primary`
on `secondaryContainer`, a pair Material does not have. Both must use `selectInk`.

### The planes

| Plane | Ryoku role | Material role |
|---|---|---|
| `side`, the sidebar | `stone3` | `surfaceContainer` |
| `pane`, the page | `ground` | `surface` |
| `card`, a group of rows | `stone3` | `surfaceContainer` |

The page is the plane everything starts from, and the sidebar and the groups step up from it.
`surface` to `surfaceContainer` is 6 tones in dark; `surfaceContainerLow` would give only 4.

## 7. Ryoku's own colours

Lithic wears the signature table in `docs/lithic/tokens.json`. Material, Adwaita and Fluent
wear [colours.json](colours.json), Ryoku's colours as Material roles. The signature would not
do for them: it was drawn for Lithic, which separates planes with lines. Measured in HCT, dark:

| Roles | Value | Tone |
|---|---|---|
| `ground`, `stone1`, `stone2`, `slab` | `#000000` | 0 |
| `stone3` | `#161514` | 7 |
| `stone4` | `#1b1918` | 9 |
| `field` | `#23211f` | 13 |

Four roles are one black, and the strongest fill stops at tone 13 where Material's is 22.
Take away the lines, as Material does, and the sidebar and the page are one plane and a
card on them is barely there. In light, `ground`, `stone1`, `stone2` and `slab` are all
tone 91 and `stone3`, `field` and `stone4` rise to 94, 96 and 98, so emphasis runs the
wrong way.

So `colours.json` is a second table, computed the way Material computes one. The accent and
the warm neutral stay the same, and only the tones move.

### The method

1. **Neutrals keep Ryoku's hue.** The signature's inks and lines sit at HCT hue 78 to 87.
   Use hue 80. Chroma is 2 for the neutral palette and 5 for the neutral variant: the
   signature's stones measure 0.8 to 1.6 and its inks 4.2 to 4.9. (Tonal Spot would use 6
   and 8, which reads brown beside Ryoku's other styles.)
2. **Surfaces, inks and lines take the 2025 spec's tones**, the ones Android 16 draws its
   own system in: dark surfaces from tone 0 to 18, with the page at 4 (section 8). The
   accents below keep the 2021 spec, which the palettes in step 6 were made for. Contrast
   level 0 for standard, 1 for high.
3. **The accent stays itself.** `#ce5e32` is tone 53, between Material's 40 and 80. Tonal
   Spot would replace it with `#ffb59b` in dark and `#8f4c33` in light, and the sun would
   be gone. The site allows a brand colour to keep its tone and calls it colour fidelity.
   `primary` is the accent whenever it reaches 3:1 on the strongest container; if not, its
   tone moves along the accent's own hue and chroma until it does.
4. **`onPrimary` is black or white**, whichever contrasts more. Tone 20, Material's dark
   value, gives only 3.3:1 on tone 53.
5. **`primaryInk` is a new role**: the accent as text. A 3:1 fill is not readable as a
   label, so this is the accent moved to 4.5:1 on the strongest container. It fills
   `goldInk`. Material needs no such role because its `primary` is always far enough from
   the surface.
6. **Containers, secondary and tertiary come from Tonal Spot**: the accent's hue at chroma
   36 for the primary container and 16 for secondary, and the hue plus 60 degrees at
   chroma 24 for tertiary.
7. **Error is `jasper`**, kept the same way as the accent, with `errorInk` for text. Its
   container uses jasper's hue at chroma 48; Material's own error (hue 25, chroma 84)
   would sit too close to the sun.
8. **High contrast** asks 4.5:1 of the fill and 7:1 of the ink. Material asks 7:1 of
   `primary` outright; at 7:1 the accent would be tone 89, a pale pink, so the ink carries
   that promise.

### The tones

"T" is the HCT tone.

| Role | Dark | Light | Dark, high | Light, high |
|---|---|---|---|---|
| `surfaceDim` | `#100e0c` T4 | `#e0d9d2` T87 | `#100e0c` T4 | `#e0d9d2` T87 |
| `surface` | `#100e0c` T4 | `#fff8f4` T98 | `#100e0c` T4 | `#fff8f4` T98 |
| `surfaceBright` | `#2f2c27` T18 | `#fff8f4` T98 | `#2f2c27` T18 | `#fff8f4` T98 |
| `surfaceContainerLowest` | `#000000` T0 | `#ffffff` T100 | `#000000` T0 | `#ffffff` T100 |
| `surfaceContainerLow` | `#151310` T6 | `#f9f2ed` T96 | `#151310` T6 | `#f9f2ed` T96 |
| `surfaceContainer` | `#1c1916` T9 | `#f4ede6` T94 | `#1c1916` T9 | `#f4ede6` T94 |
| `surfaceContainerHigh` | `#221f1b` T12 | `#eee7e0` T92 | `#221f1b` T12 | `#eee7e0` T92 |
| `surfaceContainerHighest` | `#292521` T15 | `#e9e1da` T90 | `#292521` T15 | `#e9e1da` T90 |
| `onSurface` | `#ece4dd` T91 | `#36322d` T21 | `#ffffff` T100 | `#000000` T0 |
| `onSurfaceVariant` | `#b1aaa3` T70 | `#635e59` T40 | `#ece4dd` T91 | `#27231f` T14 |
| `outline` | `#7a746f` T49 | `#7f7a74` T51 | `#bfb8b1` T75 | `#46423d` T28 |
| `outlineVariant` | `#4c4742` T30 | `#b8b1aa` T73 | `#a9a39c` T67 | `#56514c` T35 |
| `inverseSurface` | `#fff8f4` T98 | `#100e0c` T4 | `#fff8f4` T98 | `#100e0c` T4 |
| `inverseOnSurface` | `#585451` T36 | `#a19c98` T65 | `#000000` T0 | `#ffffff` T100 |
| `primary` | `#ce5e32` T53 | `#ce5e32` T53 | `#df6b3e` T59 | `#aa441a` T42 |
| `onPrimary` | `#000000` T0 | `#000000` T0 | `#000000` T0 | `#ffffff` T100 |
| `primaryInk` | `#df6b3e` T59 | `#aa441a` T42 | `#ff956e` T72 | `#832900` T30 |
| `primaryContainer` | `#72351e` T30 | `#ffdbcf` T90 | `#ffaf93` T78 | `#753820` T31 |
| `onPrimaryContainer` | `#ffdbcf` T90 | `#72351e` T30 | `#1c0400` T3 | `#ffffff` T100 |
| `inversePrimary` | `#8f4c33` T40 | `#ffb59b` T80 | `#73371f` T31 | `#ffb59b` T80 |
| `secondary` | `#e7bdb0` T80 | `#77574c` T40 | `#ffece6` T95 | `#3f261d` T18 |
| `onSecondary` | `#442a21` T20 | `#ffffff` T100 | `#000000` T0 | `#ffffff` T100 |
| `secondaryContainer` | `#5d4036` T30 | `#ffdbcf` T90 | `#e3baac` T79 | `#604238` T31 |
| `onSecondaryContainer` | `#ffdbcf` T90 | `#5d4036` T30 | `#190602` T3 | `#ffffff` T100 |
| `tertiary` | `#d5c68e` T80 | `#695e2f` T40 | `#fff0b9` T95 | `#342c02` T18 |
| `onTertiary` | `#393005` T20 | `#ffffff` T100 | `#000000` T0 | `#ffffff` T100 |
| `tertiaryContainer` | `#50461a` T30 | `#f2e2a7` T90 | `#d1c28a` T78 | `#53491c` T31 |
| `onTertiaryContainer` | `#f2e2a7` T90 | `#50461a` T30 | `#0f0b00` T3 | `#ffffff` T100 |
| `error` | `#eb596c` T58 | `#ba334a` T43 | `#ed5a6d` T58 | `#b73148` T42 |
| `onError` | `#000000` T0 | `#ffffff` T100 | `#000000` T0 | `#ffffff` T100 |
| `errorInk` | `#ed5a6d` T58 | `#b73148` T42 | `#ff919a` T72 | `#900f2e` T31 |
| `errorContainer` | `#7d2935` T30 | `#ffdadb` T90 | `#ffadb2` T79 | `#802c37` T31 |
| `onErrorContainer` | `#ffdadb` T90 | `#7d2935` T30 | `#210004` T3 | `#ffffff` T100 |

| Check, smallest ratio | Dark | Light | Dark, high | Light, high |
|---|---|---|---|---|
| `primary` on `surface` | 4.84 | 3.79 | 5.79 | 5.63 |
| `primary` on `surfaceContainerHighest` | 3.82 | 3.08 | 4.57 | 4.58 |
| `onPrimary` on `primary` | 5.27 | 5.27 | 6.31 | 5.91 |
| `outline` on `surfaceContainerHighest` | 3.30 | 3.29 | 7.75 | 7.71 |
| `secondaryContainer` on `surface` | 2.07 | 1.23 | 10.90 | 8.56 |

Every `onX` on its `X` passes 4.5:1; `onSurface`, `onSurfaceVariant`, `primaryInk` and
`errorInk` pass 4.5:1 on all six surfaces, and 7:1 in high contrast. `surfaceDim` is left
out of the check: Ryoku does not use it as a ground for text. At standard contrast a
selected row barely differs from the page in light, as it does in Material's own baseline,
so a selected item must also fill its icon and raise its weight.

**The dark window is near black, not black.** `surface` is `#100e0c`, tone 4, as Android
16's is, and the containers step up from it by three tones at a time. Pure black leaves no
room below it and makes shadows invisible; a reader who wants a black window has Lithic.
The wallpaper's colours still come from matugen at the 2021 tones (section 8), so following
the wallpaper draws its surfaces two tones lighter than Ryoku's colours do.

### The editions

`docs/lithic/tokens.json` gives each edition its own accent. Run through the same method,
only the roles below change; the rest of the table above stands.

Standard contrast:

| Role | Fedora dark | Fedora light | NixOS dark | NixOS light | Void dark | Void light |
|---|---|---|---|---|---|---|
| `primary` | `#6ea5cf` | `#4e86ae` | `#9299d3` | `#767db5` | `#6daf8c` | `#4c8d6c` |
| `primaryInk` | `#6ea5cf` | `#2e6990` | `#9299d3` | `#596096` | `#6daf8c` | `#2e7051` |
| `primaryContainer` | `#004b70` | `#cae6ff` | `#3b4279` | `#dfe0ff` | `#005235` | `#abf2ca` |
| `onPrimaryContainer` | `#cae6ff` | `#004b70` | `#dfe0ff` | `#3b4279` | `#abf2ca` | `#005235` |
| `inversePrimary` | `#28638a` | `#96ccf8` | `#535a92` | `#bcc3ff` | `#246a4b` | `#8fd5af` |
| `secondary` | `#b7c9d9` | `#50606e` | `#c4c5dd` | `#5b5d72` | `#b4ccbc` | `#4d6356` |
| `onSecondary` | `#22323f` | `#ffffff` | `#2d2f42` | `#ffffff` | `#203529` | `#ffffff` |
| `secondaryContainer` | `#384956` | `#d3e5f6` | `#434559` | `#e0e1f9` | `#364b3f` | `#d0e8d8` |
| `onSecondaryContainer` | `#d3e5f6` | `#384956` | `#e0e1f9` | `#434559` | `#d0e8d8` | `#364b3f` |
| `tertiary` | `#cfc0e8` | `#65587b` | `#e6bad7` | `#77536c` | `#a4cddd` | `#3c6472` |
| `onTertiary` | `#362b4a` | `#ffffff` | `#45263d` | `#ffffff` | `#053542` | `#ffffff` |
| `tertiaryContainer` | `#4d4162` | `#ebdcff` | `#5d3c54` | `#ffd7f0` | `#234c5a` | `#c0e9fa` |
| `onTertiaryContainer` | `#ebdcff` | `#4d4162` | `#ffd7f0` | `#5d3c54` | `#c0e9fa` | `#234c5a` |

High contrast:

| Role | Fedora dark | Fedora light | NixOS dark | NixOS light | Void dark | Void light |
|---|---|---|---|---|---|---|
| `primary` | `#6ea5cf` | `#2e6990` | `#9299d3` | `#596096` | `#6daf8c` | `#2e7051` |
| `primaryInk` | `#80b7e2` | `#004c72` | `#a6ade8` | `#3d4478` | `#7cbf9b` | `#065336` |
| `primaryContainer` | `#92c9f4` | `#034e73` | `#b7befd` | `#3d457b` | `#8bd1ab` | `#025437` |
| `onPrimaryContainer` | `#000d17` | `#ffffff` | `#000435` | `#ffffff` | `#000e06` | `#ffffff` |
| `inversePrimary` | `#004c72` | `#96ccf8` | `#3c447a` | `#bcc3ff` | `#005336` | `#8fd5af` |
| `secondary` | `#e5f1ff` | `#1e2e3b` | `#efeeff` | `#292b3d` | `#ddf6e5` | `#1c3025` |
| `onSecondary` | `#000000` | `#ffffff` | `#000000` | `#ffffff` | `#000000` | `#ffffff` |
| `secondaryContainer` | `#b4c5d5` | `#3b4b59` | `#c0c1d9` | `#46485c` | `#b0c8b8` | `#384e41` |
| `onSecondaryContainer` | `#000d17` | `#ffffff` | `#080a1b` | `#ffffff` | `#000e06` | `#ffffff` |
| `tertiary` | `#f6ecff` | `#312646` | `#ffebf5` | `#402238` | `#dbf4ff` | `#00313e` |
| `onTertiary` | `#000000` | `#ffffff` | `#000000` | `#ffffff` | `#000000` | `#ffffff` |
| `tertiaryContainer` | `#cbbce4` | `#4f4365` | `#e2b6d3` | `#603f56` | `#a0c9d9` | `#264e5c` |
| `onTertiaryContainer` | `#100523` | `#ffffff` | `#1a0316` | `#ffffff` | `#000d13` | `#ffffff` |

Blue, violet and green are lighter than the sun (tones 65 and 66), so in light mode their
fill has to be darkened to keep 3:1. The sun does not.

### Category colours

Android 16 Settings gives each category its own colour: a 40 circle of a pale tone with the
glyph drawn dark on it. The colours are **fixed**. They do not follow the accent or the
wallpaper, so a category is the same colour on every machine. Ryoku takes them as they are, as
the `tonal<Hue>` and `onTonal<Hue>` roles in [colours.json](colours.json), and the library reads
them with `Lithic.tonal(index)`.

| Hue | Glyph, tone 30 | Fill dark, tone 80 | Fill light, tone 90 | Hub category |
|---|---|---|---|---|
| 0 `BlueVariant` | `#004d68` | `#67d4ff` | `#bde9ff` | Connections |
| 1 `Blue` | `#04409f` | `#a1c9ff` | `#d0e4ff` | Apps |
| 2 `Pink` | `#8d0053` | `#ffaee4` | `#ffd8ef` | Desktop |
| 3 `Orange` | `#753403` | `#ffb683` | `#ffdcc3` | Appearance |
| 4 `Yellow` | `#6d3a01` | `#fcbd00` | `#ffe07c` | Devices |
| 5 `Green` | `#00522c` | `#80da88` | `#beefbb` | Windows, Updates |
| 6 `Cyan` | `#004e5d` | `#60d5f3` | `#acedff` | Account, Accounts |
| 7 `Red` | `#8a1a16` | `#ffb3ae` | `#ffdadc` | |
| 8 `Purple` | `#5629a4` | `#d9bafd` | `#eedcfe` | Home |
| 9 `Grey` | `#474747` | `#c7c7c7` | `#e3e3e3` | System |

The glyph reads at least 5.46:1 on the dark fill and 7.18:1 on the light one. High contrast
keeps the same pairs. The category's hue lives in `ryoku/hub/quickshell/registry/registry.js`.

**Two ways to pair a fixed hue.** Android's homepage keeps the pale fill in dark mode too,
so the circles stay the brightest thing on the row. Orion Store pairs a hue as a container
would: pale fill with dark ink in light mode, deep fill (HSL lightness 0.26) with light ink in
dark mode. Both meet 4.5:1. Ryoku follows Android, because a 40 circle is small and the
bright fill is what tells one category from the next at a glance.

Source: AOSP Settings `res/values/colors.xml` and `res/values-night/colors.xml`
([sources.md](sources.md)), the homepage icon colours, which take the Material extended palette.

### The script

This produced every value above. It needs a checkout of `material-color-utilities` beside
it (commit in [sources.md](sources.md)) and runs with `bun ramp.ts [accent]`. It prints
the table, then any pair that fails its minimum.

```ts
// Material roles for Ryoku's own colours: bun ramp.ts [accent] [dark jasper] [light jasper]
import {Hct} from './material-color-utilities/typescript/hct/hct.js';
import {TonalPalette} from './material-color-utilities/typescript/palettes/tonal_palette.js';
import {DynamicScheme} from './material-color-utilities/typescript/dynamiccolor/dynamic_scheme.js';
import {MaterialDynamicColors} from
  './material-color-utilities/typescript/dynamiccolor/material_dynamic_colors.js';
import {Variant} from './material-color-utilities/typescript/dynamiccolor/variant.js';
import {Contrast} from './material-color-utilities/typescript/contrast/contrast.js';
import {argbFromHex, hexFromArgb} from
  './material-color-utilities/typescript/utils/string_utils.js';

const [accent = '#ce5e32', jasperDark = '#eb596c', jasperLight = '#ba334a'] =
  process.argv.slice(2);
const STONE = 80;
const surfaces = ['surface', 'surfaceContainerLowest', 'surfaceContainerLow',
  'surfaceContainer', 'surfaceContainerHigh', 'surfaceContainerHighest'];
const accents = ['Primary', 'Secondary', 'Tertiary', 'Error'];
const low = (name: string) => name[0].toLowerCase() + name.slice(1);
const roles = ['surfaceDim', 'surfaceBright', ...surfaces, 'onSurface', 'onSurfaceVariant',
  'outline', 'outlineVariant', 'inverseSurface', 'inverseOnSurface', 'inversePrimary',
  ...accents.flatMap(a => [low(a), 'on' + a, low(a) + 'Container', 'on' + a + 'Container'])];

const palette = (hue: number, chroma: number) => TonalPalette.fromHueAndChroma(hue, chroma);
const hct = (hex: string) => Hct.fromInt(argbFromHex(hex));
const ratio = (a: string, b: string) => Contrast.ratioOfTones(hct(a).tone, hct(b).tone);
const source = hct(accent);
const colors = new MaterialDynamicColors() as any;

for (const [mode, isDark, level] of [['dark', true, 0], ['light', false, 0],
    ['dark high', true, 1], ['light high', false, 1]] as [string, boolean, number][]) {
  const jasper = isDark ? jasperDark : jasperLight;
  const options = {
    sourceColorHct: source, variant: Variant.TONAL_SPOT, contrastLevel: level, isDark,
    primaryPalette: palette(source.hue, 36),
    secondaryPalette: palette(source.hue, 16),
    tertiaryPalette: palette((source.hue + 60) % 360, 24),
    neutralPalette: palette(STONE, 2),
    neutralVariantPalette: palette(STONE, 5),
    errorPalette: palette(hct(jasper).hue, 48),
  };
  // the accents keep the 2021 spec, which these palettes were made for; the neutral family
  // (surfaces, their inks and lines) takes the 2025 spec's darker, closer tones, as Android 16
  const scheme = new DynamicScheme(options);
  const scheme2025 = new DynamicScheme({...options, specVersion: '2025', platform: 'phone'});
  const neutral = new Set(['surfaceDim', 'surfaceBright', ...surfaces, 'onSurface',
    'onSurfaceVariant', 'outline', 'outlineVariant', 'inverseSurface', 'inverseOnSurface']);
  const out: Record<string, string> = {};
  for (const role of roles)
    out[role] = hexFromArgb(colors[role]().getArgb(neutral.has(role) ? scheme2025 : scheme));

  // the colour itself while it reaches the ratio, else its own hue and chroma at the tone that does
  const strongest = hct(out.surfaceContainerHighest).tone;
  const keep = (hex: string, want: number) => {
    const own = hct(hex);
    if (Contrast.ratioOfTones(own.tone, strongest) >= want) return hex;
    const tone = isDark ? Contrast.lighter(strongest, want) : Contrast.darker(strongest, want);
    return hexFromArgb(Hct.from(own.hue, own.chroma, tone).toInt());
  };
  for (const [role, hex] of [['primary', accent], ['error', jasper]]) {
    out[role] = keep(hex, level ? 4.5 : 3);
    out[role + 'Ink'] = keep(hex, level ? 7 : 4.5);
    out['on' + role[0].toUpperCase() + role.slice(1)] =
      ratio('#000000', out[role]) >= ratio('#ffffff', out[role]) ? '#000000' : '#ffffff';
  }

  console.log(`\n${mode}`);
  for (const [role, hex] of Object.entries(out))
    console.log(role.padEnd(24), hex, 'T' + hct(hex).tone.toFixed(0));
  const text = level ? 7 : 4.5;
  const pairs: [string, string, number][] = surfaces.flatMap(s => [
    ['onSurface', s, text], ['onSurfaceVariant', s, text], ['primaryInk', s, text],
    ['errorInk', s, text], ['primary', s, 3], ['outline', s, 3]] as [string, string, number][]);
  for (const a of accents) pairs.push(['on' + a, low(a), 4.5],
    ['on' + a + 'Container', low(a) + 'Container', 4.5]);
  pairs.push(['inverseOnSurface', 'inverseSurface', 7], ['inversePrimary', 'inverseSurface', 4.5]);
  const bad = pairs.filter(([a, b, want]) => ratio(out[a], out[b]) < want - 0.02);
  console.log(bad.length ? 'FAILS ' + bad.join('; ') : 'all pairs pass');
}

```

## 8. The wallpaper's colours

Dynamic colour takes the source colour from the wallpaper. Ryoku runs matugen with
`scheme-tonal-spot` by default (`ryoku/shell/ipc/matugen.go`), the calm scheme Android
uses by default:

| Palette | Hue | Chroma |
|---|---|---|
| primary | source | 36 |
| secondary | source | 16 |
| tertiary | source + 60 | 24 |
| neutral | source | 6 |
| neutral variant | source | 8 |
| error | 25 | 84 |

Source: MCU `dynamic_scheme.ts`, 2021 spec.

Take these roles as they are. Do not tint, mix or re-tone them: Contrast belongs to
matugen, and Tint applies to Lithic only. When a role is missing, use the nearest listed
role, never a computed colour.

**Two specs.** MCU carries a 2021, a 2025 and a 2026 spec. In 2025 the dark surfaces are
darker and closer (surface 4, containers 0, 6, 9, 12, 15) and their chroma rises with
emphasis; Android 16 draws its system with it. MCU's default is still `2021`, Compose's
static tokens match 2021, and matugen 4.2.0 returns 2021 tones with no way to ask for 2025.
Ryoku's own colours take 2025 for the neutral family since the owner asked for a darker,
less grey window (2026-12-15). The wallpaper's colours come close through matugen itself:
Ryoku passes `--lightness-dark` 0.03 lower than the reader's setting
(`matugenDarkBaseline` in `ryoku/shell/ipc/matugen.go`). In the dark, that maps each tone `t`
to `t × 1.03 − 3`. Surface lands near tone 3, the containers near 6, 8, 14 and 19. The
accents move by under two tones, and every ink keeps at least 7:1 on every surface (measured
on three source colours). Ryoku still computes no colours of its own here.

## Do and don't

| Do | Don't |
|---|---|
| name a role and its `on` pair together | pick a hex, or a tone, for one part |
| separate planes by container role | separate them with a line as well |
| select with `secondaryContainer` in navigation, lists and chips | select with a full `primary` fill there |
| keep `primary` for the one main action and for active values | fill every button with it |
| use `primaryInk` (`goldInk`) for accent text on Ryoku's colours | set the sun as 14 px text |
| check light, dark and high contrast | assume a dark pair holds in light |
