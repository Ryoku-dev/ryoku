# Material checklist

Use this to review a Ryoku surface with the Material style chosen. Each line is a yes or no
question with one right answer, yes. Every "no" is a defect, unless the surface has no such part.
Numbers come from [components.md](components.md); the reasons are there too.

## Capture first

Take these before reading the list; most defects show in one of them.

- [ ] The surface in both colour sources (Ryoku's, and a colourful wallpaper's), each in dark and
      in light: four captures.
- [ ] One capture with a row hovered, one with a button held, one after six presses of Tab.
- [ ] One capture with reduced motion on, and one with the window at its narrowest.
- [ ] One capture at 200 % zoom of each corner that has text near it.

[working.md](working.md) shows how to render without touching the reader's screen.

## The six faults that came before

These are what the Material style got wrong when it was only a corner setting.

- [ ] No list or setting row is a pill. Its largest corner is 16.
- [ ] No text, number or icon starts inside a curve. Every sidebar label is at least 16 from the
      end of its indicator.
- [ ] No tooltip is a pill. A plain one has corner 4 and a rich one 12.
- [ ] No notice is a pill, and no timer line crosses it. Its corner is 4.
- [ ] No text field or picker is a pill. Its corner is 4. Only the search bar is a pill.
- [ ] Nothing square or triangular shows behind or beside a round part: no corner mark on a
      button, no hatching around a swatch.

## No Lithic ornament

- [ ] No tick ruler, under a header or beside a scrollbar.
- [ ] No registration mark: no page crosses, plus grid, dot grid or corner ticks.
- [ ] No section, page or category number (`§ 02.1`, `01 / 04`, `P 02/39`).
- [ ] No triangle notch, slanted flake or bladed edge.
- [ ] No hatching or dithering, on charts, pictures, swatches or empty states.
- [ ] No chamfer anywhere, at rest, pressed or during a transition.
- [ ] No kanji gloss, barcode, masthead line, spec strip, colophon or watermark number.
- [ ] No tree guide lines, branch ticks or dotted leaders in the sidebar.
- [ ] No text in spaced capitals, and no monospaced text except code, paths and keys.
- [ ] Nothing useful was lost: each count, state or place an ornament carried is now a badge,
      supporting text or a navigation item, or is written down as dropped.

## Shape

- [ ] Every corner is the part's own from the table, and no corner is worked out from a height.

| Part | Corner | | Part | Corner |
|---|---|---|---|---|
| Button, icon button | full | | Dialog | 28 |
| Connected group, inner | 8 | | Modal side sheet, page side | 16 |
| Split button, inner | 4 | | Snackbar | 4 |
| Text field, picker | 4 | | Plain, rich tooltip | 4, 12 |
| Search bar | full | | Card | 12 |
| Menu, menu item | 16, 4 | | Chip, rest and selected | 12, full |
| List group, outside and inside | 16, 4 | | Navigation indicator | full |
| List row, selected | 16 | | Badge, progress, switch | full |

- [ ] A rounded part inside another is concentric with it, or far enough in not to matter.
- [ ] A sheet or pane is square where it meets the window's edge.
- [ ] Pictures are clipped to their holder's corner.
- [ ] The state layer, the focus ring and the shadow follow the same live corner as the part.

## Size and space

- [ ] Buttons are 40 tall, or 32 inside a row or card, and at most one on the page is 56.
- [ ] The side padding of a 40 button is 16, with an icon of 20 and a gap of 8.
- [ ] The switch is 52 x 32, its handle 16 off, 24 on and 28 held, with a 2 outline when off.
- [ ] The slider has a 16 track, a 4 x 44 handle, a 6 gap on each side of it, and a stop dot.
- [ ] Rows are at least 56, 72 or 88 tall for one, two or three lines, with 16 at the sides.
- [ ] Rows in a group are 2 apart, with no line between them and no card around them.
- [ ] Sidebar rows are 52 tall with a 36 icon circle in `secondaryContainer`, `primary` on the
  open one; subpages are 40;
  rail items are 64 with a 56 x 32 indicator.
- [ ] No role is flattened to a grey or to the accent: `secondaryContainer`, `tertiary` and
  `errorContainer` read as themselves.
- [ ] Dialogs have 24 of padding and are 280 to 560 wide, unless they edit something large.
- [ ] Every target is at least as large as it looks, 48 where there is room, and none overlap.
- [ ] Text at the longest shipped translation neither clips nor touches its container's edge.

## Colour

- [ ] Every colour is a Material role. No colour value appears in the surface's code.
- [ ] Every text or icon uses the partner of the container it lies on:

| Container | Text and icons on it |
|---|---|
| `surface`, any `surfaceContainer` | `onSurface`, `onSurfaceVariant`; `primary` for an action |
| `primary`, `secondary`, `tertiary`, `error` | its own `on` role |
| `primaryContainer`, `secondaryContainer`, `tertiaryContainer`, `errorContainer` | its own `on...Container` role |
| `inverseSurface` | `inverseOnSurface`; `inversePrimary` for an action |

- [ ] Selection is `secondaryContainer` in lists, chips and navigation, and `tertiaryContainer` in
      menus.
- [ ] Panes, rows and cards are told apart by container tone, at least one step from what is
      behind them, and can still be told apart in a grayscale capture.
- [ ] No part has its neighbour's tone: no unchecked filled toggle on a `surfaceContainer` row,
      no progress track on a `secondaryContainer` row.
- [ ] At most one filled button shows in a view.
- [ ] `error` marks failure, a destructive verb or a badge, and nothing else.
- [ ] Nothing is told by colour alone: a chosen segment, chip or switch also changes shape or
      gains an icon.

## Both colour sources, dark and light

- [ ] On Ryoku's colours, nothing of the wallpaper shows, even when a wallpaper palette exists.
- [ ] On the wallpaper's colours, every role follows the palette, and none is left over from
      Ryoku's.
- [ ] Changing the style changes no colour choice; changing the colours changes no shape or size.
- [ ] Dark and light both read: text at 4.5 to 1 against what is really behind it, and large text,
      icons and the outline of a field at 3 to 1.
- [ ] Contrast high still separates rows from the page.
- [ ] Style, colours and light or dark change live, with no restart and no part left behind.

## State

- [ ] Every pressable part answers hover, keyboard focus and press; parts that cannot be pressed
      answer none.
- [ ] Hover is a 0.08 layer, focus and pressed 0.10, dragged 0.16, in the part's content colour.
- [ ] Only the strongest state is drawn.
- [ ] Buttons, chips and pressable rows change corner when pressed and when selected, and return
      exactly to rest.
- [ ] Disabled content is `onSurface` at 0.38 and has no layer, ring, shadow or morph.
- [ ] Only floating parts cast a shadow at rest: menus, rich tooltips, dialogs, snackbars, modal
      sheets and elevated parts.

## Motion

- [ ] Place, size and corner use the scheme's spatial springs; colour and opacity use its effects
      springs ([motion.md](motion.md)).
- [ ] The whole surface uses one scheme, and no Lithic curve or duration is left.
- [ ] No opacity or colour overshoots, and no corner is drawn below 0 or above half the height.
- [ ] A movement interrupted halfway turns round from where it is.
- [ ] Nothing moves at rest except progress and loading.
- [ ] No plane slides between segments, and no wake follows the slider.

### Reduced motion

- [ ] Nothing travels, scales, springs, waves or spins.
- [ ] Every state still shows: corners and colours change at once, or with a short fade.
- [ ] Progress is still readable, and loading still looks different from finished.
- [ ] The setting takes effect live.

## Keyboard and accessibility

- [ ] Every action can be reached and done from the keyboard, in reading order.
- [ ] Keyboard focus shows a 3 `secondary` ring: 2 outside buttons, chips and cards, inside rows,
      menu items and tabs. A text field shows its 2 `primary` outline instead.
- [ ] No focus ring shows after a mouse press.
- [ ] Arrow keys move inside groups, lists, menus, tabs and the sidebar, and each of these is one
      Tab stop.
- [ ] Escape closes the topmost menu, sheet or dialog, and focus returns to what opened it.
- [ ] A dialog keeps Tab inside, and a destructive one does not start on its destructive button.
- [ ] Every icon button has an accessible name, and a plain tooltip with the same words.
- [ ] Every switch, slider, field, tab and progress bar has a name and reports its value or state.
- [ ] Notices are announced politely, never take focus, and wait while the pointer or focus is on
      them.

## Parts

- [ ] Choices of two to five use a connected group: separate buttons 2 apart, with no tray, no
      stroke around them and no sliding thumb.
- [ ] A settings group is a segmented list; a card is one thing.
- [ ] Filter chips rest at corner 12, and only a selected one is a pill, with a check.
- [ ] The active tab has an indicator line and no pill.
- [ ] A badge is a circle or pill on an icon's glyph, and not a mark on a button's edge.
- [ ] A snackbar has one sentence and at most one action.
- [ ] A wave is used for one long task at a time, and never on a meter.
- [ ] A colour swatch is a true circle, and its checker is clipped to it.
- [ ] Anything Material does not publish (stepper, popover, skeleton, empty state, swatch) is built
      from the form in [components.md](components.md#parts-material-does-not-publish), and not a
      new one.

## The other styles

- [ ] The same surface still passes in Lithic, Adwaita and Fluent, with the same keys and words.
- [ ] No code asks for Material by name to fix a size; the difference lives in
      [style.json](style.json).
