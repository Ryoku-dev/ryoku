# Material components

Every shared Ryoku part, drawn in Material 3: what Google calls it, its parts, its exact
numbers, its colours in each state, and how it behaves. Build from these tables, not from the
Lithic numbers with rounder corners. The words and the shape, type and state scales are in
[design.md](design.md), colour roles in [palette.md](palette.md), page structure in
[layout.md](layout.md), springs in [motion.md](motion.md), and how to draw a part in each stack in
[working.md](working.md). [checklist.md](checklist.md) turns this page into review checks.

Numbers are dp, which is one logical pixel on a Ryoku screen. Colour names are Material roles.

## Contents

[Sources](#sources-and-how-to-read-a-table) ·
[Shared rules](#shared-rules) ·
[Sizes](#sizes-a-ryoku-window-uses) ·
[Where the sources disagree](#where-the-sources-disagree)

| Ryoku part | Material 3 part | Section |
|---|---|---|
| Plaque (Button) | Common button, toggle button | [Button](#button) |
| IconPlaque (IconButton) | Icon button | [Icon button](#icon-button) |
| SplitPlaque | Split button | [Split button](#split-button) |
| Segmented | Connected button group | [Button groups](#button-groups) |
| Toggle | Switch | [Switch](#switch) |
| Slider | Slider | [Slider](#slider) |
| Stepper | none, composed | [Stepper](#stepper) |
| TextField, ChordField, PathField, ColorField | Text field | [Text field](#text-field) |
| Search | Search bar and docked search view | [Search](#search) |
| Picker | Exposed dropdown menu | [Picker](#picker) |
| Menu | Vertical menu | [Menu](#menu) |
| Popover | none, composed | [Popover](#popover) |
| Tooltip | Plain and rich tooltip | [Tooltip](#tooltip) |
| Dialog, Confirm | Basic dialog | [Dialog](#dialog) |
| Drawer | Side sheet | [Side sheet](#side-sheet) |
| Placard | Snackbar | [Snackbar](#snackbar) |
| RowList, SettingRow, Facts | List, segmented list | [Lists](#lists) |
| Disclosure | Expandable list item | [Disclosure](#disclosure) |
| Slab | Card | [Card](#card) |
| Pane, Section, Header | none, composed | [Pane, section and header](#pane-section-and-header) |
| Filters | Chips | [Chips](#chips) |
| Tabs | Primary and secondary tabs | [Tabs](#tabs) |
| Rail | Navigation rail | [Navigation rail](#navigation-rail) |
| NavRow (Hub sidebar) | Expanded rail, which replaces the drawer | [Sidebar](#sidebar) |
| Notch, count badges | Badge | [Badge](#badge) |
| BladeProgress, BladeMeter | Progress indicator | [Progress](#progress) |
| Working | Loading indicator | [Loading](#loading) |
| ScrollRail | Scrollbar | [Scrollbar](#scrollbar) |
| FocusRing | Focus indicator | [Focus ring](#focus-ring) |
| hairlines | Divider | [Divider](#divider) |
| ColorSwatch, Skeleton, Empty | none | [Parts Material does not publish](#parts-material-does-not-publish) |

Material's carousel, floating action button, toolbars and date pickers have no Ryoku part, so
they are not specified here. A floating toolbar's corner is a style key all the same,
`corner.toolbar`, so a bar that floats over content (a selection pill, a capture bar) can name
it: full in Material (`FloatingToolbarTokens.ContainerShape`), 15 in Adwaita, 8 in Fluent and
Lithic.

## Sources and how to read a table

| Short name | What it is | Version read |
|---|---|---|
| Compose | `androidx/androidx`, `compose/material3/.../tokens/*.kt` and the component beside them | commit `32813ea6`, token header `41.1.19` unless a section says otherwise |
| material-web | `material-components/material-web`, `tokens/versions/latest/sass/` | commit `cb209f39`, token header `34.0.21` |
| MCA | `material-components/material-components-android`, `docs/components/*.md` and resource files | commit `67afef0e`, token header `34.0.0` |

All three were read on 2026-12-13 and are Apache-2.0. URLs are in [sources.md](sources.md). Each
section ends with the files its numbers came from. A number that is Ryoku's own is marked
**Ryoku**; everything else in a table is published. "Not published" means none of the three states
it.

Compose keeps two generations in one package. The older parts are called *baseline*; the 2025
parts, with button sizes, shape morphs and connected groups, are called *Expressive*. **Ryoku
follows Expressive** wherever both exist.

## Shared rules

### No text inside a corner's curve

Today's Material fails here first. The style rounds anything 56 tall or less into a pill, so
list rows, tooltips and fields get a curve that their padding was never meant for, and text
starts in the bend. Two rules prevent it:

1. **A part has the corner this page gives it.** Height never decides a corner. Only these are
   pills: buttons, icon buttons, the switch, the search bar, a selected chip, a navigation
   indicator, badges, and progress bars.
2. **Text clears the curve.** Keep the published side padding, and check that the text's first
   and last glyph boxes stay at least 8 clear of the edge at their own height. On a corner of
   radius `r`, a text box of line height `t` centred in a part `h` tall meets an edge that has
   moved in by `r - sqrt(r² - (r - (h - t) / 2)²)` when `(h - t) / 2 < r`, else 0.

| Part | Height, corner, line, padding | Edge moves in | Text is clear by |
|---|---|---|---|
| Button XS | 32, 16, 20, 12 | 3.5 | 8.5 |
| Button S | 40, 20, 20, 16 | 2.7 | 13.3 |
| Sidebar item, 40 tall | 40, 20, 20, 16 | 2.7 | 13.3 |
| Rail item, 56 tall | 56, 28, 20, 16 | 1.8 | 14.2 |
| List item, selected | 56, 16, 24, 16 | 0 | 16 |
| **Today's sidebar row** | 30, 15, 20, 3 | 3.8 | **-0.8, the fault** |

Badges are exempt: one or two digits at 4 padding is the published form. The last row is measured
on the running Hub: 46 of its 50 pages have a sidebar label 3 from the end of a 30 tall pill.

### State layers

| State | Opacity | Notes |
|---|---|---|
| Hover | 0.08 | |
| Focus | 0.10 | Ryoku also draws the [focus ring](#focus-ring) |
| Pressed | 0.10 | a ripple on Android; see [motion.md](motion.md) |
| Dragged | 0.16 | |
| Disabled content | 0.38 | of `onSurface` |
| Disabled container | 0.10 | buttons; 0.12 on switch, slider and chips |

The layer is painted in the part's **own content colour**, over its container, clipped to the
container's live corner. So a filled button's layer is `onPrimary` and a list row's is
`onSurface`. States do not add up: draw the strongest one. A layer is never a change of role, a
darker copy of the fill, or a square behind a round part. (Compose `StateLayerTokens`.)

### Corners that change

Expressive parts change corner to show state. Buttons, icon buttons and list rows hold text, so
their corner takes the **default effects** spring, which does not bounce. Every other part (the
connected group, split button, chip, menu item) takes the **fast spatial** spring, which may
overshoot: clamp the drawn radius to between 0 and half the height. When motion is reduced the
corner changes at once ([motion.md](motion.md#buttons-and-choices)).

| Part | Rest | Hover | Pressed | Checked or selected |
|---|---|---|---|---|
| Button, icon button XS and S | full | full | 8 | 12 |
| Button, icon button M | full | full | 12 | 16 |
| Connected group, inner corners (XS to M) | 8 | 8 | 4 | half the height |
| Split button, inner corners (S) | 4 | 12 | 12 | half the height, menu open |
| List item | 4 | 12 | 16 | 16 |
| Chip | 12 | 12 | 8 | full |
| Menu item | 4 | 4 | 4 | 12 |

Only a part that can be pressed morphs. A row that just holds a switch keeps its corner.

### Targets

Compose and MCA both give a part at least 48 x 48 of hit area, whatever its drawn size. Ryoku
keeps 48 where the layout has room (a switch in a row uses the whole row) and never shrinks a
target below the drawn part. Two targets never overlap. (Compose
`LocalMinimumInteractiveComponentSize`.)

### Elevation

Levels 0 to 5 are 0, 1, 3, 6, 8 and 12 dp. Only the floating parts here carry a level at rest:
menus and rich tooltips 2, dialogs and snackbars 3, modal sheets 1. Cards, rows, buttons and panes
are separated by container tone ([design.md](design.md)).

## Sizes a Ryoku window uses

Material publishes five button sizes. A dense desktop window uses two, and a third once.

| Size | Height | Use |
|---|---|---|
| XS | 32 | inside a row, a card's action line, a snackbar, a toolbar |
| **S** | **40** | the default: dialogs, page actions, icon buttons, segmented controls |
| M | 56 | one hero action on an overview page, never two on a page |
| L, XL | 96, 136 | not used |

Material has a published dense desktop form. Compose has a set of mouse sizes behind
`isPrecisionPointerComponentSizingEnabled`, off by default:

| Part | Touch | Mouse | Ryoku |
|---|---|---|---|
| Button S height | 40 | 36 | 40. XS already covers dense rows and a third height would not line up. |
| Button S padding beside an icon | 16 | 12 | 16 |
| List item top and bottom space | 10 | 12 | 12 |
| Menu item start and end space | 12, 12 | 16, 10 | 16, 10 |
| Menu icon gap | 8 | 12 | 12 |
| Dialog icon and headline space | 24 | 20 | 24. The headline keeps 24/32. |
| Dialog text bottom space | 24 | 16 | 24 |

Two more dense numbers are published and used here: an outlined field can be 48 tall (MCA's
`OutlinedBox.Dense`), and a select in a data table footer is 36 (material-web `data-table`).

Sources: Compose `ComposeMaterial3Flags.kt`, `Button.kt`, `AlertDialog.kt`, `MenuDefaults.kt`,
`ListItemDefaults.kt`; MCA `textfield/res/values/styles.xml`.

## Where the sources disagree

| Question | Says one thing | Says another | Ryoku follows |
|---|---|---|---|
| XS button icon gap | Compose 4 | material-web 8 | 4 |
| Square S toggle, selected corner | Compose 12, with a note that it is outdated | material-web full | full |
| S button side padding | 24 (Compose's older default; MCA calls it deprecated) | 16 (all current tokens) | 16 |
| Outlined field, focused outline | 3 (tokens) | 2 (Compose's drawn default) | 2. The ring rule does not apply to fields. |
| Plain tooltip, widest | 320 (token) | 200 (Compose) | 200 |
| Menu item label | `bodyLarge` (token) | `labelLarge` (Compose) | `labelLarge` |
| Menu group padding | 4 (Compose) | 2 (material-web) | 4 |
| Active menu group corner | 24 (Compose) | 16 (material-web) | 16, the container's own corner |
| Tab with icon and label | 64 (token) | 72 (Compose, MCA) | 64 |
| Secondary tab indicator | 2 (token) | 3 (Compose) | 2 |
| Line under a tab bar | `outlineVariant` (Compose) | `surfaceVariant` (material-web) | `outlineVariant`, the role of every other divider |
| Icon in a switch that is on | `onPrimaryContainer` (Compose, MCA) | `primary` (material-web) | `primary`; it also pairs with `onPrimary` when `onPrimaryContainer` is light |
| List gap between icon and text | 12 (Expressive) | 16 (baseline) | 12 |
| Focus mark | a 0.10 layer (Compose default) | a 3 px ring (material-web) | both |
| Slider inactive track | `secondaryContainer` (tokens) | `surfaceContainerHighest` (an MCA doc table) | `secondaryContainer` |

## Button

Material: common button, and toggle button when it stays pressed. Library: QML `Plaque`, web
`.l-plaque`, Go `kit.Plaque`.

**Anatomy:** container, optional leading icon, label. One line, never wrapped. A trailing icon is
not part of it; use a [split button](#split-button) or a [picker](#picker).

### Geometry

| | XS | S | M | L | XL |
|---|---|---|---|---|---|
| Height | 32 | 40 | 56 | 96 | 136 |
| Leading and trailing padding | 12 | 16 | 24 | 48 | 64 |
| Icon | 20 | 20 | 24 | 32 | 40 |
| Icon to label | 4 | 8 | 8 | 12 | 16 |
| Label type | `labelLarge` | `labelLarge` | `titleMedium` | `headlineSmall` | `headlineLarge` |
| Corner, round | full | full | full | full | full |
| Corner, square | 12 | 12 | 16 | 28 | 28 |
| Corner, pressed | 8 | 8 | 12 | 16 | 16 |
| Corner, round and checked | 12 | 12 | 16 | 28 | 28 |
| Corner, square and checked | full | full | full | full | full |
| Outline (outlined only) | 1 | 1 | 1 | 2 | 3 |

Minimum width is 58 in Compose. Ryoku uses **round** buttons; square is for a button inside a
[group](#button-groups) that needs it.

### Colour

| Variant | Container | Label and icon | Elevation, hover |
|---|---|---|---|
| Filled | `primary` | `onPrimary` | 0, 1 |
| Tonal | `secondaryContainer` | `onSecondaryContainer` | 0, 1 |
| Elevated | `surfaceContainerLow` | `primary` | 1, 2 |
| Outlined | none, outline `outlineVariant` | `onSurfaceVariant` | 0, 0 |
| Text | none | `primary` | 0, 0 |
| Any, disabled | `onSurface` at 0.10; none for outlined and text | label `onSurfaceVariant` at 0.38, icon `onSurface` at 0.38 | 0 |

Toggle buttons recolour:

| Variant | Unchecked | Checked |
|---|---|---|
| Filled | `surfaceContainer`, `onSurfaceVariant` | `primary`, `onPrimary` |
| Tonal | `secondaryContainer`, `onSecondaryContainer` | `secondary`, `onSecondary` |
| Elevated | `surfaceContainerLow`, `primary` | `primary`, `onPrimary` |
| Outlined | outline `outlineVariant`, `onSurfaceVariant` | `inverseSurface`, `inverseOnSurface` |

A **danger** button is not a published variant. **Ryoku** uses filled with `error` and `onError`
for the verb that destroys, and text with `error` for the quiet form.

### Which variant

| Job | Variant | Lithic tier |
|---|---|---|
| The one action that finishes the view | filled | `gold` |
| A supporting action | tonal | `tonal` |
| A neutral action beside one | outlined | `line` |
| Dialog, card and snackbar actions | text | `quiet` |
| An action floating over a picture | elevated | none |

At most one filled button in a view. **Behaviour:** Enter and Space press it; press shrinks the
corner, not the size; a press that leaves the button cancels. A busy button keeps its width and
swaps its icon for a 20 [progress ring](#progress).

**Mistakes:** a chamfer or triangular mark on a button; a pressed state that moves the label;
`outline` in place of `outlineVariant`; 24 side padding; an unchecked filled toggle on a
`surfaceContainer` row, where the two tones are the same and the button vanishes (use tonal).

Sources: Compose `ButtonXSmallTokens` to `ButtonXLargeTokens`, `FilledButtonTokens`,
`FilledTonalButtonTokens`, `ElevatedButtonTokens`, `OutlinedButtonTokens`, `TextButtonTokens`,
`Button.kt`, `ToggleButton.kt`; material-web `button-*`; MCA `CommonButton.md`.

## Icon button

Material: icon button. Library: QML `IconPlaque`, web `.l-icon-plaque`, Go `kit.IconPlaque`. The
Hub's own `components/IconButton.qml` is the same part.

| | XS | S | M | L | XL |
|---|---|---|---|---|---|
| Height | 32 | 40 | 56 | 96 | 136 |
| Icon | 20 | 24 | 24 | 32 | 40 |
| Width, narrow | 28 | 32 | 48 | 64 | 104 |
| Width, default | 32 | 40 | 56 | 96 | 136 |
| Width, wide | 40 | 52 | 72 | 128 | 184 |
| Side padding, narrow, default, wide | 4, 6, 10 | 4, 8, 14 | 12, 16, 24 | 16, 32, 48 | 32, 48, 72 |

Corners and outline widths are the [button's](#geometry) for the same size.

| Variant | Rest | Checked |
|---|---|---|
| Standard | `onSurfaceVariant`, no container | `primary`, no container |
| Filled | `primary`, `onPrimary` | `primary`, `onPrimary`; unchecked `surfaceContainer`, `onSurfaceVariant` |
| Tonal | `secondaryContainer`, `onSecondaryContainer` | `secondary`, `onSecondary` |
| Outlined | outline `outlineVariant`, `onSurfaceVariant` | `inverseSurface`, `inverseOnSurface` |

Standard is the default in toolbars, headers and rows. Its state layer is the whole container
shape. A checked icon button also fills its glyph (the `FILL` axis of Material Symbols).

**Accessibility:** it has no text, so it always has an accessible name and a
[plain tooltip](#tooltip) with the same words. A toggle reports its checked state, and its name
does not change with it.

**Mistakes:** a 20 icon in a 40 button; a circle beside wide buttons of another height; using the
wide form to fit a label.

Sources: Compose `IconButtonXSmallTokens` to `IconButtonXLargeTokens`,
`StandardIconButtonTokens`, `FilledIconButtonTokens`, `FilledTonalIconButtonTokens`,
`OutlinedIconButtonTokens`; MCA `IconButton.md`.

## Split button

Material: split button. Library: QML `SplitPlaque`, web `.l-split-plaque`, Go `kit.SplitPlaque`.

**Anatomy:** a leading button (icon, label or both) and a trailing button with a chevron that
opens a menu. The pair reads as one pill with a 2 gap.

| | XS | S | M | L | XL |
|---|---|---|---|---|---|
| Height | 32 | 40 | 56 | 96 | 136 |
| Gap | 2 | 2 | 2 | 2 | 2 |
| Outer corners | full | full | full | full | full |
| Inner corners | 4 | 4 | 4 | 8 | 12 |
| Inner corners, hover and pressed | 8 | 12 | 12 | 20 | 20 |
| Trailing inner corners, menu open | half the height at every size | | | | |
| Leading button, start and end padding | 12, 10 | 16, 12 | 24, 24 | 48, 48 | 64, 64 |
| Chevron | 22 | 22 | 26 | 38 | 50 |
| Chevron padding, each side | 13 | 13 | 15 | 29 | 43 |

Each half is at least 48 wide. Colours are the [button's](#colour) filled, tonal, elevated or
outlined roles, the same on both halves. When the menu opens, the trailing half becomes a full
round shape, keeps a 0.10 layer, and its chevron turns half a circle.

**Behaviour:** two Tab stops. The leading half does the default action; the trailing half opens a
[menu](#menu) whose first item is not the default action again. **Accessibility:** the trailing
half has its own name ("More save options") and reports whether it is expanded.

Sources: Compose `SplitButtonXSmallTokens` to `SplitButtonXLargeTokens`, `SplitButton.kt`.

## Button groups

Library: QML `Segmented`, web `.l-segmented`, Go `kit.Segmented`.

**The segmented button is deprecated.** MCA says to use a connected button group instead. There is
no tray and no thumb that slides across it: each choice is its own button, and the chosen one
turns into a pill.

### Connected group (Segmented)

| | XS | S | M | L | XL |
|---|---|---|---|---|---|
| Height | 32 | 40 | 56 | 96 | 136 |
| Gap | 2 | 2 | 2 | 2 | 2 |
| Outer corners | full | full | full | full | full |
| Inner corners | 8 | 8 | 8 | 16 | 20 |
| Inner corners, pressed | 4 | 4 | 4 | 12 | 16 |
| Inner corners, selected | half the height at every size | | | | |

Padding, icon and label are the [button's](#geometry). Colours are the toggle button table:

- **In a row or card, use tonal:** `secondaryContainer`, and `secondary` when selected. The
  unselected filled tone is `surfaceContainer`, which disappears on a `surfaceContainer` row.
- **On a plain `surface` page, use filled:** `surfaceContainer`, and `primary` when selected.

**Ryoku** uses S in a page and XS in a row. Two to five choices, each one or two words. Segments
share the width equally; if the widest label does not fit its share, use a [picker](#picker).

**Behaviour:** one Tab stop; arrows move and choose, Home and End go to the ends. The
colour changes in place on the default effects spring while the corner springs. No plane travels
between segments. **Accessibility:** a named radio group; when several can be on at once, a group
of toggle buttons.

### Standard group

Separate buttons in a row that answer a press together: the pressed one grows 15 % wider and its
neighbours give way, on the fast spatial spring. The gap is 18 at XS, 12 at S, 8 at M and up. Use
it for the two to four actions of a page head. No Ryoku part draws it yet; a plain row of plaques
with an S gap of 12 is correct without the growth. With reduced motion nothing grows.

**Mistakes:** a rounded tray behind the segments; `outline` strokes and a check mark (the old
segmented button); a selected segment that differs only by colour.

Sources: Compose `ConnectedButtonGroupSmallTokens`, `StandardButtonGroupSmallTokens`,
`ButtonGroup.kt`; material-web `button-group-connected-*`, `button-group-standard-*` (the only
source for sizes other than S); MCA `ButtonGroup.md`, `ToggleButtonGroup.md`.

## Switch

Library: QML `Toggle`, web `.l-toggle`, Go `kit.Toggle`.

The switch is 52 x 32. Its handle grows when on, and grows again while held.

| Part | Off | On | Pressed |
|---|---|---|---|
| Track | 52 x 32, full corner | 52 x 32, full corner | same |
| Track outline | 2, inside the track | none | same |
| Handle | 16 | 24 | 28 |
| Handle with an icon | 24 | 24 | 28 |
| Icon | 16 | 16 | 16 |
| State layer | a 40 circle centred on the handle | same | same |

The handle's centre is 16 from the near end of the track, so it travels 20.

| Role | Off | On | Disabled off | Disabled on |
|---|---|---|---|---|
| Track | `surfaceContainerHighest` | `primary` | same at 0.12 | `onSurface` at 0.12 |
| Outline | `outline` | none | `onSurface` at 0.12 | none |
| Handle | `outline` | `onPrimary` | `onSurface` at 0.38 | `surface` |
| Handle, hover, focus, pressed | `onSurfaceVariant` | `primaryContainer` | | |
| Icon | `surfaceContainerHighest` | `primary` | `surfaceContainerHighest` at 0.38 | `onSurface` at 0.38 |

**Icons:** a check when on, and optionally a cross when off. **Ryoku** shows the check only:
it gives the state a second cue besides colour, and the off handle keeps its small size. Use the
same choice everywhere in the desktop.

**Behaviour:** the handle moves and grows on the fast spatial spring; colours fade on effects
springs. It can be dragged, and settles to the nearer end. Space toggles it. In a
[setting row](#lists) the whole row toggles it and takes the state layer. It applies at once; if
a choice needs a Save, use a checkbox: an 18 box with corner 2 and a 2 outline, under a 40 layer.

**Accessibility:** role switch, named by its row's title. The state is its value, never a word in
its name.

**Mistakes:** one handle size for both states; no outline when off; a handle inset of 4 at both
ends (it is 8 when off, 4 when on).

Sources: Compose `SwitchTokens`, `CheckboxTokens`, `Switch.kt`; material-web `switch`; MCA
`Switch.md`.

## Slider

Library: QML `Slider`, web `.l-slider`, Go `kit.Slider`.

Today's slider is a 6 band with no handle. Material's has a tall thin handle, a gap on each side
of it, and a dot at the far end.

**Anatomy:** active track, handle, inactive track, stop indicator, and a value label while held.

| | XS | S | M | L | XL |
|---|---|---|---|---|---|
| Track height | 16 | 24 | 40 | 56 | 96 |
| Handle height | 44 | 44 | 44 | 68 | 108 |
| Outer corner | 8 | 8 | 12 | 16 | 28 |
| Icon inside the track, and its inset | none | none | 24, 6 | 24, 6 | 32, 8 |

| Part | Number |
|---|---|
| Handle width | 4; 2 while pressed or focused |
| Gap between the handle and each track | 6 |
| Track corner next to the handle | 2 |
| Stop indicator | 4 circle, centred on the track, 4 from its end |
| Ticks of a stepped slider | 4 circles, the same as the stop |
| Value label | `labelLarge`, 12 above the handle |

| Role | Enabled | Disabled |
|---|---|---|
| Active track, handle | `primary` | `onSurface` at 0.38 |
| Inactive track | `secondaryContainer` | `onSurface` at 0.12 |
| Stop and ticks, inactive side | `onSecondaryContainer` | `onSurface` at 0.38 |
| Ticks, active side | `onPrimary` | `inverseOnSurface` |
| Value label | `inverseSurface`, `inverseOnSurface` | |

**Ryoku uses XS.** In a setting row it is 44 tall and 200 wide with its value beside it as today,
so the label above the handle is not needed there. M with an inset icon suits volume and
brightness in quick settings.

**Behaviour:** pressing the track moves the handle there and starts a drag. The handle narrows to
2 while held; nothing else swells, and the fill follows the pointer with no spring. Arrow keys
step, Page Up and Page Down jump further, Home and End go to the ends. **Accessibility:** a named
slider with its value as text ("40 %"), and a focus ring around the handle.

**Mistakes:** a round knob; tracks that run under the handle; no stop dot; Lithic's wake.

Sources: Compose `SliderTokens`, `Slider.kt`; MCA `Slider.md` and its slider dimensions;
material-web `slider-*`.

## Stepper

**Material 3 has no stepper.** **Ryoku** composes one from published parts: a
[connected group](#connected-group-segmented) of XS height whose middle segment is the number.
Library: QML `Stepper`, web `.l-stepper`, Go `kit.Stepper`.

| Part | Built from | Numbers |
|---|---|---|
| Decrease, increase | tonal icon button, XS | 40 x 32 (wide), icon 20, outer corners full, inner 8, pressed 4 |
| Value | connected group middle segment | 32 tall, corners 8, at least 56 wide, 12 side padding, `labelLarge` with tabular figures |
| Gaps | connected group | 2 |
| Unit | supporting text | 4 after the group, `bodyMedium` `onSurfaceVariant` |

The value is `surfaceContainerHighest` with `onSurface` text. While it is edited it has a 2
`primary` outline drawn inside, as a focused text field does. At a bound, that side's button is
disabled and stays in place.

**Behaviour:** one Tab stop on the value, as a spin button. Up and Down step, Page Up and Page
Down step further, Home and End go to the bounds. Typing edits; Return or leaving commits a value
clamped to the range; Escape drops the edit. Holding a button repeats.

**Mistakes:** minus and plus floating with no container; a value that changes the group's width
as it counts.

## Text field

Library: QML `TextField`, web `.l-text-field`, Go `kit.TextField`. ChordField, PathField and
ColorField (`.l-chord-field`, `.l-path-field`, `.l-color-field`) use the same container.

**A text field is never a pill.** Its corner is 4.

**Anatomy:** container, optional leading icon, label, input, optional prefix and suffix, optional
trailing icon, indicator line or outline, supporting text.

| | Filled | Outlined |
|---|---|---|
| Height | 56 | 56; 48 dense |
| Minimum width | 280 | 280 |
| Corner | 4 at the top, 0 at the bottom | 4 |
| Side padding | 16; 12 beside an icon | same |
| Top and bottom padding | 8 with the label inside, 16 without | 16; 12 dense |
| Icons | 24, in a 48 target | same |
| Line | an indicator at the bottom: 1, then 2 on focus | an outline: 1, then 2 on focus |
| Label | `bodyLarge` at rest, `bodySmall` when raised | same; raised, it sits in a cut in the outline with 4 each side |
| Supporting text | `bodySmall`, 4 below, 16 in from the side | same |
| Prefix and suffix gap | 2 | 2 |

| Role | Rest | Hover | Focus | Error | Disabled |
|---|---|---|---|---|---|
| Container, filled | `surfaceContainerHighest` | same, 0.08 layer | same | same | `onSurface` at 0.04 |
| Indicator, filled | `onSurfaceVariant` | `onSurface` | `primary` | `error` | `onSurface` at 0.38 |
| Outline, outlined | `outline` | `onSurface` | `primary` | `error` | `onSurface` at 0.12 |
| Label | `onSurfaceVariant` | `onSurface` | `primary` | `error` | `onSurface` at 0.38 |
| Input | `onSurface` | `onSurface` | `onSurface` | `onSurface` | `onSurface` at 0.38 |
| Placeholder, icons, supporting text | `onSurfaceVariant` | same | same | trailing icon and supporting text `error` | `onSurface` at 0.38 |
| Caret | | | `primary` | `error` | |

**Ryoku uses outlined** everywhere, so fields look the same on any container tone:

| Place | Height | Label |
|---|---|---|
| A form or dialog | 56 | in the outline |
| Alone on a page, label above | 48 | Compose's *above* position, 4 under it |
| In a setting row | 36, 12 side padding, `bodyMedium` | none drawn; the row's title names it |

The 36 is material-web's published height for an outlined select in a table footer; its use in a
setting row is Ryoku's.

**Behaviour:** the label rises when the field has focus or text. Escape in a field that filters or
edits a value restores it; in a dialog it closes the dialog. Errors appear when the reader leaves
the field or submits, not on the first key, and replace the supporting text without moving the
layout.

**Accessibility:** the label is the accessible name; a placeholder is not. Supporting text and
errors are its description, and an error is announced.

**Mistakes:** a pill; a filled field with rounded bottom corners; a focus ring outside the
field in addition to its 2 outline; a label on a patch of the wrong container tone.

Sources: Compose `FilledTextFieldTokens`, `OutlinedTextFieldTokens`, `TextFieldDefaults.kt`;
material-web `filled-text-field`, `outlined-text-field`, `data-table`; MCA `TextField.md` and
`textfield/res/values/styles.xml` (dense: 13 above and below a 22 line).

## Search

Material: search bar, and a docked search view for results. Library: QML `Search`, web
`.l-search`, Go `kit.Search`.

Search is the one field that **is** a pill: its leading icon fills the curve, so the text starts
56 in.

| Search bar | |
|---|---|
| Height | 56 |
| Corner | full |
| Width | 360 to 720 |
| Container | `surfaceContainerHigh`; tokens give it level 3, Ryoku draws level 0 |
| Side padding, icon to text | 16, 16 |
| Icons | 24; leading `onSurface`, trailing `onSurfaceVariant` |
| Avatar | 30 |
| Text | `bodyLarge`; input `onSurface`, hint `onSurfaceVariant` |

| Results | Docked view | Contained view |
|---|---|---|
| Shape | one container, corner 28, header 56 | the bar stays a pill; results in their own container 2 below, corner 12 |
| Divider | 1 `outline` under the header | none |
| Height | 240 to two thirds of the window | same |

**Ryoku** uses the contained view for a page's search. In a sidebar narrower than 360 the bar is
as wide as the sidebar allows and 48 tall (not published), with 16 and 12 spaces so the text
still starts at 52.

**Behaviour:** typing filters at once. Down goes from the field to the results and Up comes back;
Return opens the first or chosen result; Escape clears the text, then closes. A clear button
(icon button S) appears with the first letter. **Accessibility:** a named search field; the count
of results is announced.

**Mistakes:** an outline on the bar; a search magnifier on an ordinary outlined field; square
results under a pill with no gap.

Sources: Compose `SearchBarTokens`, `SearchViewTokens`, `SearchBar.kt`; material-web
`search-bar`, `search-view`.

## Picker

Material: exposed dropdown menu, which is a read-only text field that opens a menu. Library: QML
`Picker`, web `.l-picker`, Go `kit.Picker`.

| Part | Numbers |
|---|---|
| Field | an outlined [text field](#text-field): 56 in a form, 48 alone, 36 in a row |
| Arrow | 24 (20 at 36 tall), `onSurfaceVariant`; turns half a circle when open |
| Menu | a [menu](#menu) 4 below the field (**Ryoku**), at least as wide as the field |
| Current choice | the selected menu item, with a leading check |

**Behaviour:** Space, Return, Down and Up open it with the current choice focused and in view.
Arrows move, typing jumps to a match, Return chooses, Escape closes and keeps the old value. Above
about 12 choices add a search field at the top of the menu (**Ryoku**). **Accessibility:** a
combo box named by its row or label, reporting whether it is expanded.

**Mistakes:** a pill with the value inside its curve; a menu that covers its own field; a
split button used as a picker.

Sources: MCA `Menu.md` (exposed dropdown), Compose `ExposedDropdownMenu.kt`.

## Menu

Library: QML `Menu`, web `.l-menu`, Go `kit.Menu`.

Material has two menus. The baseline one is a `surfaceContainer` sheet with corner 4 and square
48 rows. The newer vertical menu has a 16 container, soft items and optional groups.
**Ryoku uses the newer one.**

| Part | Newer vertical menu | Baseline, for reference |
|---|---|---|
| Container | `surfaceContainerLow`, corner 16, level 2; in the dark `surfaceContainerHigh` (**Ryoku**), so a menu is never darker than the card it opens over | `surfaceContainer`, corner 4, level 2 |
| Width | 112 to 280 | same |
| Window margin | 8 at the sides, 48 above and below | same |
| Padding around the items | 4 | 8 above and below |
| Item height | 44 | 48 |
| Item padding | 16 start, 10 end (mouse) | 12 |
| Icon | 20 | 24 |
| Icon to label | 12 | 12 |
| Label, supporting, trailing text | `labelLarge`, `bodyMedium`, `labelSmall` | `labelLarge` |
| Item corner | 4; the first item's top and the last item's bottom corners 12 | 0 |
| Selected item corner | 12 | 0 |
| Gap between groups | 2 | a divider |
| Group corner | 8; the outer ends of the first and last group 16 | none |
| Divider inside a group | 1 `outlineVariant`, inset 12, with 2 above and below | full width |
| Group label | `labelLarge`, at least 32 tall, 12 in | none |

| State | Container | Label | Icon and trailing text |
|---|---|---|---|
| Rest | none | `onSurface` | `onSurfaceVariant` |
| Hover, focus, pressed | a layer of `onSurface`, the item's corner | same | same |
| Selected | `tertiaryContainer` | `onTertiaryContainer` | `onTertiaryContainer` |
| Disabled | none | `onSurface` at 0.38 | `onSurface` at 0.38 |

The vibrant form (`tertiaryContainer` menu, `tertiary` selection) is not used. Menus are the one
place where selection is **tertiary**; lists and navigation use secondary.

**Behaviour:** it grows from its anchor, from 0.8 of its size, as it fades in, on the fast
spatial and effects springs. Down and Up move and wrap, Home and End jump, letters typed within
200 ms match a name, Right opens a submenu and Left closes it, Return and Space choose, Escape
closes and gives focus back to the opener. A menu that would leave the window flips, then scrolls.
Disabled items stay in view and the arrows skip them.

**Accessibility:** role menu with menu items, or checked items for choices. Shortcuts are part of
the item's description.

**Mistakes:** a full-width square highlight under a rounded container; items that touch the
container's edge; 8 px corners left over from Lithic's cut; a menu used as navigation.

Sources: Compose `SegmentedMenuTokens` and `StandardMenuTokens` (header `24.1.2`), `MenuTokens`,
`MenuDefaults.kt`, `Menu.kt`; material-web `menus`, `menus-standard`, `docs/components/menu.md`,
`menu/internal/menu.ts`.

## Popover

**Material has no popover.** Library: QML `Popover`, web `.l-popover`, Go `kit.Popover`.
**Ryoku** gives it the container that fits its content:

| Content | Container |
|---|---|
| Actions or choices | a [menu](#menu) |
| A short explanation, at most one action | a [rich tooltip](#tooltip) that stays until dismissed |
| Controls | `surfaceContainerLow`, corner 16, level 2, 16 padding, at most 360 wide |

It sits 4 from its anchor and 8 from the window's edge. It has no arrow. It opens like a menu,
closes on Escape or a press outside, and gives focus back.

## Tooltip

Library: QML `Tooltip`, web `.l-tooltip`, Go `kit.Tooltip`.

Today's tooltip is a pill with text from curve to curve. A plain tooltip has corner **4**.

| | Plain | Rich |
|---|---|---|
| Container | `inverseSurface` | `surfaceContainer`, level 2 |
| Corner | 4 | 12 |
| Padding | 8 at the sides, 4 above and below | 16 at the sides; the title's baseline 28 from the top; 16 under the text, and 8 under an action |
| Size | at least 40 x 24, at most 200 wide | at least 40 x 24, at most 320 wide |
| Title | none | `titleSmall`, `onSurfaceVariant` |
| Text | `bodySmall`, `inverseOnSurface` | `bodyMedium`, `onSurfaceVariant`, its first baseline 24 under the title |
| Action | none | `labelLarge`, `primary`, 36 tall |
| Gap to the anchor | 4 | 4 |

A caret (16 x 8) exists in Compose and is optional. Ryoku does not draw one.

**When:** plain names an icon button or shows a shortcut; it repeats no visible label. Rich
explains a term. The Hub shows no tooltips in Lithic ([Lithic components](../lithic/components.md));
in Material, icon-only buttons need one, because the icon is all the reader has.

**Behaviour:** after a rest (500 ms, **Ryoku**; no delay is published for a pointer), and at once
on keyboard focus. Compose hides a plain tooltip after 1500 ms; on a desktop it stays while the
pointer rests. Moving to a neighbour shows its tooltip without a new wait. Escape hides it. Plain
tooltips never take the pointer; rich ones can be entered.

**Accessibility:** the tooltip's text is the button's accessible name or description.

Sources: Compose `PlainTooltipTokens`, `RichTooltipTokens`, `Tooltip.kt`.

## Dialog

Material: basic dialog. Library: QML `Dialog` and `Confirm`, web `.l-dialog` and `.l-confirm`, Go
`kit.Dialog` and `kit.Confirm`.

| Part | Numbers |
|---|---|
| Container | `surfaceContainerHigh`, corner 28, level 3, no outline |
| Width | 280 to 560 |
| Padding | 24 on every side |
| Icon, optional | 24, `secondary`, centred, 16 below |
| Headline | `headlineSmall` (24/32), `onSurface`, 16 below; centred only under an icon |
| Text | `bodyMedium`, `onSurfaceVariant`, 24 below |
| Buttons | text buttons S, 8 apart, at the end; the confirming one last |
| Scrim | `scrim` at 0.32 |

A dialog that edits something may be wider than 560 and then uses a filled button for its verb
(**Ryoku**). Long content scrolls between 1 px dividers; the headline and buttons stay.

**Behaviour:** it opens and closes as [motion.md](motion.md) says; the scrim fades. Tab is trapped
inside. Focus starts on the least destructive action, or on the first field. Escape and a press on
the scrim cancel, except in a Confirm that destroys something, where only a button or Escape
answers. Focus returns to the opener. **Accessibility:** role dialog, or alert dialog for a
confirm, named by its headline and described by its text.

**Mistakes:** Lithic's 34 padding; a hairline around it; a close cross in a corner as well as a
Cancel; three buttons of equal weight; a title in the colour of the accent.

Sources: Compose `DialogTokens`, `ScrimTokens`, `AlertDialog.kt`; material-web
`docs/components/dialog.md`.

## Side sheet

Material: side sheet. Library: QML `Drawer`, web `.l-drawer`; Go has none.
In Material "drawer" means navigation; a Ryoku `Drawer` that holds a form or details is a side
sheet. For the folded sidebar see [Sidebar](#sidebar).

| | Standard (beside the page) | Modal (over the page) | Detached |
|---|---|---|---|
| Container | `surface`, level 0 | `surfaceContainerLow`, level 1 | either |
| Corner | 0 | 16 on the two corners facing the page | 16 on all four |
| Margin to the window | 0 | 0 | 16 |
| Scrim | none | `scrim` at 0.32 | as its kind |
| Divider to the page | 1 `outline`, optional | none | none |

| Part | Numbers |
|---|---|
| Width | 256 published; a maximum is not published. **Ryoku:** 256 to 400, and never over half the window |
| Headline | `titleLarge`, `onSurfaceVariant` |
| Content padding | 24 (**Ryoku**; not published) |
| Close | a standard icon button S at the end of the headline |

**Behaviour:** it slides from its edge on the default spatial spring; with reduced motion it
fades. A modal one traps Tab, closes on Escape or the scrim, and returns focus. A standard one
does neither and stays in the Tab order after the page.

**Mistakes:** rounding the corners against the window edge; Ryoku's 520 dialog width used for a
sheet of three fields.

Sources: material-web `sheet-side`, `sheet-floating`; MCA `SideSheet.md` and
`sidesheet/res/values/dimens.xml`; Compose `ScrimTokens`.

## Snackbar

Library: QML `Placard`, web `.l-placard`, Go `kit.Placard`.

Today's notice is a pill whose timer line cuts across its curve. A snackbar has corner **4** and
**no timer line**; Material publishes none.

| Part | Numbers |
|---|---|
| Container | `inverseSurface`, corner 4, level 3 |
| Height | at least 48 for one line, 68 for two |
| Width | at most 600 |
| Margin to the window | 12 in Compose, 8 in MCA; Ryoku 12 |
| Text | `bodyMedium`, `inverseOnSurface`, 16 from the start, 14 above and below |
| Action | a text button, `labelLarge`, `inversePrimary`, 8 from the end |
| Close, optional | a 24 icon, `inverseOnSurface` |

One short sentence, at most two lines, at most one action. It sits at the bottom, over the page
and not over its last control.

**Timing:** Compose shows one for 4 s (short), 10 s (long), or **until it is dismissed when it has
an action**, which is its default. Ryoku raises an Undo after every change (Lithic's
[Notices with Undo](../lithic/components.md#notices-with-undo)), so it departs from that on
purpose: 10 s with an Undo, 4 s without. The time stops while the pointer or the focus is on it.

**Queue:** Material shows one at a time. Ryoku stacks up to three in Lithic; in Material a new
notice replaces the one on screen, and a replaced Undo stays available where the setting is.

**Motion:** it fades in while growing from 0.8, on the fast springs.
**Accessibility:** a polite live region; it never takes focus; its action is reachable by
keyboard before it leaves.

**Mistakes:** the accent as its container; an icon and a title and a text; a drain line; a pill.

Sources: Compose `SnackbarTokens`, `Snackbar.kt`, `SnackbarHost.kt`; MCA `Snackbar.md`.

## Lists

Material: list items, and the Expressive segmented list. Library: QML `RowList` and `SettingRow`,
web `.l-row-list` and `.l-setting-row`, Go `kit.RowList` and `kit.SettingRow`. `Facts`
(`.l-facts`) uses the same rows without states.

**A row is never a pill.** Its largest corner is 16, at any height.

### Geometry of a row

| Part | Number |
|---|---|
| Minimum height, one, two, three lines | 56, 72, 88 |
| Side padding | 16 |
| Top and bottom padding | 10; 12 with a mouse, which Ryoku uses |
| Gap between leading, text and trailing | 12 |
| Leading icon | 24; Expressive 20. Ryoku 24 |
| Avatar | 40, full corner, `primaryContainer` with `onPrimaryContainer` |
| Image | 56 x 56, corner 8 |
| Divider, when used | 1 `outlineVariant`, inset 16 at both sides |

Leading and trailing parts are centred beside one or two lines and move to the top beside three,
or beside any text block taller than 60.

| Text | Type | Colour |
|---|---|---|
| Overline | `labelSmall` | `onSurfaceVariant` |
| Label | `bodyLarge` | `onSurface` |
| Supporting text | `bodyMedium` | `onSurfaceVariant` |
| Trailing text | `labelSmall` | `onSurfaceVariant` |
| Any, selected | | `onSecondaryContainer` |
| Any, disabled | | `onSurface` at 0.38 |

### Segmented list (settings groups)

A group is a stack of separate rows 2 apart, not rows in a box with lines between.

| Row | Corners, top | Corners, bottom |
|---|---|---|
| First | 16 | 4 |
| Middle | 4 | 4 |
| Last | 4 | 16 |
| Only | 16 | 16 |

| State of a pressable row | Corner, all four | Container |
|---|---|---|
| Rest | as above | `surfaceContainer` |
| Hover | 12 | a 0.08 layer |
| Focus | 16 | a 0.10 layer and the ring inside |
| Pressed | 16 | a 0.10 layer |
| Selected | 16 | `secondaryContainer` |
| Dragged | 16 | a 0.16 layer, level 4 |

The outer corners of the first and last row do not shrink below their rest size on hover. The
token names `surface` for the rows; the official sample overrides it, because **the row's tone
must differ from the page's** or the group disappears. On a `surface` page Ryoku uses
`surfaceContainer`; on any other page tone, the row goes at least one step away from it.

### Setting row

| Kind | Height | Trailing part |
|---|---|---|
| Title and switch | 56 | [switch](#switch); the row is the target |
| Title, detail and switch | 72 | same |
| Title and value that opens a page | 56 or 72 | `labelSmall` value, 24 chevron |
| Title and a compact control | 72 | slider 200 wide, picker 36, segmented XS, stepper 32; centred |
| Title over a wide control | content | the control under the text, 12 below, across the row |

A control takes at most half the row; past that it goes under the text. The "Changed" mark is a
[badge](#badge) dot of 6 in `primary` beside the title, and the reset is a standard icon button XS
(**Ryoku**). Its style key is `look.changed: "dot"`; the other styles write the word. Rows with a control do not change corner on hover unless the row itself is pressable.

**Behaviour:** one Tab stop for a list that selects, arrows to move, Home and End, Return to open,
Space to select. A settings group is not such a list: each control is its own Tab stop.
**Accessibility:** a list with items; the row's title names its control and the detail describes
it.

**Mistakes:** a full corner on a 56 row; a hairline between rows *and* a gap; lines that curl up
at the ends because they follow a pill; a card around a segmented list; section numbers in front
of titles; an accent bar beside the selected row.

Sources: Compose `ListTokens`, `ListItemDefaults.kt`, `SegmentedListItem` and its samples;
material-web `list`; MCA `List.md`.

## Disclosure

Material: expandable list item. Library: QML `Disclosure`, web `.l-disclosure`, Go
`kit.Disclosure`.

A 56 [list row](#lists) with a chevron at its end. Opened, its children are more rows of the same
segmented group, 2 apart.

| Part | Closed | Open |
|---|---|---|
| Chevron holder | no visible fill, full corner, 24 icon | `surfaceContainer`, full corner |
| Chevron | points down, `onSurface` | turned half a circle |
| The row's bottom corners | 16 if it is the last row | 4 |

On a `surfaceContainer` row the open holder is the row's own tone; Ryoku gives it
`surfaceContainerHighest`. The holder is 32 (**Ryoku**; not published). The height grows on the
default spatial spring, clipped, while the rows fade in; with reduced motion they appear at once.

**Accessibility:** a button that reports whether it is expanded. Closed content is out of the Tab
order.

Sources: material-web `list-expand`; Compose `ListTokens`; MCA `List.md`.

## Card

Library: QML `Slab`, web `.l-slab`, Go `kit.Slab`.

| | Filled | Elevated | Outlined |
|---|---|---|---|
| Container | `surfaceContainerHighest` | `surfaceContainerLow` | `surface` |
| Outline | none | none | 1 `outlineVariant`; `onSurface` on focus |
| Corner | 12 | 12 | 12 |
| Level: rest, hover, dragged | 0, 1, 3 | 1, 2, 4 | 0, 1, 3 |
| Icon | 24 `primary` | same | same |

Content padding is 16 (**Ryoku**; the tokens state none). Cards are 8 apart.

**When:** a card is one thing: a wallpaper, an app, a device, a reading. A group of settings is a
[segmented list](#segmented-list-settings-groups), not a card with rows in it. Filled is the
default on a `surface` page; outlined when cards sit on a tinted tone; elevated only over a
picture.

**Behaviour:** a card that opens something is one button with one state layer, and its corner does
not change. Buttons inside it are separate targets. **Accessibility:** a pressable card has one
name, its title.

**Mistakes:** a card in a card; an outline on a filled card; registration crosses or corner ticks;
hatching behind its picture; a larger corner than 12 because the card is large.

Sources: Compose `FilledCardTokens`, `ElevatedCardTokens`, `OutlinedCardTokens`; material-web
`filled-card`; MCA `Card.md`.

## Pane, section and header

Material publishes no "pane", "section" or "page header" part. Structure and margins are
[layout.md](layout.md)'s; these are the shapes **Ryoku** draws with published roles and type.

| Ryoku part | Material form |
|---|---|
| Pane (`Pane`, `.l-pane`, `kit.Pane`) | `surface`, no outline. A pane that floats in the window frame has corner 16; one that meets the window's edge has none. |
| Section (`Section`, `.l-section`, `kit.Section`) | a `titleSmall` line in `primary`, 16 in, 24 above and 8 below. No rule, number or gloss. |
| Header (`Header`, `.l-header`, `kit.Header`) | `headlineMedium` title in `onSurface`, one `bodyLarge` line in `onSurfaceVariant`, actions at the end. |
| GroupHeader (`GroupHeader`, `.l-group-header`, `kit.GroupHeader`) | `labelLarge`, `onSurfaceVariant`, 16 in. |

A header is text on the page. It has no masthead line, no `§` number, no ruler, no spec strip and
no watermark. A count that matters is one sentence of supporting text.

## Chips

Library: QML `Filters`, web `.l-filters`, Go `kit.Filters`.

| Part | Number |
|---|---|
| Height | 32 |
| Corner, rest | 12 |
| Corner, pressed | 8 |
| Corner, selected | full |
| Label | `labelLarge` |
| Side padding | 16; 8 on a side with an icon |
| Icon | 18; avatar 24, full corner, 4 from the start |
| Icon to label | 8 |
| Outline | 1 `outlineVariant`; none when selected |
| Between chips | 8 |

The older baseline chip has corner 8 in every state. Ryoku uses the Expressive corners above.

| State | Container | Label, icon |
|---|---|---|
| Unselected | none | `onSurfaceVariant` |
| Selected | `secondaryContainer` | `onSecondaryContainer` |
| Disabled | outline `onSurface` at 0.10; selected, `onSurface` at 0.12 | `onSurface` at 0.38 |

A selected filter chip shows a check at its start; the chip grows to make room for it. A count
follows the label in the same type with a space, not in a badge.

| Kind | Job |
|---|---|
| Filter | narrow a list; several can be on |
| Input | a thing the reader entered, with a remove button at its end |
| Assist, suggestion | not used; a [button](#button) XS does it |

**Behaviour:** the set is one Tab stop; Left, Right, Home and End move, Space or Return toggles,
Delete removes an input chip. Chips wrap to a second line before they scroll.
**Accessibility:** a named group; each chip is a toggle button or option that reports its state.

**Mistakes:** chips for one choice of three (a connected group does it); chips as buttons; a
pill at rest, which says "selected".

Sources: Compose `ChipsTokens`, `FilterChipTokens`, `InputChipTokens`, `Chip.kt`; material-web
`filter-chip`, `chips/internal/chip-set.ts`; MCA `Chip.md`.

## Tabs

Library: QML `Tabs`, web `.l-tabs`, Go `kit.Tabs`.

| | Primary | Secondary |
|---|---|---|
| Use | the main views of a page | views inside one of those |
| Height | 48; 64 with icon over label | 48 |
| Label | `titleSmall` | `titleSmall` |
| Text padding | 16 each side | 16 each side |
| Icon | 24 | 24, 8 before the label |
| Indicator | 3 tall, top corners 3, as wide as the content and at least 24 | 2 tall, square, as wide as the tab |
| Active label, icon | `primary` | `onSurface` |
| Indicator colour | `primary` | `primary` |
| Inactive | `onSurfaceVariant`, `onSurface` on hover | same |
| Container, corner | `surface`, 0 | same |
| Divider | 1 `outlineVariant`, full width, at the bottom | same |

A scrolling bar gives each tab at least 90 and starts 52 in (Compose).

**Behaviour:** the indicator slides and changes width on the default spatial spring; the labels
only change colour. Left and Right move and wrap, Home and End jump. material-web moves focus and
waits for Return unless `auto-activate` is set; **Ryoku** activates as focus moves, since its
views open at once. The state layer fills the tab's rectangle and the focus ring is drawn inside.

**Accessibility:** a tab list, tabs, and panels named by their tab.

**Mistakes:** a pill behind the active tab; tabs for two or three modes of one picture (use a
connected group); a page's only navigation.

Sources: Compose `PrimaryNavigationTabTokens`, `SecondaryNavigationTabTokens`, `Tab.kt`,
`TabRow.kt`; material-web `primary-navigation-tab`, `secondary-navigation-tab`,
`tabs/internal/tabs.ts`; MCA `Tabs.md`.

## Navigation rail

Library: QML `Rail`, web `.l-rail`, Go `kit.Rail`.

| Collapsed | |
|---|---|
| Width | 96; narrow 80 |
| Container | `surface`, level 0, corner 0 |
| Top space | 44 |
| Header to the first item | at least 40 |
| Item height | 64; short 56 |
| Between items | 4 |
| Item padding | 6 above and below |
| Active indicator | 56 x 32, full corner, `secondaryContainer` |
| Icon | 24; active `onSecondaryContainer`, filled; inactive `onSurfaceVariant` |
| Icon to label | 4 |
| Label | `labelMedium`; active **`secondary`**, inactive `onSurfaceVariant` |

Three to seven destinations. Every one has a label, always shown. The indicator and the state
layer are behind the icon only, not the label.

**Behaviour:** the indicator grows from the middle of the new item as it fades in; it does not
travel down the rail. One Tab stop, Up and Down move, Return opens. **Accessibility:** a
navigation landmark; the current page is marked as current.

**Mistakes:** the old 80 rail with 12 gaps; a tile behind icon and label; an accent bar at the
window's edge.

Sources: Compose `NavigationRailCollapsedTokens`, `NavigationRailVerticalItemTokens`,
`NavigationRailBaselineItemTokens`, `NavigationRailColorTokens`; material-web `nav-rail*`; MCA
`NavigationRail.md`.

## Sidebar

Hub: `ryoku/hub/quickshell/components/nav/NavRow.qml`. Material's navigation drawer is deprecated in
favour of the **expanded navigation rail**. The Hub's sidebar is a settings index, so it takes the
form of Android 16 Settings instead: [segmented list](#segmented-list-settings-groups) rows, each
category with an icon circle in the reader's colours.

| Part | Android 16 Settings | Ryoku's sidebar |
|---|---|---|
| Width | the window's first pane | 272 |
| Behind the rows | `surfaceContainer` | `surface`, the page's own plane |
| Rows | `surfaceBright` | `surfaceContainer` (`rowPlane`) |
| Top row height | 72 minimum | 52 (`navHeightTop`), 2 apart |
| Subpage row | none | 40 (`navHeight`), 2 apart, no circle |
| Corners | 20 outside, 4 inside | 16 outside (`corner.row`), 4 inside (`rowInner`) |
| Icon | a 40 circle with a 24 glyph | a 36 circle with a 20 glyph (`navPlaque`, `navPlaqueIcon`) |
| Icon colours | a fixed hue for each category | `secondaryContainer` with `onSecondaryContainer`; the open one `primary` with `onPrimary` |
| Selected | `surfaceContainer`, corner 28, emphasized title | `secondaryContainer`, corner 16, DemiBold title, filled glyph |
| Folder | none | a 24 chevron in a 32 circle that fills with `field` while open |

Three departures, all for the owner. The page and the sidebar share the darker `surface`, and the
rows step up from it, as the Android rows step up from theirs. The 16 corner matches the Hub's
own groups. And the circles take the reader's colours, smaller than Android's: fixed pastels on
scalloped shapes ignored the wallpaper and read as a toy beside the rest of a desktop, which
Linux shells on Material (end-4, Dux Shell, Caelestia) colour from the theme.

The rows of one folder form a group: the first and last take the outside corner, the rest the
inside one, and hover, press and focus morph the corner as in the
[segmented list](#segmented-list-settings-groups). The ripple starts where the pointer pressed.
A subpage starts at the parent's label. Numbers, kanji, guide lines and the sliding mark are
Lithic's and are not drawn.

**Below the width where the sidebar fits** it becomes modal: over a 0.32 scrim, closed by Escape
or by choosing a page.

**Behaviour:** one Tab stop, Up and Down move, Right opens a folder and Left closes it. A folder
opens on the style's curve.
**Accessibility:** a navigation landmark holding a tree, the current page marked.

**Mistakes:** grey icons with no circle; a hue of its own for each category; a shaped or pale
badge; the accent on a circle that is not the open one; tree lines; a label that takes the accent
and loses its selection.

Sources: AOSP Settings and `SettingsLib` (`settingslib_preference_*`, homepage icon
resources; branch in [sources.md](sources.md)); Compose `NavigationRailExpandedTokens`; MCA `NavigationRail.md`.

## Badge

Library: QML `Notch`, web `.l-notch`, Go `kit.Notch`. Lithic's notch is a triangle cut into a
corner; **in Material it is a round badge** and nothing else.

| | Small | Large |
|---|---|---|
| Size | 6 circle | 16 tall, at least 16 wide |
| Corner | full | full |
| Text | none | `labelSmall`, 4 each side, up to 3 digits and a plus |
| Place | its start 6 in from the icon's end, at its top | its start 12 in from the icon's end, its bottom 14 under the icon's top |
| Colour | `error` | `error`, `onError` |

It sits on an icon, and over the corner of an icon button's *glyph*, never on the button's round
edge. `error` is the published colour for any badge; **Ryoku** uses it for what needs the reader,
and `primary` for a plain count or a "new" dot.

**Accessibility:** the count is in the icon's name ("Updates, 3 waiting"). A badge takes no focus.

Sources: Compose `BadgeTokens`, `Badge.kt`; MCA `BadgeDrawable.md`.

## Progress

Library: QML `BladeProgress`, web `.l-blade-progress`, Go `kit.BladeProgress`. A meter
(`BladeMeter`) is the determinate linear form with no wave.

### Linear

| | Flat | Wavy |
|---|---|---|
| Thickness | 4 | 4 |
| Overall height | 4 | 10 |
| Ends | round | round |
| Gap between active and track | 4 | 4 |
| Stop dot | 4, `primary`, at the end of the track | same |
| Amplitude | 0 | 3 |
| Wavelength | none | 40; 20 when indeterminate |
| Width | 240 by default; fills its row | same |

The thick form is 8, with a wave 14 high and the stop 2 from the end.

### Circular

| | Flat | Wavy | Small | Extra small |
|---|---|---|---|---|
| Size | 40 | 48 | 28 | 20 |
| Thickness | 4 | 4 | 3 | 2.5 |
| Gap | 4 | 4 | 3 | 2 |
| Amplitude, wavelength | 0 | 1.6, 15 | 0 | 0 |

Small and extra small are MCA's styles and are the ones for a button or a row.

**Colour:** active `primary`, track `secondaryContainer`. On a `secondaryContainer` plane the
track disappears; use `surfaceContainerHighest` there (**Ryoku**).

**Wave or flat:** wavy for one long task the reader is watching, such as an update; flat for
everything in a row, a meter, or more than one on a page. A determinate wave is flat up to 10 %
and from 95 %, and its amplitude takes 500 ms to change. With reduced motion it is flat.

**Accessibility:** a named progress bar with its value, or no value while the amount is unknown.

**Mistakes:** a cut or bladed leading edge; the active bar lying on the track with no gap; a wave
on a meter that never finishes.

Sources: Compose `ProgressIndicatorTokens`, `LinearProgressIndicatorTokens`,
`CircularProgressIndicatorTokens`, `WavyProgressIndicator.kt`, `ProgressIndicator.kt`;
material-web `progress-indicator*`; MCA `progressindicator/res/values/`.

## Loading

Material: loading indicator. Library: QML `Working`, web `.l-working`, Go `kit.Working`.

| | Plain | Contained |
|---|---|---|
| Container | 48, none drawn | 48, full corner, `primaryContainer` |
| Shape | 38, `primary` | 38, `onPrimaryContainer` |

A single shape that turns and morphs through a set of seven, one every 650 ms, with a full turn
every 4666 ms. It replaces the indeterminate ring for waits of up to about five seconds. Longer
work says how far it has got with [progress](#progress).

`Working` is 20 by default today, smaller than anything published for this part. **In a button
or a row, draw the extra small circular indicator (20) instead**; use the loading shape from 48.

With reduced motion it holds one shape and fades slowly. **Accessibility:** the region it stands
for is marked busy; the indicator is named by what it waits for.

Sources: Compose `LoadingIndicatorTokens`, `LoadingIndicator.kt`; MCA `LoadingIndicator.md`.

## Scrollbar

Library: QML `ScrollRail`, web `.l-scroll`, Go `kit.ScrollRail`. Compose publishes one.

| | With a pointer | Touch only |
|---|---|---|
| Thumb | 8 thick, full corner, at least 24 long | 4 thick |
| Inset | 2 from the ends and from the edge | 2 |
| Colour | `outline` at 0.70 | `outline` at 0.70 |
| Hover, dragged | 0.80, 0.95 | none |
| Track | none drawn | none |
| Hides | 400 ms after scrolling stops, over 250 ms | same |

**Ryoku** keeps it faintly visible while the pointer is over the scrolling area, so it can be
found. It overlays the page and never covers a control: the page leaves 12 at that side.
A press on the empty track pages towards the pointer.

**Mistakes:** today's 3 thumb, which is too thin to grab; a track with ticks; a thumb in `primary`.

Sources: Compose `InteractiveScrollbar.kt` (pointer), `Scrollbar.kt` (touch).

## Focus ring

Library: QML `FocusRing`, web `.l-focus-ring`, Go `kit.FocusRing`.

| | Outside | Inside |
|---|---|---|
| Thickness | 3 | 3 |
| Offset | 2 outside the part | 3 inside its edge |
| Colour | `secondary` | `secondary` |
| Corner | the part's live corner + 2 | the part's live corner - 3, at least 0 |
| Used on | buttons, icon buttons, chips, cards, search, switch, slider handle | list rows, menu items, tabs, navigation items |

material-web grows it to 8 and back to 3 over 600 ms as it appears. Ryoku draws it at 3 from the
start (**Ryoku**): a keyboard walk through 50 rows should not pulse. The ring shows for keyboard
focus only, with the 0.10 layer under it. Text fields show focus with their own outline.

Compose's default is the layer alone, which is hard to see on a monitor across a desk.

Sources: material-web `md-sys-state-focus-indicator` and each part's `focus-indicator-*` tokens;
Compose `*Tokens.FocusIndicatorColor`.

## Divider

1 thick, `outlineVariant`, square ends, full width or inset 16 (Compose `DividerTokens`).
Use space or tone first. A segmented list, a card and a header need none. It is never the edge of
a control, never in the accent, and never ends in a curl, a tick or a cross.

## Parts Material does not publish

All numbers here are **Ryoku's**, built from published roles and corners.

| Part | Form |
|---|---|
| ColorSwatch | a circle 32 (40 in a picker), 1 `outlineVariant` inside its edge. Chosen: a 3 `primary` ring 2 outside and a 18 check in black or white, whichever reads. Transparency shows as a plain two-tone checker **clipped to the circle**. No hatching, and never an oval: width equals height. |
| Skeleton | blocks in `surfaceContainerHighest` in the shape of what is coming: text 12 tall with corner 4, an image with corner 8, an avatar as a circle. One slow fade for the whole block; still under reduced motion. Only for waits longer than 300 ms. |
| Empty | a 48 icon in `onSurfaceVariant`, `titleMedium` and one `bodyMedium` line, 16 and 4 apart, centred, at most 420 wide, then one tonal button 24 below. No frame around the icon. |
| ChordField | an outlined field whose value is one XS key per token: `surfaceContainerHighest`, corner 4, 24 tall, 8 side padding, `labelLarge`. |
| Tablet, Claim, Facts | [list rows](#lists); the state is a word in its role's colour with a 20 icon, not a mineral flake. |
| EngravedChart | a 2 line in `primary` over a 0.12 fill. No hatching and no tick baseline. |

## What is checked, and what is not

The numbers marked published were read from the files named in each section. They have not been
compared with a rendered Android screen. The QML library draws its parts from `style.json`; how
far Go and the web are is in [styles.md](../lithic/styles.md#where-each-stack-stands).
