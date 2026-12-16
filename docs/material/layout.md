# Material layout

How a Material window is divided, how it changes with size, and which navigation it uses.
Ryoku's windows are desktop windows that people resize, so every page must work at every
width.

**Site** means m3.material.io; **Compose** means `androidx/compose/material3` and
`material3-adaptive`. Both are listed in [sources.md](sources.md). Sizes are in dp, drawn
as logical pixels. Lithic's own layout is in [../lithic/layout.md](../lithic/layout.md).

## 1. Breakpoints

The site renamed window size classes to breakpoints in May 2026. Measure the **window**,
never the screen.

| Breakpoint | Width | Panes | Margin | Navigation |
|---|---|---|---|---|
| compact | under 600 | 1 | 16 | navigation bar, or a modal expanded rail |
| medium | 600 to 839 | 1, or 2 equal | 24 | collapsed rail |
| expanded | 840 to 1199 | 2 | 24 | rail, collapsed or expanded |
| large | 1200 to 1599 | 2 | 24 | rail, collapsed or expanded |
| extra large | 1600 and up | 2 or 3 | 24 | rail, expanded by default |

| Height | Range | Effect |
|---|---|---|
| compact | under 480 | Compose uses a navigation bar even in a wide window |
| medium | 480 to 899 | none |
| expanded | 900 and up | with one pane across, Compose may stack two |

Source: site, breakpoints pages; Compose `WindowSizeClass.kt` and `navigationSuiteType()`
in `NavigationSuiteScaffold.kt`. Heights come from Compose; the site gives guidance by
width.

**A disagreement.** For extra large, the site's breakpoints page recommends three panes
and its panes page recommends two. Compose's `PaneScaffoldDirective.kt` allows two at
expanded and up to three at large and extra large. Ryoku uses two, and adds a third only
for a supporting pane the reader opens.

**Ryoku today.** `docs/lithic/tokens.json` has two breakpoints, 760 and 1280, and the Hub
changes at 880 (`ryoku/hub/quickshell/Hub.qml`). In Material use 600, 840, 1200 and 1600.
The library's default window, 1280 × 800, is a large window; its smallest, 640 × 520, is
medium.

## 2. Regions

A window has a navigation region and a body, and the body holds one to three panes.

| Region | Role | Edge |
|---|---|---|
| navigation | `surfaceContainer` | tone only |
| body | `surface` | none |
| grouped content in a pane | `surfaceContainer` | tone only |
| floating: menu, dialog | see [palette.md](palette.md#5-which-plane-takes-which) | shadow |

- Navigation sits on the leading edge, outside the panes, and does not scroll with them.
- An app bar belongs to its pane. Where there are two panes, each may have one.
- Each pane scrolls on its own.
- A region keeps its role at every width.

## 3. Margins and gaps

| Space | Value |
|---|---|
| margin, compact | 16 |
| margin, every other width | 24 |
| between panes | 24 |
| inside a card or a pane's content | 16 |
| between related items | 8 |
| between groups | 24 |

Source: site, breakpoints and spacing pages; Compose `PaneScaffoldDirective.kt` for the 24
between panes. The last two rows are Ryoku's choice from the spacing scale
([design.md](design.md#7-space-and-targets)).

The gap between panes holds the drag handle. Ryoku's `paneGap` is 8
(`docs/lithic/library/qml/Lithic/LithicTokens.qml`), which suits Lithic's hairlines. Where
two Material panes have the same role, 8 does not separate them: use 24.

## 4. Panes

| Kind | Width |
|---|---|
| fixed, expanded window | 360 |
| fixed, large and extra large | 412 |
| flexible | the rest |
| split, medium window | half each |
| side sheet | at most 400 |

Source: site, panes page; Compose `PaneScaffoldDirective.kt` (preferred widths 360 and
412, preferred height 420).

- One pane fixed, one flexible. The flexible one holds what the reader is working on.
- A drag handle lets the reader resize. It may snap at 360 and 412; keep the chosen width
  for next time.
- When the window narrows past a breakpoint, show one pane and a way back. Never squeeze
  two.
- A single pane in a wide window does not stretch. Cap it and centre it, or add a pane.

The site publishes no maximum width for a single settings column; text should stay near 40
to 60 characters a line. **Ryoku's choice:** cap a column of setting rows at 840 and
centre it.

## 5. Canonical layouts

| Layout | Use | At compact | At expanded and up |
|---|---|---|---|
| list-detail | settings, mail, files: pick an item, see it | the list, then the item in its place | list 360 or 412, detail flexible |
| supporting pane | a main task with help beside it | the support moves below, or behind a button | main about two thirds, support one third |
| feed | a grid of equal things to browse | one column | more columns, same card width range |

Source: site, canonical examples. Settings is a named use for list-detail.

| Ryoku surface | Layout |
|---|---|
| Ryoku Settings (the Hub) | list-detail: the index is the list, the page the detail |
| a store, a wallpaper picker | feed; opening an item turns it into list-detail |
| an editor with an inspector | supporting pane |
| a launcher, a small utility | one pane |

## 6. Choosing navigation

| Case | Use |
|---|---|
| 3 to 7 top-level places, medium and up | navigation rail |
| the same, compact | navigation bar (3 to 5), or a modal expanded rail for more |
| a wide window, or places people must learn | expanded rail |
| views inside one place | tabs |
| more than 7 places, or a tree | list-detail: the index is content in a pane, not navigation |

Rules:

1. Never a rail and a bar together.
2. Every item has an icon and a label. A collapsed rail still shows its labels.
3. The menu button and the FAB sit at the top of the rail, in the same place in both
   states.
4. The selected item gets the active indicator, a filled icon and the on-colour.
5. Navigation changes place. It does not run an action.

**The navigation drawer is no longer recommended.** Since Expressive (May 2025) the site
sends readers to the expanded rail instead. The drawer's tokens still exist and suit a
long index. The Hub's sidebar is a settings index and follows Android 16 Settings: grouped
rows with icon circles in the reader's colours ([components.md](components.md#sidebar)).

Source: site, rails, bars and navigation drawer pages; navigation rail guidelines.

### Rail

| Part | Collapsed | Expanded |
|---|---|---|
| width | 96 (narrow 80) | 220 to 360 |
| space above the first item | 44 | 44 |
| item height | 64 (short 56) | 56 |
| gap between items | 4 | 0 |
| active indicator | 56 × 32 | the item's width × 56, inset by 20 |
| icon | 24 | 24 |
| icon to label | 4, label under the icon | 8, label beside it |
| leading and trailing space in an item | centred | 16 |
| label style | label medium | label large |
| container, docked | none corner, level 0 | none corner, level 0 |
| container, modal | not used | large corner, level 2, `surfaceContainer` |

Source: Compose `tokens/NavigationRail*Tokens.kt`; the 20 and the expanded gap of 0 are in
`WideNavigationRail.kt`. Colours are in
[palette.md](palette.md#where-each-part-went-wrong).

### Drawer item and bar

| Part | Value |
|---|---|
| drawer width | 360 |
| drawer indicator | 336 × 56, full corner |
| navigation bar height | 64 (the older tall bar 80) |
| bar indicator, label under the icon | 56 × 32 |
| bar indicator, label beside the icon | 40 high |

Source: Compose `tokens/NavigationDrawerTokens.kt`, `tokens/NavigationBar*Tokens.kt`.

### App bar

| Part | Value |
|---|---|
| height | 64 |
| leading and trailing space | 4 |
| icon | 24 in a 48 target |
| title | title large |
| at rest | `surface`, level 0 |
| with content under it | `surfaceContainer`, level 2 |
| search field in the bar | 56 high |

Source: Compose `tokens/AppBar*Tokens.kt`. An app bar is not a title bar: the compositor
owns the window's edge, and the bar scrolls with its pane's rules.

## 7. On a desktop

The site's desktop pages ask for:

- adaptive from the start, not a phone layout stretched wide;
- denser pages, with less scrolling, where the task is long and repeated;
- menus and dialogs placed near the pointer, not bottom sheets;
- buttons, fields and sliders that keep a sensible width in a wide pane;
- shortcuts for frequent actions, shown beside them in the menu;
- all inputs treated as equal: mouse, trackpad, keyboard, touch and pen.

The pointer and target rules are in [design.md](design.md#7-space-and-targets).

## 8. Ryoku's numbers against Material's

| What | Ryoku now | Material | Do |
|---|---|---|---|
| breakpoints | 760, 1280 | 600, 840, 1200, 1600 | change in Material |
| rail, medium window | 72 | 96, or 80 narrow | 80 |
| rail, expanded window | 88 | 96 collapsed, 220 and up expanded | 96 |
| bottom bar | 64 | 64 | keep |
| list pane, medium | 320 | half the window, or one pane | one pane |
| list pane, expanded | 384 | 360, then 412 | 360 and 412 |
| gap between panes | 8 | 24 | 24 |
| Hub sidebar | 272 | 220 to 360 | keep |
| Hub folds its sidebar | under 880 | under 840 | 840 |
| window margin | per app | 16 under 600, else 24 | 16 or 24 |

Sources for the second column: `docs/lithic/tokens.json` and `LithicTokens.qml`
(breakpoints, `railMedium`, `railExpanded`, `railBottom`, `listMedium`, `listExpanded`,
`paneGap`); `ryoku/hub/quickshell/Hub.qml` (272 and 880).

### The Hub, worked through

At 1280 × 800, a large window:

| Region | Width | Role |
|---|---|---|
| sidebar | 272 | `surface`; its rows `surfaceContainer` |
| page pane | 1008 | `surface` |
| page content | 840, centred; 84 each side | |
| group of rows | 840, medium corner | `surfaceContainer` |

At 840 the content is the pane less two 24 margins: 840 − 272 − 48 = 520. Under 840 the
sidebar leaves and the page has the whole window; the index returns as a list behind a
labelled back button. At 640, the smallest window, that gives 640 − 48 = 592.

## Do and don't

| Do | Don't |
|---|---|
| switch layout on the window's width | scale the same layout |
| drop to one pane | squeeze two panes under their width |
| cap and centre a lone column | let a row run 1400 wide |
| keep navigation labels visible | hide labels to save 16 |
| use the expanded rail, or an index pane | add a hamburger drawer to a wide window |
| let the reader resize a pane and remember it | fix every split |
| set regions apart by tone | draw a line between them as well |
