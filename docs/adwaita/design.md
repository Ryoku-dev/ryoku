# Design

What Adwaita is made of, and the words the other pages use. Numbers come from libadwaita
1.10.0. A file name such as `_buttons.scss` means `src/stylesheet/widgets/_buttons.scss`,
and `_common.scss`, `_colors.scss` and `_drawing.scss` are one folder up. "HIG" is the
GNOME Human Interface Guidelines. See [sources.md](sources.md).

## Principles

GNOME names its principles design for people, make it simple, reduce user effort and be
considerate (HIG, `principles.rst`). In a Ryoku window they mean:

- **Do one thing in a view.** Show what is used often and keep the rest one step away.
- **Let content carry the colour.** The frame around it stays grey.
- **Undo beats asking.** The HIG prefers an undoable action to a confirmation, which is also
  Ryoku's rule ([components.md](../lithic/components.md)).
- **Use the pattern the reader knows.** A setting looks like every other setting.
- **Adapt, do not shrink.** A window changes its arrangement at a few widths
  ([layout.md](layout.md#breakpoints)).
- **Never rely on colour alone.** Shape, position or words say the same thing (HIG,
  `ui-styling.rst`).

## Vocabulary

| Word | Meaning | Ryoku part |
|---|---|---|
| window, view | the grey plane; the content plane (text, lists, files) | `Pane` |
| header bar | the bar that holds the title, the window's buttons and its controls | `Header` |
| boxed list | a card that holds a short, fixed list of rows | `Slab` with `SettingRow` |
| action row | one row: title, subtitle, and a control at the end | `SettingRow` |
| preferences group | a heading, a description and one boxed list | `Section` |
| raised, flat | a button with its 10 percent fill; a button without one | `Plaque` tiers |
| suggested, destructive | the one filled button; the red tinted button | `Plaque` `gold`, `danger` |
| opaque, OSD | a button that hides what is behind it; white on black 65 to 70 percent over media | |
| linked | controls joined edge to edge as one shape | `SplitPlaque`, `Stepper` |
| toggle group | one choice of a few, in one track | `Segmented` |
| view switcher | the two to five views of a window | `Tabs` |
| banner | a lasting message across the top of a view | |
| toast | a short message that leaves by itself | `Placard` |
| dialog, bottom sheet | a floating modal card; the same card docked to the bottom when narrow | `Dialog`, `Drawer` |
| clamp | an invisible box that caps the width of content | |
| backdrop | the look of a window that is not focused | |
| dimmed | secondary text | `fg2` |

## Shape

| Radius | Wears it | Source |
|---|---|---|
| 18 | alert dialog | `_message-dialog.scss` |
| 15 | window, dialog, popover, top of a bottom sheet, a free-standing toolbar (`.toolbar.osd`, `corner.toolbar`) | `_common.scss`, `_toolbars.scss` |
| 12 | card, boxed list, alert dialog buttons | `_common.scss` |
| 9 | button, field, menu item, sidebar row, tooltip, toggle group | `_common.scss` |
| 6 | a toggle inside its group, a check box, a key cap | `_toggle-group.scss`, `_checks.scss` |
| half the height | pill and circular buttons, switch, slider, progress, toast, scroll thumb | per widget |
| 0 | a tiled or maximised window, rows inside a list, a linked seam | `_window.scss`, `_lists.scss` |

Inner radius plus padding equals outer radius. A popover is 15 because its menu items are
9 and its margin is 6. A toggle is 6 because its track is 9 with 3 of padding. When you
invent a nested shape, subtract the padding from the outer radius. Never put a pill inside
a card's corner, and never round a list row on its own: only the first and last row carry
the card's 12.

## Elevation

Adwaita layers with small shadows. It does not step the tone for height.

| Surface | Shadow, standard contrast | Source |
|---|---|---|
| window, sidebar, header bar, sidebar row | none inside the window | |
| card, boxed list | `0 0 0 1 / 3%`, `0 1 3 1 / 7%`, `0 2 6 2 / 3%` | `_misc.scss` |
| chosen toggle, toast | `0 1 3 1 / 7%`, `0 2 6 2 / 3%` | `_toggle-group.scss`, `_misc.scss` |
| switch and slider knob | `0 2 4 0 / 20%`; the slider's also has a 1 px ring at 10% | `_switch.scss`, `_scale.scss` |
| popover, menu | `0 0 0 1 / 5%`, `0 1 5 1 / 9%`, `0 2 14 3 / 5%` | `_popovers.scss` |
| dialog | `0 0 0 1 / 5%`, `0 0 5 2 / 10%`, `0 0 14 2 / 3%` | `_dialogs.scss` |
| window, focused | `0 0 0 1 / 5%`, `0 0 5 2 / 10%`, `0 0 14 5 / 15%` | `_window.scss` |
| tooltip | none, a 1 px border of white at 10% | `_tooltip.scss` |

Each entry is x, y, blur, spread and opacity. The card, toggle, toast and knob shadows use
`rgb(0 0 6)`. Popovers and windows use black. A dialog uses `rgb(0 0 6)` with a black ring.
An unfocused window has one softer shadow, `0 0 10 5 / 8%`, and the same ring.

On a black page a shadow cannot be seen. There the card's lighter fill is the whole edge,
which is why a card must be lighter than its page in both modes
([palette.md](palette.md#planes)).

## State

Almost every state is the text colour laid over the plane at some strength. libadwaita
writes it as `color-mix(in srgb, currentColor N%, transparent)`.

| What | Rest | Hover | Pressed | On | On, hover | On, pressed |
|---|---:|---:|---:|---:|---:|---:|
| raised button | 10 | 15 | 30 | 30 | 35 | 40 |
| flat button, toggle in a group | 0 | 7 | 16 | 10 | 13 | 19 |
| sidebar row, tab | 0 | 7 | 16 | 10 | 13 | 19 |
| menu item | 0 | 10 | 19 | | | |
| boxed list row | 0 | 3 | 8 | | | |
| row in a plain list, ink | 0 | 4 | 8 | | | |
| row in a plain list, accent | | | | 25 | 32 | 39 |
| destructive button, red | 15 | 20 | 35 | 35 | 40 | 45 |
| field | 10 | 10 | 10 | | | |
| switch, slider, progress track | 15 | 20 | 25 | accent | accent | accent |

Source: `_colors.scss`, `_buttons.scss`, `_lists.scss`, `_menus.scss`.

A part filled with the accent (suggested button, switch that is on, checked box) keeps its
fill and lays 10 percent of its own ink over it on hover, and black at 20 percent when
pressed.

**In light, the washes are weaker than they read.** The light text colour is black at 80
percent, so a 10 percent wash is 8 percent of black. A stock button on `#fafafb` renders
as `#e6e6e7`, which is 8 percent (measured). Ryoku's `fg` is opaque, so multiply by 0.8 in
light.

### Focus

The ring shows for keyboard focus only (`:focus-visible`).

| Where | Width | Offset | Source |
|---|---:|---:|---|
| most controls, fields, list rows in a sidebar | 2 | -2, inside the edge | `_drawing.scss` |
| boxed list rows | 2 | -1 | `_lists.scss` |
| suggested, opaque, switch | 2 | 1, outside the edge | `_buttons.scss`, `_switch.scss` |
| toggle in a group, slider knob | 2 | 0, on the edge | `_toggle-group.scss`, `_scale.scss` |

The colour is the standalone accent at 50 percent, or 80 percent at high contrast. It
arrives over 200 ms from 4 pixels further out and zero width. Ryoku draws the same ring in
`sel` at full strength; [palette.md](palette.md#contrast) has the measurements.

A field shows its ring while it has focus from any input (`:focus-within`), because the
caret alone is easy to lose.

### Disabled

| What | Opacity | High contrast | Source |
|---|---:|---:|---|
| a raised control, a field, a row | 50% | 40% | `_colors.scss` |
| the content of a flat button | 30% | 30% | `_buttons.scss` |

A disabled control keeps its place and shape. Say why it is disabled when the reason is
not on screen.

### High contrast

High contrast adds lines and deepens text. It does not change the layout.

| Change | Standard | High |
|---|---:|---:|
| border and separator opacity | 15% | 50% |
| dimmed text opacity | 55% | 90% |
| track opacity, rest / hover / pressed | 15 / 20 / 25% | 30 / 40 / 50% |
| focus ring opacity | 50% | 80% |
| outline on buttons, fields, toggle groups, tracks, selected rows | none | 1 px inside, border colour |
| ring on cards, popovers, toasts | 3 to 5% | border colour |

Source: `_colors.scss`, `_common.scss` and each widget's `prefers-contrast: more` block. In
Ryoku this is `theme.contrast: high` ([palette.md](../lithic/palette.md)).

### Backdrop

A window that loses focus turns quieter over 200 ms, ease-out: the header bar and the
sidebar take their backdrop colour, the contents of the header bar drop to 50 percent
opacity, and the window's shadow shrinks (`_header-bar.scss`, `_sidebars.scss`,
`_window.scss`). Content does not change. Buttons, switches and the accent keep their
strength.

## Type

libadwaita sets every size relative to the system font, 11 pt by default in its
documentation. At 96 dpi 11 pt is 14.67 px.

| Style class | Size | Weight | Line | At 11 pt | Used for |
|---|---:|---:|---|---:|---|
| `title-1` | 181% | 800 | not published | 26.6 | an empty page's title |
| `title-2` | 136% | 800 | not published | 19.9 | an alert dialog's heading |
| `title-3` | 136% | 700 | not published | 19.9 | a display heading |
| `title-4` | 118% | 700 | not published | 17.3 | a heading that had to shrink |
| `heading` | 100% | 700 | not published | 14.7 | window titles, group headings, button labels |
| `body` | 100% | 400 | 140% | 14.7 | text to read |
| `caption-heading` | 82% | 700 | not published | 12.0 | a small label's heading |
| `caption` | 82% | 400 | 140% | 12.0 | small text |
| row subtitle | smaller | 400 | not published | 12.2 | the second line of a row |

Source: `_labels.scss`, `_lists.scss`. GTK's `smaller` is one step down, 1 / 1.2.

Only weight and size change between levels. Adwaita uses no second typeface in the
interface, no capitals for style and no italics (HIG, `typography.rst`). A number that
changes in place uses tabular figures (`.numeric`). The monospace face is for code.

Ryoku maps its type roles so:

| Ryoku role | Adwaita style | Size / line | Weight |
|---|---|---|---:|
| `name` | `title-1` | 27 / 34 | 700 |
| `sentence` | `title-2` | 20 / 26 | 700 |
| `section`, `group` | `heading` | 15 / 20 | 700 |
| `title`, `label` | `heading` | 15 / 20 | 700 |
| `row`, `proof` | `body`, one line | 15 / 20 | 400 |
| `body` | `body` | 15 / 21 | 400 |
| `detail`, `caption` | subtitle, `caption` | 12 / 17 | 400 |
| `mono`, `monoSm` | monospace, numeric | 13 / 18, 12 / 17 | 400 |

The lines without a published value are Ryoku's choice. Weight 800 becomes 700 because the
library ships Geologica in 400, 500 and 700 only (`Lithic.qml`, `_faces`). A row's title is
**regular** weight in Adwaita; the group's heading is the bold one.

## Space

Adwaita works in 6 and its halves.

| Step | Used for |
|---:|---|
| 3 | a title to its subtitle, padding in a switch and a toggle group |
| 6 | between controls in a bar or a row, a popover's margin round its menu |
| 9 | a field's side padding, an icon beside a label in a button |
| 12 | a row's side margin, between separate boxed lists, around a page |
| 14 | the text inset of a boxed row: 2 of row padding and 12 of margin |
| 24 | between preferences groups, above and below a preferences page |
| 36 | around an empty page |

Source: `_lists.scss`, `_preferences.scss`, `_header-bar.scss`, `_misc.scss`.

## Icons

Interface icons are symbolic: one colour, 16 px, strokes about 2 px, drawn in the text
colour. Larger uses are 32, 64 and 128 (HIG, `ui-icons.rst`). Ryoku keeps Material Symbols
and draws them at 16 in controls. This style asks for the rounded cut (`look.icons` in
[`style.json`](style.json)) and falls back to the sharp one Lithic uses when the rounded
face is not installed (`Lithic.qml`, `_fontFamily`). An icon inside a field is at 70
percent, 100 on hover (`_entries.scss`).

## What Lithic draws that Adwaita does not

Adwaita has no printed sheet. These ornaments disappear in this style:

| Lithic ornament | In Adwaita |
|---|---|
| registration sheet: dot grid, plus marks, corner crosses | nothing; a plain plane |
| masthead strip, tick ruler, scroll marker | a header bar with the page's title |
| section numerals, `§`, page ordinals, spec strip | the heading's words alone |
| folio, colophon, barcode | nothing; version facts go in a property row or About |
| 45 degree cuts | the radii above |
| triangle notch, tone mark | a round 6 px dot, or a count badge |
| flake, seal | the spinner |
| hatching under charts, dithered plates | a plain tint of the series colour |
| blade ends on progress and tabs | round ends; a washed tab |
| a hairline round every plane | the card's fill and shadow |
| leader lines and branch ticks in the tree | indent, or a nested boxed list |
| a cut that deepens on press | a stronger wash; the shape holds still |
| spaced capitals, tategaki rules | sentence case in the heading style |
| the liquid selection that glides | a cross-fade between two washes |

The kanji gloss goes too, whatever its own switch says: the Hub shows it only in Lithic.

The style file says it with `look.engraved: false`, and the Hub hides its sheet, masthead,
folio and numbering there ([styles.md](../lithic/styles.md#lithics-ornaments-stay-in-lithic)).

## Do and don't

| Do | Don't |
|---|---|
| Group settings in one boxed list with a bold heading above it. | Give each setting its own card. |
| Tint controls with the ink. | Outline them, or fill them with the accent. |
| Leave one filled button, or none. | Fill both Cancel and Save. |
| Let rows touch, with a hairline between. | Put gaps between rows, or round each row. |
| Put the page's title in the header bar. | Repeat it as a large heading in the page. |
| Mark news with a dot or a count. | Use a triangle, a stripe or a coloured row. |
| Cap content at 600 and centre it. | Stretch a switch 1400 px from its label. |
| Offer Undo in a toast. | Stack three notices. |
| Use a pill for the one action of an empty page. | Make every button a pill. |
