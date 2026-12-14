# Motion

Adwaita moves little. Washes fade quickly, small parts ease, and only a surface that arrives
from somewhere uses a spring. Much of it does not move at all. Durations are milliseconds.

Source: libadwaita 1.10.0 and GTK 4.24.2. A `.c` file is in `src/` of libadwaita, or
`gtk/` of GTK when its name starts with `gtk`.

## Curves

| Name | Curve | Used for |
|---|---|---|
| ease-out-quad | `cubic-bezier(0.25, 0.46, 0.45, 0.94)` | every wash, the focus ring, an expander's arrow |
| ease-out-cubic | 1 - (1 - t)³ | the switch, the revealer, the banner |
| ease | `cubic-bezier(0.25, 0.1, 0.25, 1)` | the toast, an entry row's title, a view's cross-fade |
| ease-in-out | CSS's own | the wash on a document tab |
| ease-in-out-sine | (1 - cos πt) / 2 | the spinner's arc |
| linear | | the scroll thumb's growth |

Source: `_common.scss`, `adw-easing.c`.

Ease-out-quad and ease-out-cubic are not Lithic's chisel curve. The difference is easy to
see on a switch, so take them from the table.

## Springs

libadwaita describes a spring by **damping ratio, mass and stiffness**. A ratio of 1 arrives
without overshoot; less than 1 passes the target and comes back. A spring also has:

- an **epsilon**, how near the target counts as arrived. The default is 0.001.
- a **clamp**. A clamped spring stops the first time it reaches the target.
- a **start speed**, so a swipe carries on at the finger's speed.

| What moves | Ratio | Mass | Stiffness | Epsilon | Takes | Clamped when |
|---|---:|---:|---:|---:|---|---|
| dialog | 0.62 | 1 | 500 | 0.01 | 332 in, 126 out | closing |
| bottom sheet | 0.8 | 1 | 400 | 0.0001 | 575 in, 209 out | closing, if it has no bottom bar |
| page push and pop | 1 | 1 | 1000 | 0.001 | 218 in, 292 back | going back |
| overlay sidebar | 1 | 0.5 | 500 | 0.001 | 218 in, 292 out | hiding |
| carousel | 1 | 0.5 | 500 | 0.001 | 292 | always |

Source: `adw-floating-sheet.c`, `adw-bottom-sheet.c`, `adw-navigation-view.c`,
`adw-overlay-split-view.c`, `adw-carousel.c`. The times come from running
`AdwSpringAnimation` itself, from rest over the whole distance.

Two things surprise here. An unclamped critical spring is **shorter** than a clamped one,
because libadwaita ends it when the envelope e^(-βt) falls below epsilon and then jumps
the last fraction. And a page going back takes longer than a page coming in, for the same
reason.

### The maths

With stiffness *k*, mass *m* and ratio *ζ*:

- natural frequency ω = √(k / m)
- decay β = ζω, which is damping / 2m with damping = 2ζ√(km)
- swing ω₁ = ω√(1 - ζ²)

For a move of *x₀* = from - to with start speed *v₀*:

- ζ < 1: x(t) = to + e^(-βt) · (x₀ cos ω₁t + ((βx₀ + v₀) / ω₁) sin ω₁t)
- ζ = 1: x(t) = to + e^(-βt) · (x₀ + (βx₀ + v₀)t)
- ends at t = -ln(epsilon) / β; clamped, at the first t within epsilon of the target

Source: `adw-spring-animation.c`, described here and not copied.

| t | dialog | bottom sheet | page | sidebar |
|---:|---:|---:|---:|---:|
| 25 | 0.1226 | 0.0955 | 0.1878 | 0.1878 |
| 50 | 0.3766 | 0.2909 | 0.4690 | 0.4690 |
| 75 | 0.6405 | 0.4982 | 0.6854 | 0.6854 |
| 100 | 0.8514 | 0.6759 | 0.8238 | 0.8238 |
| 150 | 1.0609 | 0.9028 | 0.9500 | 0.9500 |
| 200 | 1.0761 | 0.9934 | 0.9869 | 0.9869 |
| 250 | 1.0334 | 1.0147 | 1 | 1 |
| 300 | 1.0023 | 1.0122 | 1 | 1 |

These are libadwaita's own outputs. Test an implementation against them. The page and the
sidebar match because only k / m matters when the speed is zero.

A dialog passes its target by 8 percent of the move. Its move is a scale from 0.8 to 1, so
the card peaks at 1.017. That is the whole bounce: felt, hardly seen. Do not raise it.

## What moves

### Answers to the hand

| What | Time | Curve |
|---|---:|---|
| hover and pressed washes | 200 | ease-out-quad |
| focus ring in | 200 | ease-out-quad, from 4 further out and no width |
| focus ring out | 200 | ease-out-quad |
| switch knob | 100 | ease-out-cubic |
| chosen toggle | 200 | ease-out-quad, a cross-fade |
| menu item wash | **0** | |
| document tab wash | 150 | ease-in-out |
| scroll thumb growing | 200 | linear |

Hover in and hover out take the same time. Nothing sinks, scales or changes its corner on
press.

### Changes of state

| What | Time | Curve | What happens |
|---|---:|---|---|
| expander row | 250 | ease-out-cubic | rows reveal by height; the arrow turns over 200 |
| banner | 250 | ease-out-cubic | slides down, pushing the page |
| entry row title | 150 | ease | shrinks to the subtitle's size |
| view change | 200 | ease | a cross-fade, and only if the app turns it on |
| document tabs opening, closing, resizing | 200 | ease | the width grows or shrinks |
| document tabs reordering | 250 | ease | neighbours make way |
| window losing focus | 200 | ease-out | header and sidebar go quiet |

### Arrivals and departures

| What | In | Out |
|---|---|---|
| dialog | scale 0.8 to 1 with a fade, spring | the same back, clamped; the dimming follows |
| bottom sheet | rises from the edge, spring | the same back, clamped |
| toast | rises by its own height, 300 ease | fades and shrinks to 0.95, 300, ease then ease-out-cubic |
| submenu | slides in from the end inside the menu, 200 | back |
| toast after another | 500 | 300 |
| page | slides over the old one from the end | slides away to the end |
| overlay sidebar | slides from its edge while the page dims | back |

A new page covers the old one, which **stays still**. There is no parallax. The moving edge
carries a soft shade 56 wide, and the page under it dims.

## What does not move

- A popover, menu or dropdown list opening and closing.
- A tooltip.
- The choice in a sidebar or a list: the wash changes place, each end fading.
- A progress bar's own jumps.
- A badge appearing.
- Settings rows when a page opens. There is no stagger.

This is the biggest difference from Lithic, whose dropdown unfolds over 440. In Adwaita a
menu that is simply there is right.

## The spinner

| | Value |
|---|---|
| one turn | 1200, linear |
| whole loop | 53 turns, then it repeats without a seam |
| ring | the ink at 15% |
| arc, shortest and longest | 0.015π and 0.9π |
| arc grows over | 1.1π of the turn |
| arc shrinks over | 1.35π, overlapping by 0.7π |
| pause between | 0.9π |
| growth curve | ease-in-out-sine |

Source: `adw-spinner-paintable.c`. Frames run only while it is on screen.

## Scrolling and gestures

A thumb stays 2000 ms after the last scroll, then fades over 1000 (`gtkscrolledwindow.c`).
Content follows the finger one to one. A swipe that ends past half the way, or fast
enough, completes; otherwise it returns. Either way it keeps the finger's speed as the
spring's start speed.

## Interrupting

Start the new move from the **painted** value. A dialog closed halfway through opening
shrinks from where it is. A swipe hands its speed to the spring. A dialog's own spring
restarts with no speed, which shows as a small hesitation; Ryoku carries the speed over.

## Reduced motion

| What | With motion reduced in libadwaita | In Ryoku |
|---|---|---|
| dialog | a fade on a spring of ratio 1, no scale | appears at once |
| bottom sheet | a fade, ratio 1 | appears at once |
| page | a cross-fade | changes at once |
| washes, switch, revealer | GTK has a separate switch that ends all animation | change at once |
| spinner | no separate case in its source | a still arc with the same words |

Ryoku has one switch, `theme.motion.reduce`, and it ends every transition
([motion.md](../lithic/motion.md#reduced-motion)). Keep that behaviour in this style: the
state, the words and the toast's 5 seconds do not change. libadwaita also holds still for
250 ms while the light or dark mode changes (`adw-style-manager.c`), and Ryoku's palette
already snaps.

## Values for the style file

[`style.json`](style.json), `motion`, read on 2026-12-13. A menu, a dropdown and a tooltip
appear at once (0), and the switch (100), press and hover (200), disclosure (250) and tooltip
delay (500) are as above. These differ:

| Key | GNOME | File | Why |
|---|---|---|---|
| `dialogIn` | 332, a spring | 270 on `curveOpen`, which overshoots | a curve in place of the spring. `spring` in the file could name it; Adwaita's are 0, which means curves |
| `drawerIn`, `drawerOut` | 218, 292 | 250, 250 | one time for both |
| `placardIn`, `placardOut` | 300, 300 | 250, 200 | Ryoku's, shorter |
| `curveMove` | ease | ease out, cubic | one curve for what moves |
| `focusIn`, `focusOut` | 200 | 120, 100 | no key in a style file: Lithic's |
| `navigate` | 218 | 200 | no key in a style file: Lithic's |

For the dialog's own spring, use the helpers in [working.md](working.md#springs).
