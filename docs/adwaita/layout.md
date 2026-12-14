# Layout

How GNOME arranges a window, and the sizes libadwaita gives it. The guidance is the HIG's
(`guidelines/` and `patterns/`); the sizes are libadwaita 1.10.0. See
[sources.md](sources.md).

A style changes how a Ryoku page is dressed, not what is on it. The order of the settings,
the words and the keyboard stay the same in every style. The arrangement below is for how
those same parts are framed.

## The window

| | Value | Source |
|---|---|---|
| radius | 15, or 0 when tiled, maximised or full screen | `_window.scss` |
| smallest desktop screen to support | 1024 × 600 | HIG `adaptive.rst` |
| smallest phone window | 360 × 294 | HIG `adaptive.rst` |
| content width cap | 600 | `adw-clamp.c` |
| inner outline in dark | white at 7% | `_window.scss` |

One primary window, with the fewest panes that do the job. The HIG prefers another view in
the same window to another window, and one level of hierarchy to two.

## Header bar

| Part | Value | Source |
|---|---|---|
| height | 47, or 46 without its line | `_header-bar.scss` |
| padding | 6 above, 7 below, 7 at the sides | `_header-bar.scss` |
| between controls | 6 | `_header-bar.scss` |
| button | 34 square, flat, icon 16 | `_buttons.scss` |
| window button | 24 circle, 10% fill, icon 16 | `_header-bar.scss` |
| title | `heading`; subtitle smaller and dimmed below it | `_header-bar.scss` |
| contents when unfocused | 50% opacity, over 200 ms | `_header-bar.scss` |

Arrangement, from the HIG's header bar page:

- The start holds the view's own actions: back, add, the sidebar button.
- The centre holds the title, or a view switcher in its place.
- The end holds search and the main menu. With a sidebar, the main menu sits at the end of
  the sidebar's own bar.
- Keep it nearly empty. Leave bare bar to drag the window by.
- Icon buttons have no fill, and each has a tooltip.
- With two panes, each pane has its own header bar, and the two line up.

In `AdwToolbarView` a top bar is **flat** by default: it has no plane of its own, and a soft
shade appears under it once content scrolls beneath. A raised bar with its own plane is an
option for a bar over busy content. Ryoku's `Header` is flat.

In Adwaita the page's title belongs here. Do not draw a large page heading below it as well.

## Sidebar and content

| Part | Value | Source |
|---|---|---|
| width | 25% of the window, at least 180, at most 280 | `adw-navigation-split-view.c` |
| plane | sidebar plane with a 1 px inner edge | `_sidebars.scss` |
| list margin | 6 at the sides, 6 above, 4 below | `_sidebars.scss` |
| row | 42 tall, 2 apart | measured on `AdwSidebar` |
| section heading | `heading`, 12 in from the pane's edge | `_sidebars.scss` |

Ryoku's sidebar is 272 wide ([layout.md](../lithic/layout.md)), inside that range. Keep it.

Use a sidebar for more views than a switcher can hold. Use a view switcher for three to
five. The HIG puts a utility pane that affects the main view on the left and one that
depends on it on the right; F9 toggles it.

There are two ways for a sidebar to give way:

| Widget | When narrow | Use it for |
|---|---|---|
| navigation split view | the panes become two pages, with Back | a list that leads to a page, such as settings |
| overlay split view | the sidebar slides over the content, which dims | tools beside a document |

A settings window is the first kind. Ryoku's drawer is the second
([components.md](components.md#drawer)).

## Boxed lists

A boxed list is how GNOME shows settings, and the main thing that makes a window read as
Adwaita.

| Part | Value | Source |
|---|---|---|
| card | radius 12, card fill and shadow | `_lists.scss`, `_misc.scss` |
| row | 54 tall, plus a 1 px line under all but the last | measured |
| text inset | 14 | `_lists.scss` |
| group heading | `heading`, above the card, outside it | `_preferences.scss` |
| group description | dimmed `body`, 6 under the heading | `_preferences.scss` |
| heading to card | 12 | `_preferences.scss` |
| between groups | 24 | `_preferences.scss` |
| page margin | 24 above and below, 12 at the sides | `_preferences.scss` |
| separate rows | each row its own card, 12 apart | `_lists.scss` |

Arrangement, from the HIG's boxed lists page:

- Use one for a short list that does not change much. A long or live list is a plain list.
- One control in a row. Two at most.
- The title names the setting. The subtitle adds what the title cannot, and is often absent.
- Clicking anywhere in the row works its control.
- A row that opens a page ends with an arrow.
- An action on the list is a button row at its end, or a pill button below it. An add
  button may sit beside the group's heading.
- Rows that only show a fact put the name small and dimmed above the value (a property row).

Ryoku's `Section` is the heading and description, `Slab` is the card and `SettingRow` is the
row. The card has **no padding**: rows reach its edges, and the 14 belongs to the row.

## Clamp

A clamp lets content grow freely up to a point, then more slowly, then not at all.

| Width available | Width of the content |
|---|---|
| up to 400 | all of it |
| 400 to 1000 | eases from 400 to 600, ease-out-cubic |
| 1000 and more | 600 |

With tightening threshold *t* and maximum *m*, growth ends at *t* + 3 × (*m* - *t*).
Defaults: *t* 400, *m* 600 (`adw-clamp.c`, `adw-clamp-layout.c`). The content is centred.

Ryoku's page column is `min(usable, 960)` ([layout.md](../lithic/layout.md)). A settings
page in Adwaita caps its boxed lists at 600. Pages that need room, such as galleries,
previews and charts, keep the wider column.

## Breakpoints

Widths are in `sp`, so they grow with the reader's text size.

| At or below | What changes | Source |
|---|---|---|
| 860 | three panes become two | `doc/adaptive-layouts.md` |
| 550 | a view switcher leaves the header bar for a bottom bar | `doc/adaptive-layouts.md` |
| 500 | two panes become one, in the three-pane example | `doc/adaptive-layouts.md` |
| 450 wide, or 360 tall | a dialog becomes a bottom sheet | `adw-dialog.c` |
| 400 | a sidebar collapses, in the two-pane example | `doc/adaptive-layouts.md` |

The 860, 550, 500 and 400 values are the documentation's examples. libadwaita does not set
them for an app, and says to adjust them to the content. Ryoku keeps its own size classes
([layout.md](../lithic/layout.md#size-classes)), so a page folds at the same width in
every style. Take 450 × 360 for the dialog, because the widget fixes it.

## Dialogs and sheets

| | Floating dialog | Bottom sheet |
|---|---|---|
| place | centred | full width at the bottom |
| side margin | 30 up to 720 wide, rising to 120 at 1440 | none, or 30 when the window is wide |
| top and bottom margin | 20 up to 720 tall, rising to 120 at 1440 | 30 rising to 120 above it |
| radius | 15 | 15 at the top, 0 at the bottom |
| minimum natural width | not published | 360 |

Source: `adw-floating-sheet.c`, `adw-bottom-sheet.c`. Between the two widths the margin is a
straight line, and it keeps rising beyond them.

A dialog belongs to the window and stays inside it. Cancel comes first and the action
last. The action is a verb for what happens, such as Delete or Connect, never Yes or OK
(HIG, `dialogs.rst`).

## Feedback

| To say | Use | Where |
|---|---|---|
| it happened, and can be undone | toast, one at a time | bottom centre, 24 up |
| something stays true until it is fixed | banner | under the header bar, full width |
| choose before going on | alert dialog | centre |
| nothing here yet | empty page | the whole view |
| working, under about 30 s | spinner, after about 3 s | where the result will appear |
| working, longer | progress bar with words | where the result will appear |

Source: HIG `patterns/feedback/`.

## Keyboard

Ryoku's keys stay the same in every style ([layout.md](../lithic/layout.md#keyboard)).
Where an action exists, these are GNOME's keys for it (HIG, `reference/keyboard.rst`):

| Key | Action |
|---|---|
| Ctrl+F | find |
| Ctrl+, | preferences |
| Ctrl+? | keyboard shortcuts |
| F9 | show or hide the side pane |
| F10 | main menu |
| Alt+Left, Alt+Right | back, forward |
| Ctrl+W, Ctrl+Q | close, quit |
| Ctrl+Z, Shift+Ctrl+Z | undo, redo |
| Escape | close what is on top |

Every control can be reached with Tab. Arrows move inside one control: a toggle group, a
list, a menu. Search starts by typing in views built for it, and filters as you type (HIG,
`search.rst`).
