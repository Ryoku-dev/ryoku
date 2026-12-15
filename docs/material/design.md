# Material design

What Material 3 is, the words it uses, and the numbers under every part: shape, elevation,
state, type, space and icons. Colour is in [palette.md](palette.md), windows in
[layout.md](layout.md), the parts in [components.md](components.md), movement in
[motion.md](motion.md), and how to build it in [working.md](working.md).

**Site** means m3.material.io, **Compose** the token files in
`androidx/compose/material3`, **material-web** Google's web components. Pages, commits and
dates are in [sources.md](sources.md). Sizes are in dp, which Ryoku draws as logical
pixels.

Ryoku facts were read on 2026-12-13. `docs/material/style.json` holds the numbers the
library draws from and belongs to the library, not to this page.

## 1. Principles

Three ideas separate Material 3 from a rounded version of something else:

1. **Roles, not values.** A part asks for `secondaryContainer`, `corner-medium` or
   `title-large`. The theme decides what that is.
2. **Tone makes depth.** A plane is set apart by the tone of its surface. Shadows and
   lines are the exception.
3. **State is a layer.** Hover, focus, press and drag are one translucent film over the
   part in the colour of its content, not a new colour for each part.

### Baseline and Expressive

**M3 Expressive** (May 2025) is an update to Material 3, not a new version. It adds more
corner steps, emphasized type, physical motion, shape morphing, and 14 new or updated
components. Google reports 46 studies with more than 18,000 people, in which key actions
were found up to four times faster in expressive screens. Its own usability page adds the
limits: emphasise the key action, do not use every tactic at once, and keep familiar
labels.

| Use | For |
|---|---|
| baseline shape, regular type, the standard motion scheme | settings, lists, tables, forms: anything used for long stretches or scanned |
| Expressive components (connected button groups, the wide rail, segmented lists, the new slider) | everywhere; they replace older parts and cost nothing in density |
| Expressive emphasis (large shape, emphasized type, a morph) | the one main action, a selection, a running task, one or two hero moments in a product |

**What Ryoku does:** Ryoku's windows are dense desktop tools. Build them from the current
components, quiet by default, and spend Expressive emphasis on selection, progress and the
one main action of a page. Never on a row, a field or a pane.

Source: site, usability overview and "applying M3 Expressive"; Google's "Building with M3
Expressive" post.

## 2. Vocabulary

| Word | Meaning |
|---|---|
| role | a named colour job, always used with its pair |
| container | the filled shape behind content |
| on-colour | the colour for content on that container |
| surface | a neutral container; the window's planes |
| state layer | the translucent film that shows hover, focus, press or drag |
| target | the area that takes the pointer, often larger than what is drawn |
| pane | one region of a window that holds one kind of content |
| active indicator | the shape behind a selected destination |
| supporting text | the quieter line under a label |
| emphasized | the heavier twin of a type style |

Ryoku's shared parts keep their library names; [components.md](components.md) gives the
Material name of each.

## 3. Shape

### The scale

| Step | Radius | Since |
|---|---|---|
| none | 0 | baseline |
| extra small | 4 | baseline |
| small | 8 | baseline |
| medium | 12 | baseline |
| large | 16 | baseline |
| large increased | 20 | Expressive |
| extra large | 28 | baseline |
| extra large increased | 32 | Expressive |
| extra extra large | 48 | Expressive |
| full | half the shorter side | baseline |

Source: Compose `tokens/ShapeTokens.kt` and the site's corner radius scale, which agree.
material-web v0.192 predates the three Expressive steps. Some parts round one side only: a
bottom sheet its top, a modal drawer its trailing edge, a filled text field its top.

### Which part takes which

| Step | Parts |
|---|---|
| none | app bar, navigation bar, docked rail, docked toolbar, list item (baseline), full-screen dialog |
| extra small | text field (filled: top corners only), baseline menu, plain tooltip, snackbar, Expressive list item at rest |
| small | chip, the inner corners of a connected button group, a pressed small button |
| medium | card, rich tooltip, small FAB, a selected small button, search results |
| large | FAB, modal rail, modal drawer (trailing side), list container, selected Expressive list item, Expressive menu |
| large increased | medium FAB |
| extra large | dialog, pickers, large FAB, docked search view, bottom sheet (top) |
| full | button, icon button, switch, slider, progress, badge, search bar, floating toolbar, the active indicator in a rail or bar |

Source: the component files in Compose `tokens/`. Two corners sit off the scale: a
checkbox is 2 and a primary tab's indicator is 3.

**Full is for parts, never for "anything short".** The older Ryoku profile turned every
shape up to 56 high into a pill, so rows, fields and tooltips became pills with text in
the curve. A list row is at most large, a text field is extra small, a tooltip is extra
small. The site warns against large and full corners on information-dense containers,
because the curve eats content.

### Nested corners

Inner radius = outer radius − padding. A 48 container with 14 of padding holds a 34 child.
Equal radii on both make the gap swell at the corner. If the sum is zero or less, the
child is square, and once the padding is bigger than the outer radius the child can take
any step it likes, because the two corners no longer read as a pair. (The formula is the
site's, under "optical roundness". The last sentence is Ryoku's.)

| Outer | Padding | Inner |
|---|---|---|
| 28 | 8 | 20 (large increased) |
| 28 | 24 | 4 (extra small) |
| 16 | 4 | 12 (medium) |
| 16 | 8 | 8 (small) |
| 12 | 4 | 8 (small) |
| 12 | 12 | 0 |

In a group of touching items, round only the group's outside. The inner corners take a
smaller step: 8 in a connected button group, 4 while pressed, and half the height on the
selected item (Compose `tokens/ConnectedButtonGroupSmallTokens.kt`); extra small between
Expressive list items.

### Changing the scale

The site allows a theme to change a step's value, to point a component at another step,
and to change the corner family from rounded to cut. Ryoku's Material style does none of
these. Cuts belong to [Lithic](../lithic/design.md).

### Shape morph

A morph turns one shape into another to show interaction or progress. A small button goes
from full to small corners when pressed and to medium when selected. The button group and
the loading indicator use it by default.

- Use it for a press, a selection, or a task that is running.
- Do not use it on a container of text, or for decoration.
- A shape carries no meaning: pair it with a label or an icon.
- Timing is in [motion.md](motion.md). The site offers the shapes in Compose and says the
  web has none; on other stacks, animate the corner radius.

The shape library has 35 shapes (Compose `MaterialShapes.kt`):

Circle, Square, Slanted, Arch, Fan, Arrow, SemiCircle, Oval, Pill, Triangle, Diamond,
ClamShell, Pentagon, Gem, Sunny, VerySunny, Cookie4Sided, Cookie6Sided, Cookie7Sided,
Cookie9Sided, Cookie12Sided, Ghostish, Clover4Leaf, Clover8Leaf, Burst, SoftBurst, Boom,
SoftBoom, Flower, Puffy, PuffyDiamond, PixelCircle, PixelTriangle, Bun, Heart.

In a Ryoku window they fit an avatar, an empty state or the loading indicator, and nothing
else.

## 4. Elevation

| Level | Height | At rest |
|---|---|---|
| 0 | 0 | app bar at rest, filled, tonal and outlined buttons, filled and outlined cards, chips, lists, docked rail, sliders, tabs, segmented buttons |
| 1 | 1 | elevated button, card and chip, banner, modal bottom sheet, modal drawer, modal side sheet |
| 2 | 3 | menu, navigation bar, rich tooltip, toolbar, app bar with content under it |
| 3 | 6 | dialog, pickers, search view, FAB, snackbar, floating toolbar |
| 4 | 8 | nothing at rest; hover and drag only |
| 5 | 12 | nothing at rest; hover and drag only |

Source: site, elevation tokens; Compose `tokens/ElevationTokens.kt` and component tokens.
A part that rises on hover rises one level (a FAB, 3 to 4).

### Tone first

A level has no colour and no shadow of its own. The container role does the work:

| Old tint at level | Role now |
|---|---|
| 1 | `surfaceContainerLow` |
| 2 | `surfaceContainer` |
| 3 | `surfaceContainerHigh` |
| 4 and 5 | `surfaceContainerHighest` |

Source: Google's "tone-based surface color" post. The table is for moving old code over.
Roles are not tied to levels: a filled card is `surfaceContainerHighest` at level 0.

### When to draw a shadow

Draw one when a part floats over something it does not control (a menu over a page, a
dragged row, a FAB over a list), or when two planes with the same role overlap. Do not
draw one on a card, pane, row, button or field at rest.

The shadow itself is **not published** as a design token: the site leaves it to each
platform. Ryoku uses material-web's values, the only published CSS ones:

| Level | Key shadow, 30 % | Ambient shadow, 15 % |
|---|---|---|
| 1 | 0 1 2 0 | 0 1 3 1 |
| 2 | 0 1 2 0 | 0 2 6 2 |
| 3 | 0 1 3 0 | 0 4 8 3 |
| 4 | 0 2 3 0 | 0 6 10 4 |
| 5 | 0 4 4 0 | 0 8 12 6 |

Each is x, y, blur, spread, in the `shadow` role. Source: material-web
`elevation/internal/_elevation.scss`.

A modal also lays `scrim` at 32 % over the window (Compose `tokens/ScrimTokens.kt`).

## 5. State

### The layer

| State | Opacity | Colour |
|---|---|---|
| hover | 0.08 | the content's: the icon, or the label if there is no icon |
| focus | 0.10 | the same |
| pressed | 0.10 | the same |
| dragged | 0.16 | the same |

Source: site, state layers; Compose `tokens/StateLayerTokens.kt`. material-web v0.192
still has 0.12 for focus and pressed. Ryoku follows the newer 0.10.

The resting colour never changes; the film goes over it:

```text
shown = container + (content colour - container) * opacity
```

- A filled button hovers with `onPrimary`, not with white. A selected navigation item
  hovers with `onSecondaryContainer`. A text button hovers with `primary` on no fill.
- One film at a time. Pressed wins over hover. Selected is not a film: it changes the
  container role, and the film goes on top.
- The film takes the part's own shape. On a small part such as a checkbox it is a 40
  circle.
- Pressed starts at the pointer as a ripple and fills the part ([motion.md](motion.md)).

### Focus

The film alone is too faint for the keyboard. Draw a ring as well: 3 wide, 2 outside the
part, in `secondary`, following the part's shape (material-web
`_md-comp-focus-ring.scss`). Show it for keyboard focus only.

Compose can draw the ring inside the part instead: a 2 wide stroke on the edge, over a 3
wide stroke of a second colour inset by 1. It is opt-in
(`InsetFocusRingThemeConfiguration` in `Ripple.kt`) and its colours are left to the
caller. Use the inset form where an outer ring would be clipped, such as a row in a
scrolling list.

### Disabled

| What | Opacity | Colour |
|---|---|---|
| label, icon, supporting text | 0.38 | `onSurface` (a button's label: `onSurfaceVariant`) |
| button and icon button container | 0.10 | `onSurface` |
| chip container, switch track, slider's resting track | 0.12 | `onSurface` (an off switch keeps `surfaceContainerHighest`) |
| outline | 0.12 | `onSurface` (an outlined button keeps `outlineVariant`) |
| filled text field container | 0.04 | `onSurface` |

Source: Compose component tokens. Older parts use 0.12 for a container, the Expressive
buttons 0.10. Disabled parts take no film, lose their shadow, and need not meet contrast.

Do not fade the whole part. Lithic's 0.5 on the entire control leaves a half-strength
accent, which still looks like a button. In Material the accent leaves completely.

## 6. Type

### The scale

| Style | Size | Line | Weight | Tracking | Emphasized weight |
|---|---|---|---|---|---|
| display large | 57 | 64 | 400 | −0.25 | 500 |
| display medium | 45 | 52 | 400 | 0 | 500 |
| display small | 36 | 44 | 400 | 0 | 500 |
| headline large | 32 | 40 | 400 | 0 | 500 |
| headline medium | 28 | 36 | 400 | 0 | 500 |
| headline small | 24 | 32 | 400 | 0 | 500 |
| title large | 22 | 28 | 400 | 0 | 500 |
| title medium | 16 | 24 | 500 | 0.15 | 700 |
| title small | 14 | 20 | 500 | 0.1 | 700 |
| body large | 16 | 24 | 400 | 0.5 | 500 |
| body medium | 14 | 20 | 400 | 0.25 | 500 |
| body small | 12 | 16 | 400 | 0.4 | 500 |
| label large | 14 | 20 | 500 | 0.1 | 700 |
| label medium | 12 | 16 | 500 | 0.5 | 700 |
| label small | 11 | 16 | 500 | 0.5 | 700 |

Source: Compose `tokens/TypeScaleTokens.kt`. The emphasized set shares the size, line and
tracking of its twin there. The site speaks of "minor adjustments" besides weight but
publishes no other numbers, so Ryoku changes weight only.

- No component is emphasized by default. Use it for a selected item, an unread one, or the
  main action.
- Text that can be read in paragraphs: 40 to 60 characters a line.
- Numbers that change in place use tabular figures. Geologica has them (`tnum`).
- Never below 11.

| Part | Style |
|---|---|
| button, chip, expanded rail item | label large |
| collapsed rail item, navigation bar item | label medium |
| list label | body large |
| list supporting text | body medium |
| list overline and trailing text | label small |
| tab, drawer headline | title small |
| app bar | title large |
| dialog headline | headline small |
| text field input and label | body large |
| text field supporting text | body small |
| snackbar | body medium |

Source: Compose component tokens.

### Geologica instead of Roboto

Compose names Roboto Flex; the site's scale is set for Roboto. Ryoku ships Geologica in
three static weights, 400, 500 and 700 (`docs/lithic/library/go/fonts/`), which is exactly
what the two sets need. There is no 600: a `DemiBold` request gets another weight.

Geologica sets wider and has a smaller x-height. Measured with fontTools over the same 175
characters of interface text:

| Weight | Geologica, average advance | Roboto | Wider by |
|---|---|---|---|
| 400 | 0.507 em | 0.473 em | 7.4 % |
| 500 | 0.514 em | 0.476 em | 7.9 % |
| 700 | 0.527 em | 0.479 em | 10.2 % |
| x-height (400) | 0.495 em | 0.528 em | |

Material's tracking opens Roboto up at small sizes. Geologica is already open, so the same
numbers make text loose and labels overflow. The site says to keep the sizes and adjust
line height and letter spacing when changing the typeface. Keep Material's sizes, lines
and weights, and take about 0.02 em off the tracking, without going below zero at 16 and
under:

| Style | Material tracking | With Geologica |
|---|---|---|
| display | −0.25, 0, 0 | −1.4, −0.9, −0.7 |
| headline | 0 | −0.6, −0.6, −0.5 |
| title large | 0 | −0.4 |
| title medium, title small, label large, body medium | 0.1 to 0.25 | 0 |
| body large | 0.5 | 0.2 |
| body small | 0.4 | 0.15 |
| label medium | 0.5 | 0.25 |
| label small | 0.5 | 0.3 |

These are Ryoku's values, derived from the measurement; Google publishes none for
Geologica. `style.json` has no tracking key yet, so nothing draws them today.

Geologica covers Latin, Greek and Cyrillic, not Japanese, Chinese, Korean or Arabic. Those
come from the system's fallback font, and the site asks for about 7 % more line height for
them, 30 % for Burmese and Telugu, 100 % for Nastaliq. Let a line grow; never clip to the
table.

### Ryoku's type roles

Roles and their Lithic sizes: `docs/lithic/tokens.json`, `type`.

| Ryoku role | Lithic | Material style | Size / line / weight |
|---|---|---|---|
| `name` | 52 / 56 / 700 | display small | 36 / 44 / 400 |
| `sentence` | 34 / 40 / 700 | headline medium | 28 / 36 / 400 |
| `section` | 21 / 28 / 700 | title large | 22 / 28 / 400 |
| `title` | 15 / 20 / 500 | title medium | 16 / 24 / 500 |
| `row` | 15 / 20 / 500 | body large | 16 / 24 / 400 |
| `proof` | 15 / 21 / 400 | body large | 16 / 24 / 400 |
| `body` | 14 / 20 / 400 | body medium | 14 / 20 / 400 |
| `label` | 13 / 16 / 500 | label large | 14 / 20 / 500 |
| `detail` | 13 / 18 / 400 | body medium | 14 / 20 / 400 |
| `caption` | 12 / 16 / 400 | body small | 12 / 16 / 400 |
| `group` | 12 / 16 / 500 | title small | 14 / 20 / 500 |
| `mono`, `monoSm` | 10 and 9 | label small | 11 / 16 / 400 in Martian Mono |

- Material's hierarchy comes from size and space. Lithic's bold headings must drop to 400;
  that one change does more for the look than any corner. Where a heading needs weight,
  use the emphasized 500.
- `name` goes to display small because display large and medium are for a hero on a wide
  screen. A desktop page title with a sidebar beside it has about 800 to work with.
- `body` is body medium, not body large: in lists and dialogs, body text is supporting
  text, and that is the style their tokens name. `proof`, the reading size, is body large.
- Martian Mono averages 0.7 em a character, so at 11 it is as wide as Geologica at 15. Use
  it for code and keys only; Material has no engraved numerals.

## 7. Space and targets

### The grid

Sizes and spaces sit on 8, with 4 inside small parts.

| Token | dp | Token | dp | Token | dp |
|---|---|---|---|---|---|
| `space0` | 0 | `space150` | 12 | `space450` | 36 |
| `space25` | 2 | `space175` | 14 | `space500` | 40 |
| `space50` | 4 | `space200` | 16 | `space600` | 48 |
| `space75` | 6 | `space250` | 20 | `space700` | 56 |
| `space100` | 8 | `space300` | 24 | `space800` | 64 |
| `space125` | 10 | `space400` | 32 | `space900` | 72 |

Source: site, spacing tokens; Compose `tokens/MeasurementTokens.kt`. Space with padding
and gaps rather than margins, so a part does not carry space it cannot know about.

Ryoku's scale (`tokens.json`, `space`) is Lithic's and is off this grid. In Material use:

| Ryoku step | Lithic | Material |
|---|---|---|
| `s1` | 4 | 4 |
| `s2` | 8 | 8 |
| `s3` | 13 | 12 |
| `s4` | 21 | 24 (16 inside a part) |
| `s5` | 34 | 32 |
| `s6` | 55 | 56 |

### Density

Each density step takes 4 off a part's height, from 0 to −3. Text size stays. Density is
for lists, tables and forms that people opt into. Do not apply it to menus used for one
focused choice, dialogs or snackbars, and not by default if a target would fall under 48.

### Targets

| Case | Target |
|---|---|
| touch, or unknown | at least 48 × 48 |
| pointer and keyboard are the main input | 40 × 40 around a 20 icon |

Source: site, layout density and applying icons pages; Compose
`minimumInteractiveComponentSize`.

The target may be bigger than the drawing: a 32 switch track takes a press over 48. Ryoku
runs on touch screens too, so keep 48 wherever the layout has room and drop to 40 only in
toolbars and dense rows. Never below 40, and never by shrinking the text.

### With a pointer

- Hover shows a film and may reveal a shortcut. It is never the only way to reach an
  action.
- An icon without a label has a tooltip, on hover and on keyboard focus.
- Right click opens a context menu holding only what can be reached some other way.
- The cursor changes: hand on a link, I-beam on text, resize arrow on a pane edge.
- Ctrl and Shift extend a selection. A drag starts at once, with a translucent copy.
- Escape closes the top layer and returns focus to what opened it.
- Menus and dialogs replace bottom sheets. Buttons and fields do not stretch with the
  window.

Source: site, desktop interaction and components pages.

## 8. Icons

Material Symbols is one variable font per style, with four axes:

| Axis | Range | Use |
|---|---|---|
| fill (`FILL`) | 0 to 1 | 0 at rest, 1 when selected |
| weight (`wght`) | 100 to 700 | match the text beside it: 400 with 400; not under 200 at 24 |
| grade (`GRAD`) | −25 to 200 | −25 for a light icon on dark, 0 otherwise |
| optical size (`opsz`) | 20 to 48 | the size it is drawn at: 24 standard, 20 in dense rows |

Source: site, applying icons. An icon set inline with text drops by 11.5 % of the text
size.

### Which style

The site describes Outlined for dense interfaces, Rounded beside curved or heavier type,
and Sharp for brands with straight, rectangular shapes. With Material's round shapes,
**use Rounded**, or Outlined. Sharp beside a pill button is a mismatch, and it is what the
library draws in all four styles today.

| Where | What is there |
|---|---|
| library, QML | `font.icons` is `Material Symbols Sharp` (`docs/lithic/tokens.json`); `Glyph.qml` sets no axes |
| library, Go | vector outlines of the Sharp set at weight 400, 24 (`docs/lithic/library/go/symbols/`) |
| shell | already uses Rounded (`ryoku/shell/quickshell/shell/components/MaterialIcon.qml`) |
| Arch | `ttf-material-symbols-variable` installs Outlined, Rounded and Sharp, all variable |
| Void | the template installs all three (`void/packages/srcpkgs/ttf-material-symbols-variable/`) |
| Fedora | only Rounded (`fedora/system/extras/ryoku-install-extra`) |
| Nix | no reference found under `nix/` or in `flake.nix`; unconfirmed |

So Rounded is already on every machine the packages cover, and no download is needed. Two
things follow: the Go library needs a generated Rounded set, filled and unfilled; and on
Fedora the Sharp font the library asks for is not installed at all.

A selected item fills its icon. That is not decoration: at standard contrast the selected
container is faint in light mode, and the fill is the second cue
([palette.md](palette.md#the-tones)).

## Do and don't

| Do | Don't |
|---|---|
| give each part the step its component names | round everything by its height |
| subtract the padding for a nested corner | repeat the outer radius inside |
| separate planes by tone | outline every card and pane |
| draw a shadow under what floats | put one under a resting card |
| film in the content's colour | lighten a fill toward white |
| set headings in 400 at a larger size | set headings in bold |
| fade a disabled label to 0.38 and grey its container | fade the whole control to half |
| use one hero moment | emphasise three things on one page |
| use Rounded icons, filled when selected | use Sharp icons beside pills |
