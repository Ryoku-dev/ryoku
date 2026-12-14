# Layout

How a Fluent window is put together. Docs paths are under `hub/apps/` in windows-dev-docs.

## The window

```text
+--------------------------------------------------------------+
| title bar, 32 high (48 with a search field)        base      |
+---------------+----------------------------------------------+
| navigation    | /  content layer: radius 8 at this corner    |
| 320 wide      | |  1 px stroke along the top and left        |
| base          | |                                            |
| (no fill,     | |  page title, 28/36                         |
|  no divider)  | |  section header, 14/20 semibold            |
|               | |  +-- card, radius 4 --------------------+  |
|               | |  |                                      |  |
|               | |  +--------------------------------------+  |
+---------------+----------------------------------------------+
```

The base runs under the title bar and the navigation without a seam. The content layer fills
the rest to the right and bottom window edges. Only its top left corner is round.

| Part | Value | Source |
|---|---|---|
| title bar | 32 high; 48 with search or a person picture | docs `design/basics/titlebar-design.md`, `TitleBar/TitleBar_themeresources.xaml` |
| title bar icon | 16, with 16 before and after it | the same |
| back and pane buttons in the bar | 40 wide | the same |
| content layer corner | 8 top left, 0 elsewhere | `NavigationView/NavigationView_themeresources.xaml` |
| content layer stroke | 1 top and left, card stroke | the same |
| window corner | 8, 0 when snapped or maximised | docs `design/signature-experiences/geometry.md` |
| tabbed title bar tab | 32 high, 100 to 240 wide, radius 8 at the top only | `TabView/TabView_themeresources.xaml`, geometry.md |

In Ryoku the compositor draws the window's own corner and border. A surface draws the base to
its edges and never its own window corner. Most Ryoku windows have no title bar: the page
title does that job, and the search field sits at the top of the navigation.

When the window loses focus Windows swaps Mica for its solid colour. Ryoku's base is already
solid; do not dim the window yourself.

## Navigation

### Width

| Window width | Navigation | Source |
|---|---|---|
| 1008 and up | open pane, 320 | `NavigationView/NavigationView.idl` |
| 641 to 1007 | icons only, 48 | the same |
| 640 and less | hidden behind a menu button | docs `develop/ui/controls/navigationview.md` |

`OpenPaneLength` defaults to 320. The Hub's sidebar is 272 and may stay so: the pane width is
a property an app sets, not part of the look.

Below 1008 an open pane floats over the page with the flyout colour, a shadow of depth 32 and
a radius of 8 on its free side. It closes on Escape, on an outside click and after a choice.

### When to use what

| Places | Use | Source |
|---|---|---|
| 5 to 10 equal places, or groups | a left pane | docs `navigationview.md` |
| 5 or fewer | a top bar | the same |
| a few views of one page | a selector bar | docs `selector-bar.md` |
| documents the reader opens and closes | tabs in the title bar | docs `tab-view.md` |
| a place inside a place | a page title with a breadcrumb | docs `design/basics/navigation-basics.md` |

Keep the tree to two levels. Settings goes last, at the pane's foot.

## The page

| Part | Value | Source |
|---|---|---|
| title | 28/36 semibold | type ramp |
| title margin | 56 left, 44 top | `NavigationViewHeaderMargin` |
| side margins, wide window | 56 | docs `design/basics/app-silhouette.md` |
| side margins, medium window | 24 | docs `navigationview.md` |
| side margins, small window | 12 | the same |
| side margins, a dense tool | 12 | docs `app-silhouette.md` |
| column width, settings | 1000 to 1100 at most | docs `design/app-settings/guidelines-for-app-settings.md` |
| text line | 50 to 60 characters | docs `typography.md` |

Microsoft gives two header heights: the docs say 52, the template uses a 44 top margin and
the title's own line. Ryoku follows the template. Its page column is 960 at most in the Hub
([../lithic/layout.md](../lithic/layout.md)), just under Microsoft's range; keep it.

The title scrolls with the page or stays put. It never shrinks into a bar with a rule.

## A settings page

From the toolkit's example page
(`components/SettingsControls/samples/SettingsPageExample.xaml`) and the app settings guideline:

| Part | Value |
|---|---|
| section header | 14/20 semibold, margin 1 left, 30 above, 6 below |
| space between cards | 4 |
| card | at least 68 high, padding 16, radius 4 |
| card's control | right aligned, at least 120 wide |
| rows inside an expander | 58 left, 8 above and below, 44 right |
| sections on a page | four or five at most |

Each setting is its own card. Related extra settings go in an expander, not in a run of ruled
rows. The order is top to bottom in a single column. A list with one job, such as a list of
apps, may be one card with rows inside.

Every change applies at once and there is no Save button (the same guideline). Ryoku's notice
with Undo stays.

## Cards or a plain page

| Pattern | Use it when |
|---|---|
| standard: content directly on the content layer | one thing fills the page: a list, a document, a picture |
| card: separate cards | the page has several unrelated parts |

Docs: `design/style/mica.md`. Do not put a card in a card. Inside a card, group with space
(12) or a 1 px divider.

## Dialogs, drawers and flyouts

| Surface | Place | Size |
|---|---|---|
| dialog | centred in the window, over smoke | 320 to 548 wide, 184 to 756 high |
| flyout | 8 from its button | 96 to 456 wide, 40 to 758 high |
| menu | below its button, left edges level; above when there is no room | at least 96 wide |
| combo box list | over the field, the chosen item level with it | at least as wide as the field, 504 high at most |
| teaching tip | beside its target, or 24 from the window edge | 320 to 336 wide, 40 to 520 high |
| drawer | full height at the right edge | 320 |

Sources are beside each part in [components.md](components.md). Windows publishes no gap
between a menu and its button beyond the docs' 8 for flyouts.

## Spacing and density

Use the steps in [design.md](design.md#space). WinUI ships a compact sheet for dense tools:
fields and combo boxes 24 high, list rows and navigation items 32
(`dll/DensityStyles/Compact.xaml`). Ryoku does not use it: one density keeps the 32 px target.

## Narrow windows

1. Collapse the navigation at 1007, then at 640.
2. Reduce the side margins to 24, then 12.
3. At a card width of 476 the toolkit moves a setting's control under its text; at 286 it also
   drops the icon (`SettingsCardWrapThreshold`, `SettingsCardWrapNoIconThreshold`).
4. Let labels wrap. Cut a label with an ellipsis only where the full text is one hover away.

A window 320 wide must still work without sideways scrolling.

## Reading direction

Mirror the pane, the pill, chevrons, sliders and the content layer's round corner in a right
to left language. Do not mirror media controls, clocks or numbers.
