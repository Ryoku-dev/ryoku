# Components

Every shared part in Adwaita form. The heading is the Ryoku part; the line under it names
the GNOME widget. Sizes come from the stylesheet and from measuring stock widgets of
libadwaita 1.10.0 and GTK 4.24.2 at scale 1 in Adwaita Sans
([sources.md](sources.md#measurements)).

A wash such as "10%" means the text colour at that strength, times 0.8 in light
([design.md](design.md#state)). A colour in `code` is a Ryoku role
([palette.md](palette.md)). "Not published" means GNOME gives no value; the text then says
what Ryoku does.

Four things hold for every part and are not repeated:

- Keyboard focus draws the 2 px ring ([design.md](design.md#focus)).
- Disabled is 50% opacity, or 30% for the content of a flat control.
- Hover and pressed washes change over 200 ms, ease-out-quad ([motion.md](motion.md)).
- High contrast adds a 1 px inner outline in `edge`.

## Actions

### Button

`Plaque`. GNOME: `GtkButton` with style classes. Source: `_buttons.scss`.

| | Value |
|---|---|
| height | 34 (24 of content, 5 above and below) |
| side padding | 17 with text; 9 with an icon and text; 5 with an icon alone |
| icon, gap | 16, then 4, plus 2 at each side of the label |
| radius | 9 |
| label | `heading`, so 700, one line |
| pill | padding 10 and 32, so 44 tall, radius half the height |
| circular | at least 34 × 34, radius half the height |

| Tier | Ryoku kind | Fill | Ink |
|---|---|---|---|
| raised, the default | `tonal`, `line` | 10 / 15 / 30% | `fg` |
| flat | `quiet` | 0 / 7 / 16% | `fg` |
| suggested | `gold` | `gold`, then 10% of its ink, then black at 20% | `onGold` |
| destructive | `danger`, `dangerLine` | `jasper` at 15 / 20 / 35% | `jasper`, mixed 20% toward `fg` |
| opaque | none | the page mixed 15% toward `fg` | `fg` |
| on, for a toggle button | `on` | 30 / 35 / 40% | `fg` |

Three strengths are rest, hover and pressed.

- **Destructive is tinted.** The HIG says both styles give a button "a strong color", but
  the stylesheet draws red text on a red wash. Ryoku follows the code.
- Adwaita has no outlined button. `line` becomes a raised button, and `dangerLine` and
  `danger` look alike.
- One suggested or destructive button in a view (HIG, `buttons.rst`).
- A label is a verb. It carries an icon or words, not both, outside a header bar.
- Buttons side by side share a width and sit 6 apart, 12 in an alert dialog.
- Use a pill for the single action of an empty page or below a list, not in a row of
  buttons.
- A suggested button's ring sits 1 px **outside** it.
- Role: button. Enter and Space activate it.

There is no small button in GNOME. Where Lithic uses its 32 px plaque, keep 34 and drop to a
flat or icon button.

### Icon button

`IconPlaque`, `IconButton`. GNOME: an image button.

| Where | Size | Fill |
|---|---|---|
| in a bar | 34 × 34, radius 9, icon 16 | flat |
| alone in a page | 34 × 34, radius 9, icon 16 | raised |
| stepping in a row | 30 circle, icon 16 | raised |
| closing a tab, window buttons | 24 circle, icon 16 | flat in a tab, 10% in the window's bar |
| over media | 42 × 42, black at 65%, white icon | |

Every one needs a tooltip and an accessible name. The glyph does not scale or turn on press.

### Split button

`SplitPlaque`. GNOME: `AdwSplitButton`. Source: `_buttons.scss`.

Two buttons in one 34 px shape with radius 9 outside and 0 at the seam. The second half
has 4 px side padding around a 16 px arrow. A separator runs between them, 6 short of the
top and bottom; in the flat form it is at 30% of the ink. Each half has its own wash and
focus. The first half does the usual action; the second opens a menu of close variants.
Give the second half its own name, such as "More save options".

### New button

`NewPlaque`. GNOME has no floating action button. The HIG's home for "add" is the start of
the header bar, the heading of a group, or a pill on an empty page. Draw `NewPlaque` as a
raised 34 px icon button in a bar, or a suggested pill with words on an empty page.

## Fields

### Text field

`TextField`. GNOME: `GtkEntry`; in settings, `AdwEntryRow`. Source: `_entries.scss`,
`_lists.scss`.

| | Plain entry | Entry row |
|---|---|---|
| height | 34 | 54 in a boxed list |
| radius | 9 | the row's |
| side padding | 9 | 12, then 2 of row padding |
| fill | 10%, with no hover change | the card |
| border | **none** | none |
| ring | 2 px inside, while focused | 2 px inside by 1 |
| icons | 16, 6 from the text, at 70%; hover 100%, pressed 80% | edit icon 24 with 5 padding |
| label | above it, or placeholder in `fg2` | inside the row |

- An entry row's title fills the row when it is empty. With text, it shrinks to a subtitle
  on top, over 150 ms. An entry row can show an apply button: a suggested circle.
- Error: the ring, text and tint take `jasper`. The HIG prefers saying what is right to
  marking what is wrong, and words must say what to fix.
- A setting applies on Enter or when focus leaves.
- Progress inside a field is a 2 px line along its lower edge.
- Selected text is the accent at 30% (10% of the ink while unfocused).
- Role: text box, named by its label. Placeholder text is not a label.

`PathField` is an entry with an icon button inside its end. `ChordField` is a raised
button that shows key caps: radius 6, padding 6, at least 20 wide, 10% fill and a 2 px
darker lower edge (`_shortcuts-dialog.scss`).

### Search

`Search`. GNOME: `GtkSearchEntry` in a search bar. An entry with a 16 px magnifier at the
start and a clear button at the end once there is text. Same 34 and radius 9: it is not a
pill. In a search bar it has 6 padding and centres in the header bar. Ctrl+F opens it,
typing starts it where the view supports that, results filter live, Escape closes it (HIG,
`search.rst`). Role: search box.

### Picker

`Picker`. GNOME: `GtkDropDown`; in settings, `AdwComboRow`. Source: `_dropdowns.scss`,
`_menus.scss`.

| | Value |
|---|---|
| closed | a raised button, 34 tall, radius 9, label then a 16 px down arrow, 6 apart |
| in a row | no button shape; the value and arrow at the row's end |
| list | a popover at least 120 wide, at most 400 of content tall |
| option | 36 tall measured, radius 9, padding 12 |
| chosen option | a check mark at its end |

The list opens under the control without animation. Arrow keys move, Enter chooses, Escape
closes. Use it for three options or more; for two or three short ones use a toggle group.
Role: combo box.

### Stepper

`Stepper`. GNOME: `GtkSpinButton`; in settings, `AdwSpinRow`. Source: `_spin-button.scss`,
`_lists.scss`.

| | Plain | In a row |
|---|---|---|
| height | 34, one shape, radius 9 | the row's 54 |
| number | tabular, 6 padding, at least 28 wide | tabular, beside the buttons |
| buttons | 33 wide, flat, a 1 px line at 10% before each | two 30 px raised circles, 6 apart with 2 of margin |
| order | number, minus, plus | number, minus, plus |

Holding a button repeats after 500 ms, then every 50 ms (`gtkspinbutton.c`). The number is
also a text field. Up and Down change it. At a limit, that button is disabled. Align
numbers to the right (HIG, `spin-buttons.rst`). Role: spin button.

### Slider

`Slider`. GNOME: `GtkScale`. Source: `_scale.scss`.

| | Value |
|---|---|
| height | 34 with its 12 padding |
| groove | **4** thick, round, 15% |
| filled part | `sel`, from the start to the knob |
| knob | 20 circle, a 1 px ring at 10% and a soft shadow |
| marks | 1 × 6, 6 from the groove, dimmed |
| value label | dimmed, tabular, 9 from the groove |
| fine adjustment | the groove grows 3 on each side, to 10 |

- The stylesheet gives the groove a size of 10, which the knob's negative margin cancels. A
  stock slider paints 4 px (measured).
- Hover moves the groove to 20% and whitens the knob. The knob does not grow.
- The ring is on the knob, not round the whole control.
- With marks on one side only, the knob becomes a drop that points at them.
- The value follows the pointer with no lag. A long press starts fine adjustment.
- Put words at both ends when the numbers mean nothing. Show the value only when it helps
  (HIG, `sliders.rst`). Role: slider, with minimum, maximum and value.

## Choosing

### Switch

`Toggle`. GNOME: `GtkSwitch`; in settings, `AdwSwitchRow`. Source: `_switch.scss`,
`gtkswitch.c`.

| | Value |
|---|---|
| size | 46 × 26 |
| knob | 20 circle, 3 from the edge, travels 20 |
| off | track 15 / 20 / 25% |
| on | `sel`, then 10% of its ink on hover, black at 20% pressed |
| knob colour | [palette.md](palette.md#the-knob) |
| travel | 100 ms, ease-out-cubic |

The knob keeps its size when pressed or on. There is no outline when off. GTK can show I
and O marks in the track when the reader asks for status shapes; Ryoku shows them at high
contrast. A switch acts at once and needs no Save. Prefer it to a check box for an on or
off setting (HIG, `switches.rst`). Role: switch. Space and Enter flip it, and it can be
dragged.

### Check and radio

20 × 20 with radius 6, or round for a radio. Off is a 2 px inner line at 15%; on is `sel`
with a 14 px mark in `onSel`. With a label it has 4 padding and 4 between. Source:
`_checks.scss`. Use a check for choosing several things from a list, and a radio for one
of a few that must all be read.

### Segmented

`Segmented`. GNOME: `AdwToggleGroup`, `AdwInlineViewSwitcher`. Source: `_toggle-group.scss`.

| | Value |
|---|---|
| track | 34 tall, 10%, radius 9, padding 3 |
| segment | 28 tall, radius 6, label 700, 8 side padding, at least 34 wide with an icon |
| between segments | a 1 px line with 1 px at each side, hidden beside the chosen one |
| chosen | a raised plate: the card plane in light, 20% in dark, with a small shadow |
| others | no fill, 7% hover, 16% pressed |
| round form | radius 17, segments 14, 12 side padding |
| flat form | no track; the chosen one is a 10% wash |

The plate does **not** slide. The old one fades out while the new one fades in, 200 ms. The
chosen segment is not the accent. Role: radio group; arrows move between segments.

### Tabs

`Tabs`. GNOME has two widgets, and Ryoku's part is nearly always the first.

| | View switcher | Tab bar |
|---|---|---|
| for | the fixed views of a window | documents the reader opens |
| item | 34 tall, radius 9, at least 120 wide (100 narrow), 3 apart | 34 tall, radius 9, 118 or wider |
| content | icon and bold label side by side; narrow puts the label under the icon | title, then a 24 px close circle |
| chosen | a 10% wash | a 10% wash |
| bar | in the header bar; 47 tall at the bottom when narrow | 47 tall under the header bar |

Source: `_view-switcher.scss`, `_tab-view.scss`. There is **no underline** in either. The
selected wash cross-fades; nothing glides. The role is tab list with tabs. In a tab bar,
Alt+1 to Alt+9 choose a tab and Ctrl+Page Up and Ctrl+Page Down move (`adw-tab-view.c`).

### Filters

`Filters`. GNOME has no chip: not published. Ryoku draws each filter as a toggle from the
flat, round toggle group: 34 tall, radius 17, 15 side padding, no outline, a 10% wash when
on, 6 apart, and they wrap. A filter that is on carries a check mark, because the wash
alone is faint. Role: toggle button.

### Colour swatch

`ColorSwatch`, `ColorField`. GNOME: `GtkColorDialogButton`. A raised button with 5 padding
around the colour, which has radius 4.5. In a grid, swatches touch, and only the group's
outer corners are 9. The ring is 4 px wide and 2 inside; the chosen colour has a check
mark (`_color-chooser.scss`). At high contrast each has a 1 px line at 50%. Name each
colour in words.

## Lists and cards

### Setting row

`SettingRow`. GNOME: `AdwActionRow` and its children. Source: `_lists.scss`.

| | Value |
|---|---|
| height | 54, plus a 1 px line unless it is the last |
| content | at least 50, inside 2 of row padding |
| text inset | 14 at each side |
| title | `body` weight 400, one line or wrapped |
| subtitle | one step smaller, `fg2`, 3 below the title |
| text block | 6 above and below |
| between parts | 6; a leading icon has 6 more |
| line | 1 px `vein`, edge to edge |
| corners | square; the first and last take the card's 12 |
| hover, pressed | 3%, 8%, only when the row does something |

A one-line and a two-line row are the same height. The row grows only when text wraps. Use a
minimum, never a fixed height.

| Row | What it adds |
|---|---|
| switch | the switch at the end; the whole row flips it |
| combo | the value and a down arrow; the row opens the list |
| spin | the number and two 30 px circles |
| entry | a title that shrinks as you type |
| expander | an arrow that turns 180° and takes the accent; its rows sit on a darker tint |
| property | a small dimmed name above the value |
| button row | 44 tall, centred bold label, 6 from an icon; suggested fills the row, destructive is red text |
| navigation | a forward arrow at the end |

The row and its control are one target and one Tab stop. A screen reader gets the
control's role with the row's title as its name and the subtitle as its description. The
row's ring is 1 inside the card's edge.

The HIG says the control takes focus and the row does not (`boxed-lists.rst`). libadwaita
does the reverse for a switch row and a combo row: the row is the Tab stop and has the
switch's role (`adw-switch-row.c`, and checked by tabbing through stock rows). Ryoku
follows the code. In a spin row the number takes focus. When a row holds two controls,
each one is its own stop.

### Row list

`RowList`, `Tablet`. GNOME: a list box or list view. Rows 8 above and below and 12 at the
sides, at least 32 of content, 12 between parts (`.rich-list`). A chosen row is the accent
at 25%, 32% on hover, 39% pressed, and its text keeps `fg`. A list that navigates uses the
sidebar row instead. List headings have 18 above and 6 below, in `heading`.

### Card

`Slab`. GNOME: `.card`, `.boxed-list`. Source: `_misc.scss`, `_lists.scss`.

Radius 12, the card plane, no border, the three-layer card shadow. A boxed list gives the
card no padding. A card that is one button lights at 3% on hover and 8% pressed. A card
with free content has no published padding; Ryoku uses 12. Cards do not nest: put the
inner group on the page, or use an expander row. A card that needs the reader is not
tinted; use a banner above it, or an icon in `amber` with words.

### Section

`Section`, `GroupHeader`. GNOME: `AdwPreferencesGroup`. A bold heading at body size, a
dimmed description 6 below, the card 12 below that, 24 to the next group. No rule, number
or capital. One control may sit at the heading's end. The heading names the card for a
screen reader.

### Disclosure

`Disclosure`. GNOME: `AdwExpanderRow`. Source: `_lists.scss`, `gtkrevealer.c`. The header
is a normal row with a dimmed arrow 3 from its end. Opening turns the arrow 180° over 200
ms and paints it `goldInk`; its rows reveal over 250 ms, on half the card's line colour.
The rest of the list moves down; nothing overlaps. The header announces expanded or
collapsed. A switch in the header can turn the whole group on.

## Panes and navigation

### Pane

`Pane`. A plain plane, radius 0 inside a window. Panes meet at a 1 px line on the sidebar's
inner edge. They do not float and have no gap between them.

### Header

`Header`. GNOME: `AdwHeaderBar`. 47 tall, flat, title centred and bold with a smaller dimmed
subtitle. Sizes and arrangement are in [layout.md](layout.md#header-bar). A resource's large
heading from Lithic has no equal; put the name in the bar and the facts in property rows.

### Sidebar row

The Hub's `NavRow`. GNOME: `AdwSidebar`. Source: `_sidebars.scss`.

| | Value |
|---|---|
| height | 42 (36 of content, 3 above and below) |
| side padding | 14 |
| radius, margin | 9, 6 from the pane's sides, 2 apart |
| icon, gap | 16, 12 |
| label | 400; it does not turn bold when chosen |
| hover, pressed | 7%, 16% |
| chosen | **10% of the ink**, 13% on hover, 19% pressed |
| count | a small round badge at the end |

Not the accent, no bar, no marker and no guide lines. GNOME's sidebar is one level deep.
Ryoku's tree indents its second level by 28, so the child's text starts where its parent's
does. High contrast outlines the chosen and the hovered row.

### Rail

`Rail`. GNOME has no icon rail: not published. Between wide and narrow, GNOME goes from a
full sidebar straight to one pane, or to a switcher at the bottom. When a Ryoku shape
needs a rail, use the narrow view switcher turned on its side: a 16 px icon over a small
bold label, 6 of padding, radius 9, a 10% wash when chosen. At the bottom it is the view
switcher bar: 47 tall, items sharing the width.

### Drawer

`Drawer`. GNOME: `AdwOverlaySplitView` collapsed, or `AdwBottomSheet`.

| | Side drawer | Bottom sheet |
|---|---|---|
| size | 180 to 280 wide, full height | full width, as tall as its content, 360 at least |
| plane | the **page** plane, not the sidebar's | the dialog plane |
| radius | 0 | 15 at the top |
| behind it | dimmed; a click closes it | dimmed; a click closes it |
| edge | a soft shade, 56 wide | the dialog's shadow and a 54 × 6 handle at 25% |
| motion | spring 1, 0.5, 500 | spring 0.8, 1, 400 |

Both follow a swipe and settle with the speed the finger had. Escape closes them. Focus
moves in and returns to the opener.

## Over the page

### Menu

`Menu`. GNOME: `GtkPopoverMenu`. Source: `_menus.scss`.

| | Value |
|---|---|
| panel | radius 15, 6 of margin, at least 120 wide, popover shadow |
| item | 32 tall, at least 40 wide, radius 9, 12 at the sides |
| hover, pressed | 10%, 19%, with no fade |
| check or radio mark | 14, before the label |
| shortcut | dimmed, at least 12 from the label |
| divider | 1 px, 6 above and below |
| heading | bold, 32 at the sides |
| submenu arrow | 16 at 30% |

Three to twelve items, grouped by dividers (HIG, `menus.rst`). A submenu slides in place
of the menu rather than opening beside it, and a submenu has none of its own. The same
menu opens with the Menu key or Shift+F10. An action that cannot run now is disabled, not
removed. GNOME menus rarely carry icons; leave the icon out unless it is the content.
Ryoku keeps its maximum width of 360, as none is published.

### Popover

`Popover`. GNOME: `GtkPopover`. Source: `_popovers.scss`, `gtkpopover.c`. Radius 15, 8 of
padding, the popover shadow, and an arrow 24 wide and 12 tall that points at its control.
It appears at once. It takes less than a third of the window and has no Close button;
Escape or a click outside closes it (HIG, `popovers.rst`). It holds one small task, never
another popover.

### Tooltip

`Tooltip`. GNOME: `GtkTooltip`. Source: `_tooltip.scss`, `gtktooltip.c`.

Dark in both modes ([palette.md](palette.md#toast-and-tooltip)), radius 9, padding 6 and
10, a 1 px light line, no shadow, 50 characters to a line. It waits 500 ms. While one is
showing, the next control's comes after 60 ms; that ends 500 ms after the last. It does
not fade. Touch shows none, so it never holds the only copy of something. Give one to
every icon button. Keyboard focus shows it too.

### Dialog

`Dialog`. GNOME: `AdwDialog`. Source: `adw-floating-sheet.c`, `_dialogs.scss`.

| | Value |
|---|---|
| radius | 15 |
| plane | the card plane in dark, the page plane in light |
| size | its content's, inside margins of 30 and 20 ([layout.md](layout.md#dialogs-and-sheets)) |
| frame | its own flat header bar with the title and a close button |
| dimming | `scrim` |
| opens | scales from 0.8 and fades in, spring 0.62, 1, 500 |
| closes | the same spring, stopped at its first arrival |
| narrow | a bottom sheet at 450 wide or 360 tall |

It is centred. Adwaita has no dialog that grows out of its button, so Lithic's anchored
morph does not run. Focus goes to the first control and is kept inside. Escape closes it,
unless closing would lose work; then the app asks first.

### Alert dialog

`Confirm`. GNOME: `AdwAlertDialog`. Source: `_message-dialog.scss`, `adw-alert-dialog.c`.

| | Value |
|---|---|
| radius | 18 |
| width | 300 preferred and least, 372 at most, 600 at most in the wide form |
| heading | `title-2`, centred, 32 from the top; `title-4` if it does not fit |
| body | `body`, centred, 10 below |
| sides | 24 |
| buttons | 44 tall, radius 12, equal widths, 12 apart, 24 from the edges |
| too wide | they stack, the first at the bottom |

No icon and no header bar. Cancel is first and closes on Escape. The destructive verb is the
tinted red button, and Enter does not trigger it (HIG, `dialogs.rst`). Role: alert dialog.

### Placard

`Placard`. GNOME: `AdwToast`. Source: `_misc.scss`, `adw-toast-overlay.c`.

| | Value |
|---|---|
| shape | a pill, 46 tall with buttons |
| plane | dark in both modes ([palette.md](palette.md#toast-and-tooltip)) |
| place | bottom centre, 24 up, 12 from the sides |
| padding | 6, and 12 at the start; the title has 6 more on each side |
| title | `heading`, one line, cut with an ellipsis |
| width | its content's; 450 when it has a button and there is room |
| buttons | at most one, 34 tall, then a flat circle to close |
| life | 5 s; it waits while hovered, pressed or focused |

**One at a time.** A new one waits its turn, or replaces the last if it is urgent. Ryoku
stacks up to three in Lithic; in Adwaita it shows one. There is no life bar and no icon. A
screen reader reads it without moving focus. Role: alert.

### Banner

GNOME: `AdwBanner`; Ryoku has no shared part yet. Full width under the header bar, at
least 46 tall, the page mixed 30% toward a neutral grey (`#7d7d83` in libadwaita; use
`fg3`), a centred `heading` of up to three lines, one button, 6 of padding. It reveals
over 250 ms. For a state that lasts, such as being offline.

## Progress and waiting

### Progress

`BladeProgress`, `BladeMeter`. GNOME: `GtkProgressBar`, `GtkLevelBar`. Source:
`_progress-bar.scss`, `_level-bar.scss`.

| | Value |
|---|---|
| bar | 8 tall, at least 150 wide, round, `sel` on 15% |
| under a header bar | 2 tall, square, no track |
| text | one step smaller, dimmed, tabular, above the bar |
| meter | 8 tall; low is `amber`, high `sel`, full `jade`; steps are 2 apart |

A progress bar says what it is doing and, if known, how much is left. When the amount is
not known GTK moves a block back and forth, stepped by the app. The HIG advises against
that, so use the spinner instead. The bar does not animate between values by itself; Ryoku
eases each change over 200 ms.

### Working

`Working`. GNOME: `AdwSpinner`. Source: `adw-spinner-paintable.c`.

A ring at 15% with a round-ended arc running on it, drawn in the text colour. 16 px in a
control, 32 in a page, 64 on an empty page; it never grows past 64. One turn takes 1200
ms. The line is an eighth of the radius, scaled with the icon weight, so about 2 px at 16.
[motion.md](motion.md#the-spinner) has the arc. Show it after about 3 seconds, with words
when the wait is long (HIG, `spinners.rst`). It carries the text of what is running for a
screen reader.

### Skeleton

`Skeleton`. GNOME has none: not published, and its apps show a spinner. Ryoku draws plain
bars at 10% with radius 6, still, inside the real card. No shimmer.

### Empty

`Empty`. GNOME: `AdwStatusPage`. Source: `_misc.scss`.

| | Page | Compact |
|---|---|---|
| icon | 128, dimmed | 96, dimmed |
| title | `title-1`, centred | `title-2` |
| text | `body`, centred, 12 below | the same |
| icon to text, text to button | 36 | 24 |
| margin | 36 and 12 | 24 and 12 |

No frame round the icon. The button is a pill, and may be the suggested one. The width is
clamped. Say what would be here and how to add it.

## Marks

### Scroll thumb

`ScrollRail`. GNOME: an overlay scrollbar. Source: `_scrolling.scss`, `gtkscrolledwindow.c`.

3 wide at 20%, 4 from the edge, at least 40 long, with a faint 1 px outline. Near the
pointer it becomes 8 wide on a 10% track, over 200 ms; hover is 40% and dragging is 60%.
It fades out over 1000 ms after 2000 ms without use. It lies over the content and takes no
room. A soft line marks content cut off at the top or bottom edge.

### Focus ring

`FocusRing`. 2 px, inside or outside as [design.md](design.md#focus) lists, following the
control's corners: a ring 2 inside a 9 corner has radius 9 at its outer edge.

### Badge

`Notch`, `ToneMark`. GNOME: `AdwIndicatorBin`. A dot is 6 px and round, on the icon's
upper end corner, with 2 px cut out round it. A count is a pill 13 tall in a tiny bold
figure. Plain news is the ink at 40%; what needs the reader is `sel`. In a sidebar the
count sits at the row's end. Say the count in the control's accessible name. The triangle
is never drawn in this style.

## Values for the style file

[`style.json`](style.json) is what the library draws; this page is what GNOME draws. Read on
2026-12-13, the file follows this page except in the two tables below. A value outside them
that differs is a mistake in one of the two.

### Different on purpose

| Key | GNOME | File | Why |
|---|---|---|---|
| `paint.focus` | accent at 50% | `sel` | 50% is under 3:1 on Ryoku's planes ([palette.md](palette.md#contrast)) |
| `size.focusRingGap` | -2 on most controls | 1 | one gap for every part, and outside it shows on any fill |
| `paint.fieldLabel`, `paint.tabInk` | the ink, at 55% or 100% | `fg2` | 55% is under 4.5:1 |
| `paint.rowLine` | a line darker than the card in dark | `vein` | one line role for both modes ([palette.md](palette.md#lines-and-shades)) |
| `paint.chip`, `paint.chipOn` | no such part | `fg@0.1`, `fg@0.2` | a chip is drawn as a pill toggle |
| `corner.fab` | 999, `.circular` | 9 | the new button stands in a bar, as a raised icon button |
| `corner.drawer` | 0 at the side, 15 on a bottom sheet | 15 | one key for both |
| `paint.snackbar`, `paint.tooltip` | their own dark grey in both modes | `stone4`, `inverse` in light | Ryoku's nearest dark planes |
| `size.settingsRowGap` | 0 and a line | 1 | the gap is where the line lies |
| `size.popoverAnchorGap` | 12, an arrow | 6 | Ryoku's popovers have no arrow |
| `size.plaqueHeightSmall`, `size.iconPlaqueSmall` | 34 | 30 | a small button must be smaller; 30 is the round button in a row |

### Not followed yet

| Key | GNOME | File |
|---|---|---|
| washes in light | 0.8 of their strength | full strength; a `dark\|light` paint can say it |
| `paint.segmentOn` in light | white, the lightest plane | `stone4`, the darkest of the planes |
| `alpha.scrimDark`, `alpha.scrimLight` | 0.50, 0.14 | 0.4, 0.2, and the library still takes the strength in `tokens.json` |
| `paint.switchOnKnob` on a pale accent | never happens | `white`; `onSel` would show |
| `shadow.menu`, `shadow.dialog`, `shadow.snackbar` | several layers; nearest single one `[1, 5, 0.09]`, `[0, 5, 0.1]`, `[1, 3, 0.07]` | `[2, 10, 0.2]`, `[2, 14, 0.25]`, `[1, 5, 0.2]` |
| `paint.tooltipStroke` | the ink at 10% | `none` |
| `size.rowPadding` | 6 | 8 |
| `size.segmentGap` | 3 | 0 |
| `size.sliderHeight` | 34 | 32 |
| `size.filterHeight`, `size.filterInset` | 34, 15 | 30, 12 |
| `size.plaqueInsetSmall`, `size.pickerInset` | 9, 10 | 12, 12 |
| `size.searchLeading` | 31 | 36 |
| `size.menuWidthMin` | 120 | 160 |
| `size.dialogTitleGap`, `size.dialogActionsGap` | 10, 21 | 12, 24 |
| `size.placardInset` | 18 | 16 |
| `size.scrollThumb` | 3 at rest, 8 under the pointer | 8 in both |
| `size.emptyIcon` | 128 | 96 |

These sizes have no key in a style file and keep Lithic's value: `menuShortcutGap` 13 (12),
`pickerArrowGap` 10 (6), `dialogMargin` 16 (30), `placardActionHeight` 32 (34),
`placardActionInset` 13 (17) and `placardStackCount` 3 (1), with GNOME's in brackets.

The shadow layers are in [design.md](design.md#elevation), the motion values in
[motion.md](motion.md#values-for-the-style-file).
