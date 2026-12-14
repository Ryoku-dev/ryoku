# Motion

Exact durations and curves, and what moves in each part. "Docs" is Microsoft's motion pages;
code paths are in microsoft-ui-xaml. Each table names its source.

## Durations and curves

Source: `src/controls/dev/CommonStyles/Common_themeresources_any.xaml`.

| Name | Value | Use |
|---|---|---|
| `ControlFasterAnimationDuration` | 83 ms | fill changes, fades |
| `ControlFastAnimationDuration` | 167 ms | small moves, anything leaving |
| `ControlNormalAnimationDuration` | 250 ms | anything arriving |
| `ControlFastAnimationAfterDuration` | 168 ms | a step that waits for 167 to end |
| `ControlFastOutSlowInKeySpline` | 0, 0, 0, 1 | the standard curve |

**There is no "slow" control duration.** The three above are the whole set. 333 ms exists in
the docs and in single templates, for long distances such as an expander.

Five curves, as the two control points of a cubic Bezier:

| Curve | Value | Source | Use |
|---|---|---|---|
| fast out, slow in | 0, 0, 0, 1 | resource above | arriving, and the default for everything |
| slow out, fast in | 1, 0, 1, 1 | docs `design/motion/timing-and-easing.md` | leaving on its own path |
| point to point | 0.55, 0.55, 0, 1 | docs `design/signature-experiences/motion.md` | something already on screen that moves |
| stretch out | 0.9, 0.1, 1, 0.2 | `NavigationView/NavigationView.cpp` | the first third of the selection pill |
| settle | 0.1, 0.9, 0.2, 1 | the same, and the pane | the pill's landing, the pane, a page |

Fades are linear.

### The docs' own table

Docs: `design/signature-experiences/motion.md`.

| Purpose | Curve | Duration |
|---|---|---|
| arriving | 0, 0, 0, 1 | 167, 250 or 333 |
| moving while on screen | 0.55, 0.55, 0, 1 | 167, 250 or 333 |
| leaving quickly, always with a fade | 0, 0, 0, 1 | 167 |
| leaving gently | 1, 0, 1, 1 | 167 |
| a change with no movement | linear | 83 |

Pick by distance: 167 inside a control, 250 for a surface, 333 across a page.

## Five rules

1. Leaving is shorter than arriving, and needs no movement.
2. Things land softly and never overshoot. Windows 11 has no springs in its controls.
3. Input is never late. The state changes at once; only its drawing takes time.
4. A new action replaces an unfinished one. It does not queue.
5. Nothing moves at rest, except an indeterminate progress part.

## Controls

| Part | What moves | Time | Curve |
|---|---|---|---|
| button, row, card | fill | 83 | linear |
| button | outline, text | 0 | at once |
| switch | knob size (12, 14, 17 by 14) | 83 | 0, 0, 0, 1 |
| switch | track colours, on and off | 83 | linear |
| switch | knob travel of 20 | not published; Ryoku 167 | 0, 0, 0, 1 |
| check box | the check draws itself | not given as a number; Ryoku 167 | 0, 0, 0, 1 |
| radio | dot size, on hover and press | 250 | 0, 0, 0, 1 |
| radio | dot when an empty one is pressed, 4 to 10 | 167 | 0, 0, 0, 1 |
| slider | accent dot, hover and press | 250 | 0, 0, 0, 1 |
| slider | accent dot, back to rest | 167 | 0, 0, 0, 1 |
| text field | accent line | 0 | at once |
| combo box, list pill | height while pressed | 167 | 0, 0, 0, 1 |
| segmented, selector bar | mark width 4 to 16, and its fade | 167 | 0, 0, 0, 1 |
| segmented | text scale to 0.96 while pressed | 167 | 0, 0, 0, 1 |
| progress bar | colour to paused or failed | 167 | linear |
| focus rings | nothing | 0 | at once |

The switch's knob travel uses a theme animation whose time comes from Windows itself and is
not in the source. The check is a Lottie animation.

The segmented control and the selector bar do **not** slide one mark from item to item. Each
item grows its own from the middle while the old one leaves.

## The navigation pill

Source: `NavigationView/NavigationView.cpp`, `AnimateSelectionChanged()` and
`PlayIndicatorAnimations()`.

The 3 by 16 pill stretches from the old item to the new one and then gathers itself.

| Time | What happens | Curve |
|---|---|---|
| 0 | the pill is 16 high at the old item | |
| 0 to 200 ms | its leading end runs to the new item; the other end stays | 0.9, 0.1, 1, 0.2 |
| 200 ms | it reaches from the old item to the new one: the distance plus 16 | |
| 200 to 600 ms | the trailing end catches up | 0.1, 0.9, 0.2, 1 |
| 600 ms | it is 16 high at the new item | |

WinUI does this with two pills that each scale about one end, swapping at a third of the time,
because the two items own separate elements. With one shape, moving its two ends as above
draws the same picture. [working.md](working.md) has it in QML and for the web.

Between two levels of the tree there is no line to travel: the old pill shrinks to nothing and
the new one grows from nothing, each over 600 ms from the end nearest the other.

A new choice during the run puts the old one at its end at once and starts from there.

On a horizontal bar the same thing runs sideways.

## Surfaces

### Menu, flyout and submenu

Source: `src/dxaml/xcp/dxaml/lib/MenuFlyout_Partial.cpp`, `LayoutTransition_partial.cpp`.

| | Opening | Closing |
|---|---|---|
| movement | unrolls from its button: shown from half its height to full, the content sliding with it | none |
| time | 250 ms | 83 ms |
| curve | 0, 0, 0, 1 | linear |
| opacity | full from the first frame | 1 to 0 |

The menu does not fade in. Its edge by the button stays still, the far edge moves, and the
content is clipped to the growing surface. A menu that opens upwards mirrors this.

### Combo box list

Source: the same, `SplitOpen` and `SplitClose`. The list opens both ways from the row that
covers the field, over 250 ms with 0, 0, 0, 1. It closes towards that row in 167 ms and fades
in the last 83 ms.

### Tooltip

A fade in and out. Windows sets its time and the source does not give it. Ryoku: 167 ms in,
83 ms out, linear.

### Teaching tip

Source: `TeachingTip/TeachingTip.h`. It scales from its tail: 300 ms from almost nothing with
0.1, 0.9, 0.2, 1, and back in 200 ms with 0.7, 0, 1, 0.5.

### Dialog

Source: `CommonStyles/ContentDialog_themeresources.xaml`.

| | Opening | Closing |
|---|---|---|
| scale | **1.05 to 1**, 250 ms, 0, 0, 0, 1 | 1 to 1.05, 167 ms, 0, 0, 0, 1 |
| opacity | 0 to 1, 83 ms, linear | 1 to 0, 83 ms, linear |
| smoke | fades with it, 83 ms | 83 ms |

A dialog comes from slightly larger and settles down onto the page. Most systems grow a dialog
from smaller; Windows does the opposite.

### Navigation pane

Source: `NavigationView/NavigationView_themeresources.xaml`. It opens in 350 ms and closes in
120 ms, both with 0.1, 0.9, 0.2, 1. Labels fade in from 100 to 200 ms.

### Drawer

Source: React `react-drawer`. It slides its own width with a fade: 250 ms small, 300 ms
medium, 400 ms large, 500 ms full. In with 0, 0, 0, 1; out with 0.8, 0, 0.78, 1 at the same
time. Ryoku: 250 ms in and 167 ms out, so that leaving is shorter, as everywhere in WinUI.

### Placard

React's toast expands and then fades, with React's own timings. Ryoku: it rises 24 px with a
fade in 250 ms, 0, 0, 0, 1, and leaves in 167 ms with a fade. A pile closes its gap in 167 ms.

## Disclosure

Source: `Expander/Expander.xaml`, toolkit `SettingsExpander.xaml`.

| | Opening | Closing |
|---|---|---|
| content | slides down from behind the header by its full height | slides back up |
| time | 333 ms | 167 ms |
| curve | 0, 0, 0, 1 | 1, 1, 0, 1 |
| chevron | turns half a circle with it | turns back |

The content is clipped at the header's lower edge and does not fade. What is below the expander
moves with the content's edge, not in one jump. The chevron is an animated icon whose own time
is not published.

## Pages

Source for the numbers: `src/dxaml/phone/lib/` (the navigation transitions). Docs:
`develop/motion/page-transitions.md`.

| Going | Old page | New page |
|---|---|---|
| to another place in the navigation (page refresh, the default) | fades out in 150 ms, 0.7, 0, 1, 0.5 | at 150 ms appears 140 px low and rises for 300 ms, 0.1, 0.9, 0.2, 1 |
| back, the same way | drops 140 px in 150 ms, then hides | fades in over 300 ms, 0.1, 0.9, 0.2, 1 |
| deeper (drill in) | grows to 1.04 and fades in 100 ms | at 100 ms grows from 0.94: 783 ms, 0.1, 0.9, 0.2, 1; fades in over 333 ms, 0.17, 0.17, 0, 1 |
| back up (drill out) | fades in 100 ms | settles in 333 ms, 0.12, 0, 0, 1 |
| to a sibling, sideways | leaves 150 px in 150 ms, 0.7, 0, 1, 0.5 | arrives from 200 px in 300 ms, 0.1, 0.9, 0.2, 1 |

The old page is gone before the new one starts, so two pages never overlap. Only the content
moves; the base and the navigation stay still. In a settings window the first row covers nearly
everything.

Cards arriving on a page slide up 50 px together in the toolkit's example. Do not stagger them.

### Connected animation

One element that exists on both pages, such as a picture or a title, flies from its old place
to its new one (`src/dxaml/xcp/dxaml/lib/ConnectedAnimation*`, docs
`develop/motion/connected-animation.md`).

| Kind | Time | Curve | Use |
|---|---|---|---|
| gravity | 300 ms | 0.8, 0, 0.2, 1, with a dip of 80 px, a scale to 1.1 and a shadow | forward |
| basic | 300 ms | 0.8, 0, 0.2, 1 | forward, without the lift |
| direct | 200 ms | 0.1, 0.9, 0.2, 1 | back |

The docs and the comment in the code say 150 ms for direct; the value in the code is 200.
Ryoku follows the code. Use at most one such element, two with a shared caption.

## Progress

| Part | Movement |
|---|---|
| progress bar, unknown length | two bars, 0.4 and 0.6 of the width, over a 2 s loop with 0.4, 0, 0.6, 1. The short one crosses from 0 to 1.5 s, the long one from 0.75 to 2 s |
| progress ring | 2 s loop: the arc turns 900 degrees while it grows from nothing to half the circle and shrinks again |
| progress bar, a new value | not published; Ryoku 250 ms, 0, 0, 0, 1 |
| skeleton | a band crosses in 3 s, or a pulse of 1 s (React) |

Stop the loop when the part is hidden or the window is not visible.

## Scroll bar

| Step | Wait | Time | Curve |
|---|---|---|---|
| widen, pointer on the bar | 400 ms | 167 ms | 0, 0, 0, 1 |
| narrow, pointer gone | 500 ms | 167 ms | 0, 0, 0, 1 |
| track and arrows fade | with it | 83 ms | linear |
| hide after scrolling | 2 s | 83 ms | linear |

## What Ryoku does not copy

| Windows or Lithic | In this style |
|---|---|
| reveal highlight, a light that follows the pointer | not drawn |
| Lithic's waking plaque, drawn blade, engraving and waiting seal | not drawn |
| parallax and pointer tilt | not used |
| React's 50 to 500 ms scale | only where WinUI has no part |

## Reduced motion

`theme.motion.reduce` makes `Lithic.duration()` return 0. Windows does the same with its
Animation effects setting. Then:

- pages, menus, dialogs, expanders and the pill appear in their final place at once;
- fills may still change, without a fade;
- an indeterminate bar or ring becomes still, with a word such as "Working";
- a skeleton stands still.

On the web also honour `prefers-reduced-motion: reduce`. Waits are not motion: a tooltip keeps
its 800 ms and a scroll bar its 400 ms.
