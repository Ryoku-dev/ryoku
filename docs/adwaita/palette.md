# Palette

libadwaita names its colours by job, as Ryoku does. This page lists the named colours with
their light and dark values, then says which Ryoku role paints each one. **The values are
for reference.** A Ryoku surface in Adwaita paints roles: the colours are the reader's
choice, and the style only says which role each part wears
([styles.md](../lithic/styles.md#style-and-colour)).

Source for the values: `_colors.scss` and `doc/css-variables.md`, libadwaita 1.10.0.

## Surfaces

| Named colour | Light | Dark | What it paints |
|---|---|---|---|
| `window-bg` | `#fafafb` | `#222226` | the window, a flat header bar |
| `view-bg` | `#ffffff` | `#1d1d20` | text areas, lists of content |
| `headerbar-bg` | `#ffffff` | `#2e2e32` | a raised header or tab bar |
| `sidebar-bg` | `#ebebed` | `#2e2e32` | the sidebar |
| `sidebar-backdrop` | `#f2f2f4` | `#28282c` | the sidebar of an unfocused window |
| `secondary-sidebar-bg` | `#f3f3f5` | `#28282c` | the middle pane of three |
| `card-bg` | `#ffffff` | white at 8% | a card, a boxed list |
| `dialog-bg` | `#fafafb` | `#36363a` | a dialog, a bottom sheet |
| `popover-bg` | `#ffffff` | `#36363a` | a popover, a menu |
| `overview-bg` | `#f3f3f5` | `#28282c` | the tab overview |
| `thumbnail-bg` | `#ffffff` | `#39393d` | a tab thumbnail |
| `active-toggle-bg` | `#ffffff` | white at 20% | the chosen toggle in a group |

Text on all of them is `rgb(0 0 6 / 80%)` in light and white in dark. `headerbar-backdrop`
is `window-bg`.

## Lines and shades

| Named colour | Light | Dark | What it paints |
|---|---|---|---|
| border | the text colour at 15% | the text colour at 15% | separators, frames |
| `headerbar-shade` | `rgb(0 0 6 / 12%)` | `rgb(0 0 6 / 36%)` | the line under a raised bar |
| `headerbar-darker-shade` | `rgb(0 0 6 / 12%)` | `rgb(0 0 12 / 90%)` | the same line over content |
| `sidebar-border` | `rgb(0 0 6 / 7%)` | `rgb(0 0 6 / 36%)` | the sidebar's inner edge |
| `sidebar-shade`, `popover-shade` | `rgb(0 0 6 / 7%)` | `rgb(0 0 6 / 25%)` | scroll edges |
| `card-shade` | `rgb(0 0 6 / 7%)` | `rgb(0 0 6 / 36%)` | the line between boxed rows |
| `shade` | `rgb(0 0 6 / 7%)` | `rgb(0 0 6 / 25%)` | scroll edges; twice this strength dims behind a dialog |
| `scrollbar-outline` | white | `rgb(0 0 12 / 95%)` | the outline that keeps a thin thumb visible |

The documentation and the stylesheet disagree on two dark values: it gives
`headerbar-darker-shade` as `rgb(0 0 6 / 90%)` and `scrollbar-outline` as
`rgb(0 0 6 / 50%)`. The stylesheet is what draws, so the table follows it.

Note the direction: in dark, a line between boxed rows is **darker** than the card.
Ryoku's `vein` is lighter than the plane in dark. Ryoku keeps it: one line role for both
modes, and it shows on the page, which is nearly black, as well as on a card.

## Accents

| Accent | Fill | On text, light | On text, dark |
|---|---|---|---|
| blue, the default | `#3584e4` | `#0461be` | `#81d0ff` |
| teal | `#2190a4` | `#007184` | `#7bdff4` |
| green | `#3a944a` | `#15772e` | `#8de698` |
| yellow | `#c88800` | `#905300` | `#ffc057` |
| orange | `#ed5b00` | `#b62200` | `#ff9c5b` |
| red | `#e62d42` | `#c00023` | `#ff888c` |
| pink | `#d56199` | `#a2326c` | `#ffa0d8` |
| purple | `#9141ac` | `#8939a4` | `#fba7ff` |
| slate | `#6f8396` | `#526678` | `#bbd1e5` |

| State | Fill light / dark | Ink on it | On text, light / dark |
|---|---|---|---|
| destructive, error | `#e01b24` / `#c01c28` | white | `#c30000` / `#ff938c` |
| success | `#2ec27e` / `#26a269` | white | `#007c3d` / `#78e9ab` |
| warning | `#e5a50a` / `#cd9309` | black at 80% | `#905400` / `#ffc252` |

Every accent has two forms. The **fill** carries white text. The **standalone** form is
for coloured text and icons on a plain plane; libadwaita makes it from the fill in Oklab
by holding the lightness to at most 0.5 in light and at least 0.85 in dark. Ryoku has the
same pair: `gold` is a fill and `goldInk` is its text form.

## Planes

This is the part to get right first. Adwaita's order in lightness is:

| Mode | Darkest | | | Lightest |
|---|---|---|---|---|
| light | sidebar `#ebebed` | window `#fafafb` | | card, popover `#ffffff` |
| dark | view `#1d1d20` | window `#222226` | sidebar `#2e2e32` | card `#343437`, dialog `#36363a` |

So the **sidebar is darker than the page in light and lighter in dark**, and the **card is
lighter than the page in both**. Ryoku's colours and the wallpaper's both arrive as Material
roles, so one pair of paints does it for both. `style.json` writes them as `dark|light`:

| Plane | Paint | Ryoku, dark | Ryoku, light |
|---|---|---|---|
| sidebar (`side`) | `stone3` | `#211f1d` | `#f3ede8` |
| page (`pane`) | `ground`, `stone1` in light | `#151311` | `#f9f2ee` |
| card, popover, dialog (`card`, `menu`, `dialog`) | `stone4`, `ground` in light | `#2c2a27` | `#fff8f4` |

The card needs the pair because Material's containers get darker as they rise in light:
`stone4` there would put a card below its page, and `ground` is the lightest role there is.
The page then steps down one, to `stone1`, so the card still lifts off it.

Simple check: take the luminance of the three planes and compare it with the first table.

A dark card may also be painted as libadwaita does it, `fg` at 8 percent over its page.
Use that when a card must work on any plane, such as inside a dialog.

## Roles

| Adwaita | Ryoku role | Note |
|---|---|---|
| window, view, flat header bar | the page plane above | Ryoku keeps one page plane; it does not split window and view |
| raised header bar | the sidebar plane in dark, the card plane in light | only over scrolled content that needs it |
| card, popover | the card plane above | |
| dialog | the card plane above | a card inside it has no edge, so paint that card `fg` at 8% |
| window, card and popover text | `fg` | |
| dimmed text, subtitle, placeholder | `fg2` | see [Contrast](#contrast) |
| text at 30 percent (the indicator in an entry row) | `fg3` | |
| button, field, toggle group, key cap fill | `fg` at 10% | times 0.8 in light |
| track of a switch, slider, progress | `fg` at 15% | times 0.8 in light |
| selected sidebar row, flat toggle that is on | `fg` at 10% | not `container` |
| selected row in a content list | `sel` at 25% | |
| accent fill: switch, slider, progress, check, count | `sel`, ink `onSel` | |
| suggested button | `gold`, ink `onGold` | `gold` is `sel` here, see [One accent](#one-accent) |
| accent text, link, expanded arrow | `goldInk` | |
| focus ring | `sel`, full strength | |
| border, separator, row line | `vein` | |
| high contrast outline | `edge` | |
| destructive text and tint, error | `jasper` | see [Red on red](#red-on-red) |
| success | `jade` | |
| warning | `amber` | |
| running, becoming | `lapis` | Adwaita has no colour for this; it shows a spinner |
| dimming behind a dialog | `scrim` | libadwaita's is 14% in light and 50% in dark |
| toast, tooltip | a dark plane in both modes, below | |

Minerals stay fixed, as in every style. Give each a word beside it.

### Toast and tooltip

Both are dark in light **and** dark mode: a toast is `#505053` with white text, a tooltip is
`rgb(0 0 6 / 80%)` with white text and a 1 px border of white at 10 percent.

| | Plane | Ink |
|---|---|---|
| Ryoku, dark mode | `stone4`, `#2c2a27` | `fg`, 11.0:1 |
| Ryoku, light mode | `inverse`, `#32302d` | `inverseInk`, 11.6:1 |

Use `inverse` in light mode only. In dark mode it is the light plane, which is what Material
wants and Adwaita does not.

### The knob

libadwaita's knob is white in light. In dark it is white mixed with a fifth of the view
colour, and turns white when hovered, pressed or on (`_colors.scss`, `_switch.scss`). Its
accents are all mid-toned, so a pale knob always shows. A Matugen primary in dark mode is
pale, and a pale knob vanishes on it.

Ryoku uses `white` throughout, 4.0:1 on the sun. On a pale accent the knob should be `onSel`
once `white` has less than 2:1 against `sel`. `style.json` cannot say that, and the library
draws it white always.

### One accent

Adwaita has one accent for both the suggested button and what is on. Ryoku has two roles, and
in this style they are one colour: `gold` and `sel` both take the primary, from Ryoku's
colours and from the wallpaper. Keep the two names by what they do, so the same code is
right in Lithic, where an edition colours its action apart.

### Red on red

A destructive button is red text on a 15 percent wash of the same red. libadwaita's red
reaches 4.6:1 in light and 5.6:1 in dark on its own window. Ryoku's `jasper` on its own 15
percent wash:

| Colours | on `ground` | on `stone3` | on `stone4` |
|---|---:|---:|---:|
| dark | 4.6 | 4.0 | 3.5 |
| light | 4.4 | 4.0 | 3.8 |
| dark, high | 6.9 | 4.8 | 4.1 |
| light, high | 5.7 | 4.7 | 4.2 |

Mix the ink, not the wash, 20 percent toward `fg`. Every cell then reaches 4.7:1 or more at
rest, except dark on `stone4` at 4.2:1, where the mix needs 30 percent. The deeper hover
wash takes 0.3 to 0.9 off.

## Contrast

Measured as WCAG ratios on the composited colour.

| What | libadwaita | Ryoku, same recipe | Ryoku draws |
|---|---:|---:|---|
| dimmed text at 55%, light | 3.2 on the window | 3.6 to 3.8 | `fg2`, 7.2 to 8.9 |
| dimmed text at 55%, dark | 5.8 on the window | 4.1 to 5.0 | `fg2`, 7.3 to 10.9 |
| focus ring at 50%, light | 2.2 on the window | 1.7 to 1.9 | `sel`, 3.1 to 3.8 |
| focus ring at 50%, dark | 3.4 on the window | 1.7 to 2.0 | `sel`, 3.1 to 4.7 |
| white on the accent | 3.8 on blue | 4.0 on the sun | `onSel`, 5.3 |

The floors are Ryoku's ([contrast targets](../lithic/palette.md#contrast-targets)): 4.5:1
for text and 3:1 for what identifies a control. Ranges run over `ground`, `stone1`, `stone3`,
`stone4` and `field` at standard contrast, on Ryoku's colours.

## Light and dark

| | Light | Dark |
|---|---|---|
| wash strength | stated percent times 0.8 | stated percent |
| sidebar | darker than the page | lighter than the page |
| card | white, held by its shadow | lifted, held by its fill |
| dimming behind a dialog | light | strong |
| knob | nearly white | light grey, white on hover |

The HIG wants apps to follow the system's setting and to test both. Ryoku always follows the
desktop's mode; no app offers its own.

## What to check

1. The three planes have the order in [Planes](#planes), light and dark, on both colour sources.
2. A wash is taken from `fg`, never from a grey in the code.
3. Nothing but a fill uses `sel`; nothing but text uses `goldInk`.
4. No hex value from this page appears in the code.
