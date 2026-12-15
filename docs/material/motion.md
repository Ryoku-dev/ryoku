# Material motion

How things move in Ryoku's Material style: which spring moves what, how long each change
takes, what must never bounce, and how to play the same spring in QML, C++, Gio and on the
web. Part sizes are in [components.md](components.md), corners in
[design.md](design.md#shape-morph).

Durations are milliseconds and distances are dp, which is one logical pixel on a Ryoku
screen. Numbers were read on 2026-12-13 from the commits listed under [Sources](#sources).
Every "measured" number comes from a program run for this page; see
[How this was checked](#how-this-was-checked).

## The short version

1. Material 3 moves with **springs**. A spring has a damping ratio, a stiffness and the
   speed it already has. It has no duration.
2. **Place, size, rotation and corner** use a *spatial* spring, which may pass its target.
   **Colour and opacity** use an *effects* spring, which never does.
3. **Fast** is for small parts, **default** for something that covers part of the window,
   **slow** for the whole window.
4. A new target takes over from the current position **and the current speed**.
5. Page and container transitions still use the **older curves and durations**. Google says
   they will move to springs later.
6. With reduced motion, the value lands at once. Nothing travels, scales, morphs or waves.

## The springs

| Scheme | Token | Damping | Stiffness | Settles to 1 px | Over this distance | Overshoot | Best single `cubic-bezier`, duration, worst error | `linear()` duration, 12 to 14 points, worst error |
|---|---|---:|---:|---:|---:|---:|---|---|
| standard | fast spatial | 0.9 | 1400 | 107 | 20 | 0.15 % | `.23,.11,.24,1` 150, 0.7 % | 224, 0.5 % |
| standard | default spatial | 0.9 | 700 | 215 | 360 | 0.15 % | `.23,.11,.24,1` 212, 0.7 % | 317, 0.6 % |
| standard | slow spatial | 0.9 | 300 | 506 | 1280 | 0.15 % | `.23,.11,.24,1` 323, 0.8 % | 484, 0.5 % |
| expressive | fast spatial | 0.6 | 800 | 185 | 20 | 9.48 % | `.29,.23,.21,1.44` 213, 1.7 % | 359, 0.5 % |
| expressive | default spatial | 0.8 | 380 | 398 | 360 | 1.52 % | `.24,.15,.20,1.19` 324, 1.0 % | 435, 0.5 % |
| expressive | slow spatial | 0.8 | 200 | 609 | 1280 | 1.52 % | `.24,.15,.20,1.19` 446, 1.0 % | 599, 0.5 % |
| both | fast effects | 1 | 3800 | 125 | 1/255 steps | 0 | `.23,.18,.15,1` 114, 1.1 % | 150, 0.6 % |
| both | default effects | 1 | 1600 | 193 | 1/255 steps | 0 | `.23,.18,.15,1` 175, 1.0 % | 231, 0.5 % |
| both | slow effects | 1 | 800 | 272 | 1/255 steps | 0 | `.23,.18,.15,1` 248, 1.0 % | 326, 0.5 % |

Damping and stiffness: Compose `tokens/StandardMotionTokens.kt` and
`tokens/ExpressiveMotionTokens.kt` (set 41.1.19). MDC `motion/res/values/tokens.xml` has the
same values. Everything to the right of stiffness is measured here.

The distances are ours, because a spring's time depends on how far it goes: 20 is a switch
handle's travel, 360 a side sheet, 1280 a window. Effects count as settled within one step
of an 8-bit colour. "Worst error" is the largest gap from the true spring, as a share of the
distance, at any moment.

Read three things from the table:

- **There are only four shapes.** The curve depends on the damping alone (0.6, 0.8, 0.9, 1).
  Stiffness only stretches time, by `1 / sqrt(stiffness)`. Four curves and nine durations
  cover everything.
- **Only expressive fast spatial visibly bounces.** Its overshoot is 1.9 px over a switch's
  20. The others pass by 1.5 % or less, which is still 5 px over 360 and 19 px over 1280.
- **90 % of the move is done early**: 83 to 91 for fast spatial, 129 to 153 for default,
  197 to 211 for slow. The rest is a quiet tail.

### Which scheme

Compose's `MaterialTheme` starts with the standard scheme and `MaterialExpressiveTheme` with
the expressive one (`MaterialTheme.kt`). The site recommends expressive for most products and
standard for utilitarian ones. A theme has one scheme at a time.

**Ryoku uses expressive**, which is what [style.json](style.json) holds, with three limits
that keep a dense window calm:

- **Fast spatial bounces only on a small mark**: a switch handle, a corner, a check, a
  segment's width. Never on a row, a field, a pane or anything that holds lines of text.
- **A panel attached to an edge is clamped at its open position.** Overshoot would show a
  gap between the panel and the window's edge.
- **A height that pushes other rows** (disclosure, list insert) is clamped too, so the rows
  below do not bob.

### Google's own curves for these springs

The site publishes one curve per token for tools that cannot run a spring, and says to use
the spring where possible. They are looser than they look:

| Token | Published curve | Duration | Worst error | Its peak |
|---|---|---:|---:|---:|
| expressive fast spatial | `.42,1.67,.21,.90` | 350 | 10.2 % | 9.2 % |
| expressive default spatial | `.38,1.21,.22,1` | 500 | 7.0 % | 1.4 % |
| expressive slow spatial | `.39,1.29,.35,.98` | 650 | 8.4 % | 1.9 % |
| standard fast spatial | `.27,1.06,.18,1` | 350 | 5.9 % | 0.1 % |
| standard default spatial | `.27,1.06,.18,1` | 500 | 5.8 % | 0.1 % |
| standard slow spatial | `.27,1.06,.18,1` | 750 | 6.0 % | 0.1 % |
| fast effects | `.31,.94,.34,1` | 150 | 7.4 % | 0 |
| default effects | `.34,.80,.34,1` | 200 | 5.9 % | 0 |
| slow effects | `.34,.88,.34,1` | 300 | 6.3 % | 0 |

Curves and durations: m3.material.io, motion, overview, specs. Errors and peaks measured.
They start faster than the spring, because a bezier with a high first handle leaves at full
speed and a spring starts from rest.

Each curve belongs to its own duration. The fast spatial curve stretched to 500 for a panel
is not the default spring: it bounces 9 % where the spring passes by 1.5 %.

Google's newest web code does neither. The button group in material-web's `labs/gb` plays
expressive fast spatial as a 21-point `linear()` over 350 (`_button-group-tokens.scss`),
which is within 2.2 % of the spring.

## The maths

Mass is 1. `z` is the damping ratio, `k` the stiffness, `T` the target, `x0` and `v0` the
position and speed at the moment the target changed, `t` seconds since then.

```text
w = sqrt(k)          e = x0 - T

Under-damped, z < 1
    s = z * w        d = w * sqrt(1 - z*z)        B = (v0 + s*e) / d
    x(t) = T + exp(-s*t) * (e*cos(d*t) + B*sin(d*t))
    v(t) =     exp(-s*t) * ((B*d - s*e)*cos(d*t) - (e*d + s*B)*sin(d*t))

Critically damped, z = 1
    B = v0 + w*e
    x(t) = T + (e + B*t) * exp(-w*t)
    v(t) =     (B - w*(e + B*t)) * exp(-w*t)

Overshoot from rest, z < 1
    share = exp(-pi * z / sqrt(1 - z*z))      at t = pi / d

Settle from rest to 0.1 % of the distance
    t = c / w        c = 10.15 (z .6)   8.48 (z .8)   8.38 (z .9)   9.24 (z 1)
```

- **The step is exact for any frame length**, so it gives the same path at 60 and 165 Hz and
  survives a dropped frame. Do not add `force * dt` in a loop.
- **Stop** when the distance is under half a pixel (0.002 for an opacity) and the speed is
  under that times `w`. Testing the distance alone stops a bouncy spring as it passes
  through the target.
- **Compose ends on its envelope, not on the curve**: it solves for when the decaying
  amplitude reaches a threshold (0.01 for a number, 1 for a pixel, 0.4 for a dp), then lands
  on the target. For the spatial springs above that is 5 to 70 ms later than the measured
  settle; for effects it is the same.
- **Tempo.** Slowing by a factor `m` is `t / m`, the same as `k / (m*m)` with `z` unchanged.

## The older curves and durations

Compose `tokens/MotionTokens.kt`; MDC and material-web have the same durations.

| | 1 | 2 | 3 | 4 |
|---|---:|---:|---:|---:|
| short | 50 | 100 | 150 | 200 |
| medium | 250 | 300 | 350 | 400 |
| long | 450 | 500 | 550 | 600 |
| extra long | 700 | 800 | 900 | 1000 |

| Curve | Control points | Use, and the duration the site pairs with it |
|---|---|---|
| emphasized | the two-part path below; `.2,0,0,1` as one curve | starts and ends on screen, 500 |
| emphasized decelerate | `.05,.7,.1,1` | enters, 400 |
| emphasized accelerate | `.3,0,.8,.15` | leaves for good, 200 |
| standard | `.2,0,0,1` | small or plain changes, 300 |
| standard decelerate | `0,0,0,1` | enters, 250 |
| standard accelerate | `.3,0,1,1` | leaves, 200 |
| legacy | `.4,0,.2,1` | Material 2, still inside some parts |
| legacy decelerate | `0,0,.2,1` | same |
| legacy accelerate | `.4,0,1,1` | same |
| linear | `0,0,1,1` | short fades, constant rotation |

The true emphasized curve is two cubics that meet at (0.1667, 0.4): slow away, then a long
settle. Compose and the web ship the single curve instead.

```text
M 0,0  C 0.05,0  0.133333,0.06  0.166666,0.4  C 0.208333,0.82  0.25,1  1,1
Qt bezierCurve: [0.05,0, 0.133333,0.06, 0.166666,0.4, 0.208333,0.82, 0.25,1, 1,1]
```

Source: MDC `motion/res/values/tokens.xml` and `docs/theming/Motion.md`.

**Use this set** for a page or container transition, a fade with a fixed window, an
indeterminate loop, and wherever a Google part still does (the tables below say). **Use
springs** for everything a pointer or key can interrupt.

Rules that go with it: an exit is shorter than its entrance, a larger area takes longer, and
something that will come back, such as a drawer, leaves on emphasized rather than accelerate.

## Transitions between views

Google publishes these patterns on the site (transitions, transition patterns) and their
numbers only in code. **Ryoku** is what our style does on a desktop window.

| Pattern | When | What moves | Numbers in Google's code | Ryoku |
|---|---|---|---|---|
| Container transform | a card or row opens into its detail | one container's bounds and corner go from opener to result, contents swap inside it | MDC: in 500, out 400, emphasized. See below | same, for an opener that stays visible |
| Forward and backward | deeper in a hierarchy, or back | both pages slide the same way along x | Compose: 20 % of the width on a spring (1, 400); fades 90 linear after 50. MDC shared axis: 30 dp, 450 emphasized, old fades out by 35 %, new fades in after | 30 dp and the MDC fades |
| Lateral | tabs, carousel, gallery: peers at one level | pages slide together, a full width | no fade and no parallax. Duration not published | default spatial spring |
| Top level | between rail or sidebar destinations | old fades out, then new fades in. Never a slide | Compose: out 90 linear, in 210 linear after 90, new grows from 0.8, old to 1.05. MDC fade through: 450 emphasized, new from 0.92 | 90 then 210, new from 0.92, nothing scales out |
| Enter and exit | a part joins or leaves the page | grows or slides from the nearest edge | MDC fade: in 400 emphasized decelerate from 0.8 with the fade done by 30 %; out 150 emphasized accelerate, fade only | per part, below |
| Skeleton | a load longer than a moment | a faint pulse from top left to bottom right, then content fades in over it | not published | one slow fade of the whole block, then content on fast effects |

Rules from the site's applying transitions page:

- Fade the old out completely before the new fades in. A slow cross-fade shows two pages
  at once.
- Everything moves in one direction, and the frame around it stays still.
- Do not fade a sheet that is sliding.
- Common transitions do not bounce.
- No transition is also right, when speed is the point, such as a menu in a work tool.

### Container transform in detail

MDC `transition/MaterialContainerTransform.java`. Windows are shares of the whole duration;
each runs 0 to 1 inside its window.

| Track | Opening | Closing | Opening on an arc | Closing on an arc |
|---|---|---|---|---|
| content fade | 0 to .25 | .60 to .90 | .10 to .40 | .60 to .90 |
| content scale | 0 to 1 | 0 to 1 | .10 to 1 | 0 to .90 |
| container bounds (the mask) | 0 to 1 | 0 to .90 | .10 to 1 | 0 to .90 |
| corner | 0 to .75 | .30 to .90 | .10 to .90 | .20 to .90 |

The scrim is black at 32 %. The page behind may shrink to 0.85 (`MaterialElevationScale`);
**Ryoku does not shrink it**. MDC's own guide says 300 and 250 on the standard curve, and its
code says 500 and 400 on emphasized. Ryoku follows the code.

## Part by part

"fast", "default" and "slow" are the [tokens above](#the-springs). Compose unless another
source is named. Where Ryoku differs, it says so.

### Buttons and choices

| Part | Motion |
|---|---|
| Button, icon button | the corner goes full to 8 while pressed, to 12 when selected (size S). The token and MDC say **fast spatial**. Compose uses **default effects** instead, with a comment that it prevents a bounce (`Button.kt`, `IconButton.kt`). Ryoku follows Compose: buttons hold text |
| Button group | the pressed button grows 15 % wider and its neighbours give way, fast spatial |
| Connected group (segmented) | inner corners 8 at rest, 4 pressed, half the height when selected, fast spatial. Colour on default effects. No plane slides between segments |
| Switch | handle position and size on fast spatial: 16 off, 24 on, 28 pressed. Colours on default effects |
| Checkbox | the check draws on default spatial; unchecking waits 100, then cuts. Colour in on default effects, out on fast effects. Disabled never animates |
| Radio | dot on fast spatial, colour on default effects |
| Chip | corner on fast spatial. The leading icon makes room on fast spatial, gives it back on default effects, fades in on slow effects and out on fast effects |
| Slider | the handle narrows from 4 to 2 while held. Compose **cuts**; material-web `labs/gb` takes 100 on standard. Ryoku takes 100. The value itself follows the pointer with no animation, ever |
| Slider value label | MDC: in 400 emphasized, out 150 emphasized accelerate |
| Text field | line colour on fast effects, line thickness on fast spatial |

### Surfaces that open

| Part | Opens | Closes |
|---|---|---|
| Menu, picker | grows from 0.8 at the corner nearest its opener on fast spatial, opacity on fast effects | same tokens back |
| Tooltip | the same as a menu. A plain tooltip stays 1500 | same |
| Dialog | MDC: 400 emphasized decelerate, opacity and scale from 0.8. Compose's dialog has no motion of its own | 150 emphasized accelerate, opacity only |
| Side sheet, drawer | Compose drawer: default spatial. MDC side sheet: full width in 275 emphasized | Compose: **fast effects**, so closing is quick and never bounces. MDC: 275 |
| Bottom sheet | default spatial, the same spring after a drag | fast effects |
| Scrim | opacity on default effects | same |
| Snackbar | Compose: from 0.8 on fast spatial, opacity on fast effects. MDC: slides up over 500 emphasized. material-web `labs/gb`: grows up from its lower edge over 150 | fast effects; 250; 75 |

The site says Android parts avoid scaling and unfold along one axis from the nearest edge,
while the Compose and MDC code for menus, tooltips and dialogs scales uniformly from 0.8.
**Ryoku follows the code.**

A snackbar lasts 4000 or 10000 in Compose and 1500 or 2750 in MDC. Ryoku's time is the
shared Undo time in `style.json` (`placardLife`).

### Moving between things

| Part | Motion |
|---|---|
| Tab indicator | position and width on default spatial. MDC: 500 emphasized, with an elastic form where the leading edge runs ahead. material-web `labs/gb`: 250 emphasized |
| Rail and navigation bar indicator | the older parts grow its width on fast spatial; the newer ones (short bar, wide rail) use default spatial. Opacity and colour on default effects |
| Rail expanding | default spatial |
| List row | corner on fast spatial, colour on default effects: 4 at rest, 12 hovered, 16 focused, pressed, selected or dragged. Ryoku uses default effects for the corner, because a row holds text |
| Disclosure | no Material part. Ryoku: height on default spatial, clamped at its end; rows fade in on default effects |
| FAB menu (no Ryoku part) | items appear one after another on slow effects, each width on fast spatial, opacity on fast effects |
| Focus ring | material-web: 600 in all, growing to 8 wide for 150 and shrinking to 3 for 450. Ryoku shows it at once |

### Progress and loading

| Part | Motion |
|---|---|
| Progress, known value | spring (1, 50) to the new value. It never passes it |
| Wavy progress | the wave moves one wavelength a second: 40 long and 3 high on a bar, 15 and 1.6 on a ring. Flat below 10 % and above 95 %; the height takes 500 to change, standard going up, emphasized accelerate going down |
| Bar, unknown | a 1750 loop of two segments. Heads and tails run 1000, 1000, 850, 850 from 0, 250, 650, 900, on emphasized accelerate |
| Ring, unknown | a 6000 loop: three full turns, plus 90 degrees over 300 (emphasized decelerate) every 1500, with the arc between .1 and .87 |
| Loading indicator | a new shape every 650 on a spring (0.6, 200), with a quarter turn each time and one slow turn every 4666. MDC turns at a constant 50 degrees a shape plus 90. The shape is 38 inside a 48 box |

Loading shapes, in order: SoftBurst, Cookie9Sided, Pentagon, Pill, Sunny, Cookie4Sided,
Oval. Their outlines are [below](#shape-morph).

### Micro-interactions

Google publishes no numbers for these. They come from Android 16 and from Orion Store, a
community Compose app built on Material 3 Expressive ([sources.md](sources.md)). The last
column is the rule for Ryoku's parts, built or not yet.

| Moment | Motion | Ryoku's rule |
|---|---|---|
| Quick setting tile | off: a rounded rectangle (20) on `surfaceContainerHigh`; on: a `primary` pill. Corner on default spatial, colours on default effects | the same |
| A choice that is picked | corner grows from 16 to 28 on fast spatial; its fill turns `primaryContainer` | the same |
| First screen of a page | items rise 28 and fade in on slow spatial, 45 apart, the first 8 only, once per page | the same, from the style: `motion.reveal` 446, `revealStagger` 45, `size.workPaneRise` 28, the travel on `curveMove`; never on scroll, none under reduced motion |
| Pressing a card | Orion scales it to 0.94 on fast spatial | does not: a pressed part changes corner, as Google's own code does |
| Category icon backdrop | a shape from the [Material shapes](#shape-morph) (Cookie, Clover, Sunny), still | the same, from the loading shapes: QML `MaterialShape` (Settings' categories wear Cookie9, Cookie4 and Sunny by hue); a slow turn only on a hero, and never under reduced motion |
| Pager dots | the current dot stretches into a short pill on default spatial | the same |
| Haptics | one selection tick for each tap | none on a desktop |

### Ripple and state layers

| | Compose (`material-ripple/.../RippleAnimation.kt`) | material-web (`ripple/internal/ripple.ts`) |
|---|---|---|
| Starts at | the pointer, radius 0.3 of the longest side | the pointer, 0.2 of the longest side across |
| Ends at | the centre, half the diagonal plus 10 | the centre, as wide as the diagonal plus 10 and the soft edge |
| Grows over | 225, legacy curve; the centre moves linearly | 450, standard |
| Fades in, out | 75, 150, linear | 105, 375, linear |
| Shown for at least | 225: the fade out waits for the growth | 225 |
| Soft edge | none | the larger of 75 and 35 % of the longest side |
| Waits before starting | not in this file | 150 on touch, none for a mouse |

**Ryoku**: grow 450 on standard and fade 150, as `style.json` says, and always at least 225
on screen, so a quick click still shows. The press itself acts at once.

State layers fade linearly: hover 15 in and out, focus 45 in and 15 out, drag 45 in and 150
out (`material-ripple/.../Ripple.kt`). The opacities are in
[components.md](components.md#shared-rules).

## Interruption

A person turns a switch back before it has arrived. What happens next is the main thing a
spring gives you.

1. **Keep the position.** Start from what is drawn now, never from the old end.
2. **Keep the speed.** The part carries on a little, slows, and turns.
3. **Do not queue.** The last target wins and earlier ones are dropped.
4. **Do not wait.** The state, focus and the next press act before the motion ends.

Measured on the expressive default spring over 360 px, turned back after 97 ms at 230 px and
2337 px a second: with the speed carried the panel went on to 250 px before it returned; with
a Qt `NumberAnimation` it stopped dead at 228 px and restarted from zero speed. That stop is
the jerk people notice.

- **A drag hands over its speed.** On release, set the spring's speed to the pointer's, in
  units a second, and pick the target from where that speed leads.
- **A morph between shapes** can turn back on itself with its speed kept. Going to a third
  shape halfway, Compose freezes the visible shape, uses it as the new start and begins at
  zero speed (`internal/AnimatedShape.kt`).
- **Fixed timelines**, such as a container transform, reverse along the same timeline.

## What must never bounce

Opacity and colour are Google's rule. The others are Ryoku's limits.

| Never passes its target | Why |
|---|---|
| Opacity | above 1 it is cut off, so a fade ends early; below 0 it flickers out |
| Colour | an overshoot shows a colour that is in neither state |
| A corner below 0, or above half the height | it draws a broken outline. Clamp what is drawn, not the spring |
| Elevation and blur | same as opacity |
| A value under the pointer (slider, drag, scroll) | the part must stay under the hand |
| Reported progress | it would claim work that is not done |
| A panel on a window edge, a height that moves other rows | it opens a gap, or shakes the page |
| Text size and position | glyphs shimmer |

Use an effects token for the first four. For the rest use the spatial token and clamp, or use
the `z = 1` form.

## Reduced motion and speed

**Google.** The site asks for soft fades in place of strong slides and scales, and no
parallax or shape morphing. On Android the system's animator scale reaches Compose as
`MotionDurationScale`: play time is divided by it, and 0 jumps to the end. Indeterminate
progress then stops too. material-web's new parts set their transitions to zero under
`prefers-reduced-motion`.

**Ryoku** has two settings in `shell.json`:

| Setting | Values | Meaning |
|---|---|---|
| `theme.motion.reduce` | true or false | every spring and duration lands at once |
| `theme.motion.scale` | 0.25 to 3, default 1 | every duration is multiplied by it; 2 is half speed |

Clamped in `ryoku/shell/ipc/settings.go`. The desktop reads both
(`ryoku/ui/Singletons/Tokens.qml`, `dur()`).

Under `reduce`:

- Position, size, corner, colour and opacity change at once, with no frames between.
- No ripple growth: the state layer appears and goes.
- Loading holds one shape and fades slowly, so it still reads as busy. Progress is flat, and
  its value still updates.
- Timers that are not motion (how long a snackbar stays) do not change.
- If it is switched on in mid-flight, whatever is moving lands now.

Under `scale`, divide the spring's time by it, or multiply a duration by it. Do not scale how
long a snackbar stays, the delay before a tooltip, or the ripple's 225 minimum.

**A gap to know about:** the shared library ignores `scale` today. `Lithic.duration()` checks
only `reduceMotion`, Settings binds only `reduce` (`ShellBody.qml`), and the Go reader takes
only `reduce` (`docs/lithic/library/go/palette/desktop.go`).

## Build it

Every stack needs the same small function: position, speed, target and time in, position and
speed out. This one runs unchanged in QML and on the web.

```js
function step(x, v, target, z, k, t) {
    const w = Math.sqrt(k), e = x - target;
    if (z >= 1) {
        const b = v + w * e, d = Math.exp(-w * t);
        return [target + (e + b * t) * d, (b - w * (e + b * t)) * d];
    }
    const s = z * w, q = w * Math.sqrt(1 - z * z), b = (v + s * e) / q;
    const d = Math.exp(-s * t), c = Math.cos(q * t), n = Math.sin(q * t);
    return [target + d * (e * c + b * n), d * ((b * q - s * e) * c - (e * q + s * b) * n)];
}
```

### QML

Put `step` in `spring.js` under `.pragma library`, then drive it from a `FrameAnimation`:

```qml
import QtQuick
import "spring.js" as Spring

QtObject {
    id: root
    property real target: 0
    property real damping: 0.6
    property real stiffness: 800
    property real epsilon: 0.5
    property real tempo: 1
    property bool reduce: false
    property real value: 0
    property real velocity: 0

    // never assigns target, so a binding on it survives
    function land() { value = target; velocity = 0; clock.stop(); }
    onReduceChanged: if (reduce) land()
    onTargetChanged: {
        if (reduce)
            land();
        else if (value !== target || velocity !== 0)
            clock.start();
    }

    property FrameAnimation clock: FrameAnimation {
        onTriggered: {
            const r = Spring.step(root.value, root.velocity, root.target,
                                  root.damping, root.stiffness, frameTime / root.tempo);
            root.value = r[0];
            root.velocity = r[1];
            if (Math.abs(r[0] - root.target) < root.epsilon
                && Math.abs(r[1]) < root.epsilon * Math.sqrt(root.stiffness))
                root.land();
        }
    }
}
```

Use `epsilon: 0.5` for pixels and `0.002` for an opacity. Call `land()` once the part is
created, or it moves in from 0. It requests frames only while it moves.

| Way to play it in Qt 6.12 | Error, any retarget | Keeps speed | Use |
|---|---|---|---|
| `FrameAnimation` and `step` | under 0.1 % | yes | anything interruptible |
| `NumberAnimation` with the six-part spline | 0.3 to 0.7 % | **no** | a one-way change nobody interrupts |
| `NumberAnimation` with the single bezier above | 0.7 to 1.7 % | no | where only one curve fits |
| `SpringAnimation`, converted as below | up to 13 %, or 0.5 to 3 % if a steady 5 to 7 ms lead is allowed | yes | a quick job on a 60 Hz screen |
| `SpringAnimation`, physical values times 0.016 | 8 to 71 % | yes | never |

Errors are over the springs in the table, measured live or from Qt's published step.

**`SpringAnimation` cannot match exactly.** From `qquickspringanimation.cpp` (6.12.1, not
copied): it moves in fixed 16 ms steps whatever the screen does, adding `spring *
distance - damping * speed` to the speed at each one, then `speed * 0.016` to the value. So:

- On a 165 Hz screen the value changes about 62 times a second and holds in between.
- `spring` and `damping` are per step, not physical units, and `damping` is cut off at 1. The
  obvious conversion, `k * 0.016` and `2 * z * w * 0.016`, loses half the fast bounce, and
  for fast effects it lands 97 % of the way in one step.
- `epsilon` is in the property's units and defaults to 0.01, so an opacity stops early.
- `mass` only divides both numbers, so it adds no freedom.

Choosing the two numbers so that the steps decay and swing at the true rate gives the best
fit, with `h = 0.016`:

```text
damping = 1 - exp(-2*z*w*h)
spring  = (2 - damping - 2*exp(-z*w*h) * cos(w*sqrt(1 - z*z)*h)) / h
```

| Token | `spring` | `damping` |
|---|---:|---:|
| standard fast, default, slow spatial | 13.31, 7.72, 3.76 | 0.660, 0.533, 0.393 |
| expressive fast, default, slow spatial | 9.71, 4.75, 2.67 | 0.419, 0.393, 0.304 |
| fast, default, slow effects | 24.57, 13.97, 8.28 | 0.861, 0.722, 0.595 |

Two numbers cannot also fix the first step, so the value runs 5 to 7 ms ahead.

**The six-part spline.** One `Easing.BezierSpline` per damping, for the `linear()` duration
in the main table. It stays within 0.2 % of the spring before Qt's own rounding.

```js
// damping .6: 359 (fast expressive)
[0.0319,0,0.0639,0.1507,0.0958,0.3097, 0.1294,0.4771,0.1631,0.6541,0.1967,0.7828,
 0.2419,0.956,0.2872,1.0453,0.3325,1.0774, 0.3911,1.1189,0.4497,1.081,0.5083,1.0529,
 0.5819,1.0176,0.6556,0.9958,0.7292,0.9921, 0.8194,0.9874,0.9097,1,1,1]
// damping .8: 435, 599 (default, slow expressive)
[0.0303,0,0.0606,0.0925,0.0908,0.1954, 0.1261,0.3153,0.1614,0.4512,0.1967,0.5618,
 0.2486,0.7245,0.3006,0.8353,0.3525,0.9009, 0.4311,1.0002,0.5097,1.0115,0.5883,1.0146,
 0.6853,1.0184,0.7822,1.0074,0.8792,1.004, 0.9194,1.0025,0.9597,1,1,1]
// damping .9: 224, 317, 484 (fast, default, slow standard)
[0.0269,0,0.0539,0.0714,0.0808,0.1533, 0.1144,0.2555,0.1481,0.3754,0.1817,0.4765,
 0.2319,0.6278,0.2822,0.74,0.3325,0.8138, 0.4161,0.9366,0.4997,0.9682,0.5833,0.985,
 0.6853,1.0054,0.7872,1.0017,0.8892,1.0015, 0.9261,1.0014,0.9631,1,1,1]
// damping 1: 150, 231, 326 (fast, default, slow effects)
[0.0236,0,0.0472,0.0659,0.0708,0.14, 0.1028,0.2403,0.1347,0.3577,0.1667,0.4551,
 0.2186,0.6135,0.2706,0.7248,0.3225,0.7975, 0.4011,0.9075,0.4797,0.9429,0.5583,0.9645,
 0.6653,0.9939,0.7722,0.9949,0.8792,0.9973, 0.9194,0.9982,0.9597,1,1,1]
```

> **Never give `easing.bezierCurve` more than ten segments.** Qt 6.12.1 sizes a buffer for
> ten and writes past it: ten ran, and 11, 12, 16 and 24 crashed the process. The last point
> must be exactly `1,1`, or Qt rejects the curve.

Two more traps:

- A `Behavior` with one bouncing curve must not be used for opacity. Keep one `Behavior` for
  spatial values and another for effects.
- QML's engine in 6.12 has no `flat`, `flatMap`, `at()` or object spread. Shared JavaScript
  has to avoid them.

### C++ in Qt Quick

- **Advance on the GUI thread, draw on the render thread.** `updatePaintNode` runs while the
  GUI thread waits, so it only copies state into nodes. Never step the spring there.
- **Call `update()`** when the value changes, and stop calling it once settled.
- **Do not animate from `updatePolish`.** It is for layout just before a frame. Calling
  `polish()` inside it does not wait for the next frame: in a test it ran 5000 times in a
  row and Qt logged a polish loop.
- **`QPropertyAnimation`** takes a `QEasingCurve` and a duration, so it has the same limits
  as `NumberAnimation`: the spline works, the speed is lost.
- **A `QAbstractAnimation` with duration -1** is the small way to a real spring. It shares
  QML's animation clock and stops when you say so. Its clock is whole milliseconds, so
  evaluate from the last change of target, not from the last tick, or rounding adds up.
- QML's `Animator` types take an easing curve and a duration, not a spring.

```cpp
class Spring : public QAbstractAnimation {
public:
    Spring(double z, double k, double rest, std::function<void(double)> out, QObject *parent)
        : QAbstractAnimation(parent), z(z), k(k), rest(rest), out(std::move(out)) {}
    int duration() const override { return -1; }
    void setTarget(double t) {
        if (t == target) return;
        from = now;                                   // position and speed carry over
        target = t;
        if (state() == Running) { offset = currentTime(); return; }
        offset = 0;
        start();
    }
    Motion now{0, 0};                                 // { double x, v; }
protected:
    void updateCurrentTime(int ms) override {
        now = step(from.x, from.v, target, z, k, (ms - offset) / 1000.0);
        const bool done = std::abs(now.x - target) < rest
                       && std::abs(now.v) < rest * std::sqrt(k);
        if (done) now = {target, 0};
        out(now.x);                                   // sets a member, then item->update()
        if (done) stop();
    }
private:
    double z, k, rest, target = 0;
    int offset = 0;
    Motion from{0, 0};
    std::function<void(double)> out;
};
```

Moving a transform node costs less than rebuilding geometry. For a corner morph keep one
geometry node, write its vertices again and mark it dirty; the vertex count does not change
if every corner always gets the same number of points.

### Gio

Gio has no animation system. Step from `gtx.Now` and ask for the next frame only while
moving.

```go
type Spring struct {
	Z, K, Rest   float64 // Rest: 0.5 for pixels, 0.002 for an opacity
	x, v, target float64
	last         time.Time
	moving       bool
}

func (s *Spring) Set(target float64) {
	if target == s.target {
		return
	}
	s.target = target
	if !s.moving {
		s.moving, s.last = true, time.Time{}
	}
}

func (s *Spring) Snap(v float64) { s.x, s.target, s.v, s.moving = v, v, 0, false }

func (s *Spring) Value(gtx layout.Context, tempo float64, reduce bool) float64 {
	if reduce {
		s.Snap(s.target)
	}
	if !s.moving {
		return s.x
	}
	if !s.last.IsZero() {
		t := gtx.Now.Sub(s.last).Seconds() / tempo
		s.x, s.v = Step(s.x, s.v, s.target, s.Z, s.K, t)
		if math.Abs(s.x-s.target) < s.Rest && math.Abs(s.v) < s.Rest*math.Sqrt(s.K) {
			s.Snap(s.target)
			return s.x
		}
	}
	s.last = gtx.Now
	gtx.Execute(op.InvalidateCmd{})
	return s.x
}
```

`Step` is the function above in Go. Clearing `last` after a rest matters: without it the
first frame steps over the whole idle time. The library's `anim.Spring` does that today, limited to
50 ms, so a move of 360 px starts 82 px in. It also has no damping ratio: it is always
`z = 1`, which is right for effects and wrong for expressive spatial motion.

### Web

**One-way changes: CSS `linear()`.** The curve depends on the damping alone, so four strings
and the main table's durations cover every token.

```css
:root {
  --m-spring-60: linear(0, 0.0199 2.05%, 0.0864 4.5%, 0.2209 7.75%, 0.6546 16.6%,
    0.8192 20.65%, 0.9331 24.3%, 1.0202 28.35%, 1.074 32.8%, 1.0946 38.05%,
    1.0751 46.1%, 1.0073 62.55%, 0.991 77.4%, 1);
  --m-spring-80: linear(0, 0.0193 2.45%, 0.0792 5.3%, 0.2183 9.75%, 0.5534 19.4%,
    0.7131 25.05%, 0.8252 30.3%, 0.9142 36.35%, 0.9735 43.2%, 1.008 52.45%,
    1.0128 69.7%, 1);
  --m-spring-90: linear(0, 0.0186 2.45%, 0.0858 5.7%, 0.2577 11.35%, 0.5129 19.4%,
    0.6693 25.45%, 0.7867 31.5%, 0.8776 38.35%, 0.9417 46.4%, 0.9827 57.25%,
    1.0009 77.3%, 1);
  --m-spring-100: linear(0, 0.0158 2.05%, 0.0761 4.9%, 0.2412 10.15%, 0.489 17.8%,
    0.6369 23.45%, 0.7556 29.5%, 0.8481 36.35%, 0.9179 44.8%, 0.9651 56.05%,
    0.9924 75.3%, 1);
}
.switch-handle { transition: translate 359ms var(--m-spring-60),
                             background-color 231ms var(--m-spring-100); }
```

`linear()` is in Chromium 113, Firefox 112 and Safari 17.2 (MDN compatibility data). It works
in the WebKitGTK that Wails windows use here: 2.54.3 played all nine tokens within 0.6 % of
the spring, the same as Chromium 158. For an older webview, put the `cubic-bezier` from the
main table in a declaration before it.

**A CSS transition loses speed** when it is reversed: it restarts from the current position
at rest. For anything a person can interrupt, sample the spring into keyframes:

```js
export class SpringTo {
  constructor(el, { damping, stiffness, css, rest = .5, from = 0 }) {
    Object.assign(this, { el, css, rest, z: damping, k: stiffness });
    Object.assign(this, { x: from, v: 0, target: from });
  }
  now() {
    if (!this.run) return [this.x, 0];
    const t = (this.run.currentTime ?? 0) / 1000;
    return step(this.x, this.v, this.target, this.z, this.k, t);
  }
  to(target, reduce = matchMedia("(prefers-reduced-motion: reduce)").matches) {
    const [x, v] = this.now();
    this.run?.cancel(); this.run = null;
    Object.assign(this, { x, v, target });
    Object.assign(this.el.style, this.css(target));
    if (reduce) { this.x = target; this.v = 0; return; }
    const frames = [], h = 1 / 120, slow = this.rest * Math.sqrt(this.k);
    for (let i = 0; i < 600; i++) {
      const [a, b] = step(x, v, target, this.z, this.k, i * h);
      frames.push(this.css(a));
      if (Math.abs(a - target) < this.rest && Math.abs(b) < slow) break;
    }
    frames.push(this.css(target));
    const duration = (frames.length - 1) * h * 1000;
    const run = this.run = this.el.animate(frames, { duration, easing: "linear" });
    run.onfinish = () => {
      if (this.run === run) { this.run = null; this.x = target; this.v = 0; }
    };
  }
}
```

```js
const panel = new SpringTo(el, { damping: .8, stiffness: 380,
                                 css: x => ({ transform: `translateX(${x}px)` }) });
panel.to(360);          // later, at any moment: panel.to(0)
```

- It asks the formula for position and speed at `currentTime`. Nothing is read back from the
  page, so no layout is forced.
- Keyframes hold real values, not an easing over 0 to 1. A retarget to the place where the
  part already is, but still moving, has no distance for an easing to scale.
- A Ryoku app passes the desktop's `reduce` as the second argument, since the media query
  follows the system setting.
- Prefer `transform`, `opacity` and `clip-path`. Animating `border-radius` repaints, which is
  fine on one button and not on a list.

## Shape morph

Most of Material's morphs are only a **rounded rectangle changing its corner**. For those,
work out "full" as half the height first, animate the radius in pixels, and clamp it between
0 and half the height. Nothing below is needed.

The loading indicator goes between unrelated outlines. The method is Compose's
`graphics/graphics-shapes` (Apache-2.0: `Morph.kt`, `FeatureMapping.kt`, `FloatMapping.kt`,
`PolygonMeasure.kt`):

1. **Each shape is a closed list of cubic curves**, marked as corners or sides. A corner also
   knows if it points out or in.
2. **Measure the outline.** Every curve gets a start and end between 0 and 1 by length, each
   curve counted as three chords.
3. **Match corners.** List every pair that points the same way, by the squared distance
   between the two corners' middles. Take the closest first. Skip a pair if either corner is
   used, if it would cross an earlier match, or if it nearly touches one. With no match at
   all, map 0 to 0 and 0.5 to 0.5; with one, add its opposite point.
4. **Turn the matches into a map** from progress on one outline to progress on the other:
   straight lines between matches, wrapping at 1.
5. **Start the second shape** where the first shape's 0 maps to, by cutting a curve there.
6. **Walk both lists** and split whichever curve runs further, until both have the same
   number of curves.
7. **Each frame**, interpolate the eight numbers of every pair and join the last point to the
   first. Progress slightly outside 0 to 1 is valid and is how the shape bounces.

Steps 1 to 6 run once per pair and are kept. Only step 7 runs in a frame.

### The loading shapes

From `MaterialShapes.kt`. Each is a polygon with a radius per corner, scaled afterwards to
fit a 1 by 1 box. "Repeat" turns the points about (0.5, 0.5); "mirror" also reflects every
other copy.

| Shape | Points as x, y, corner radius | Repeat |
|---|---|---|
| SoftBurst | .193, .277, .053; .176, .055, .053 | 10 |
| Cookie9Sided | star: 9 points, inner radius .8, corner .5 of the outer radius, turned -90 degrees | |
| Pentagon | .5, -.009, .172; 1.03, .365, .164; .828, .97, .169 | 1, mirror |
| Pill | .961, .039, .426; 1.001, .428, 0; 1, .609, 1 | 2, mirror |
| Sunny | star: 8 points, inner radius .8, corner .15 | |
| Cookie4Sided | 1.237, 1.236, .258; .5, .918, .233 | 4 |
| Oval | a circle squashed to .64 of its height, turned -45 degrees | |

When two neighbouring corners need more of a side than it has, both are reduced in the same
proportion. With a known value, the indicator morphs a circle into SoftBurst instead.

A small port for this page, about 130 lines, matched every step of the sequence:

| From, to | Corners | Curve pairs | Error at both ends, at 38 px |
|---|---:|---:|---:|
| SoftBurst, Cookie9 | 20, 18 | 58 | under 0.01 px |
| Cookie9, Pentagon | 18, 5 | 28 | under 0.01 px |
| Pentagon, Pill | 5, 10 | 22 | under 0.01 px |
| Pill, Sunny | 10, 16 | 44 | under 0.01 px |
| Sunny, Cookie4 | 16, 8 | 48 | under 0.01 px |
| Cookie4, Oval | 8, 8 | 24 | under 0.01 px |
| Oval, SoftBurst | 8, 20 | 48 | under 0.01 px |

### In each stack

| Stack | What to do |
|---|---|
| QML | build the pairs in a shared JavaScript module, about 2 ms for one pair. Each frame write an SVG string into one `PathSvg` in a `Shape` with the curve renderer: 0.4 ms for 48 curves. Keep a fixed-size `Shape` and scale it |
| Gio | the pairs as a Go table; each frame `clip.Path`: `MoveTo`, one `CubeTo` per curve, `Close`, then fill |
| Web | two `path()` strings with the same commands interpolate by themselves, so one `clip-path` animation with `--m-spring-60` is enough. Measured halfway: exact in Chromium 158 and WebKitGTK 2.54.3. **Do not use the CSS `d` property**: WebKitGTK does not support it. Put the spin on a parent |
| C++ | the pairs as a constant table, flattened to a fixed number of points per curve into one geometry node |

**The short cut.** All seven shapes can be drawn as a radius per angle from the centre, so
interpolating 72 radii also works. At 38 px it stays within 0.3 px (36 radii: 0.9 px, on
SoftBurst). Corners then melt instead of travelling. It is a fair choice for a small spinner,
and wrong for a large one.

## What changes from Lithic

[Lithic's motion](../lithic/motion.md) answers with one settling curve and bows its edges.
Switching style changes the character, not only the numbers.

| | Lithic | Material |
|---|---|---|
| Engine | one curve, `.2,0,0,1`, and fixed durations. It says not to import a spring scheme wholesale | six springs, chosen by what moves and how large it is |
| Bounce | two small marks in the tree only | fast spatial on small marks, 9.5 % |
| Colour and opacity | the same curve as everything | their own springs, never past the target |
| Press | 90, a small sink and a cut | a ripple from the pointer and a tighter corner. Nothing sinks |
| Hover | 160 in, 100 out | 15, linear. Ryoku's style file uses 150 |
| Interrupted | retargets from the painted position | from the position **and** the speed |
| Dialog | unfolds from its opener, 560, same path back; or 300 in and 160 out | grows from 0.8 in 400, fades out in 150 |
| Drawer | 540 in, 480 out, bowed edge | about 400 in on a spring, about 130 out, straight edge |
| Menu | unfolds at full opacity, 440 in and 380 out | scales and fades, about 190 |
| Selection in a list | one plane slides, its tail catching up | each item changes its own colour and corner. Nothing slides between rows |
| Tab indicator | not a moving plane | slides, default spatial |
| Switch | the knob slides | it slides, grows and bounces |
| Slider | a wake trails the value | nothing trails. The handle narrows |
| Waiting | a turning seal, 1480 | seven morphing shapes, 650 each |
| Pointer follow | `Chase`, 28 a second | no follower. Remove it in this style |
| Reduced motion | lands at once | the same |

Three rules are the same in every style: the state changes before the motion ends, nothing
asks for frames at rest, and a value under the hand is never animated.

## The style file's keys

[style.json](style.json) holds durations and curves, because one generated file feeds every
stack. These keys need care:

| Key | Holds | Right for |
|---|---|---|
| `curveMove` | Google's curve for expressive **fast** spatial, 9.2 % past | `switchMove`, `select`, `spatialFast` on a small mark |
| `curveTint` | Google's curve for fast effects | colour and opacity |
| `curve` | standard, and the single form of emphasized | page and container transitions, the ripple's growth |
| `spatial`, `spatialSlow` | 500 and 650, the durations Google pairs with two **other** curves | `.38,1.21,.22,1` and `.39,1.29,.35,.98` |

- Playing `curveMove` over `spatial`, or on a height, a menu or a page, gives a 9 % bounce
  where the spring has 1.5 %.
- Playing it on an opacity breaks [the rule above](#what-must-never-bounce).
- Where a stack can run a spring, take damping and stiffness from the main table and leave
  these curves as the fallback.

## Where the sources disagree

| Question | Sources | Ryoku follows |
|---|---|---|
| Button corner on press | token and MDC: fast spatial. Compose code: default effects | Compose code |
| Emphasized decelerate | MDC code tokens: `.1,.7,.1,1`. MDC's guide, Compose, web, site: `.05,.7,.1,1` | `.05` |
| Emphasized accelerate | MDC code tokens: `.3,0,.8,.2`. The rest: `.3,0,.8,.15` | `.15` |
| Emphasized as one curve | tokens: `.2,0,0,1`. An older material-web file: `.3,0,0,1`, marked as of unknown accuracy | the token |
| Container transform | MDC code: 500 and 400, emphasized. MDC's guide: 300 and 250, standard | MDC code |
| Scaling on enter | site: avoid it. Compose and MDC code: from 0.8 | the code |
| Slider handle | Compose: cuts. material-web `labs/gb`: 100 | 100 |
| Snackbar | three motions, above | Compose |

Not published: the lateral transition's duration, the skeleton's period, and any exact
reduced-motion timing.

## How this was checked

Each program was written for this page and run on 2026-12-13. Qt ran with
`QT_QPA_PLATFORM=offscreen` at 60 Hz, Chromium headless, WebKitGTK off screen.

| Claim | Check |
|---|---|
| Formulas | compared with a numerical solution of the spring equation to 1e-8, for all springs |
| Settle, overshoot, curve errors | sampled against the formulas, Python and NumPy |
| QML | `FrameAnimation`, `NumberAnimation` and `SpringAnimation` sampled each frame against the formula; a turn in mid-flight; splines of 6 to 24 segments. Live samples allow one frame of timing slack; the `SpringAnimation` range also comes from stepping its published arithmetic without slack |
| 165 Hz behaviour of `SpringAnimation` | read from its source, not filmed on a screen |
| C++ | a `QQuickItem` turned in mid-flight: peak 248.1 px against 248.5 by formula, 35 paints, none in the next 500 ms |
| Gio | Go test at 60 and 165 Hz against the formula, a turn, and no frame requested at rest |
| Web | nine tokens at every millisecond, a turn that continued from the same pixel, and `path()` halfway, in Chromium 158 and WebKitGTK 2.54.3 |
| Morph | both ends of each pair against the original outlines; the QML form drawn to a picture. Colours and timing were not compared with a device |

## Sources

Google code is Apache-2.0 and Qt is under its own licences. Nothing was copied; values are
restated and techniques described.

| Source | Version | Settled |
|---|---|---|
| [androidx/androidx](https://github.com/androidx/androidx) | `32813ea6`, 2026-12-13 | springs, durations, per-part motion, ripple, morph, shapes, page transitions |
| [material-components-android](https://github.com/material-components/material-components-android) | `67afef0e`, 2026-12-07 | the two-part curve, container transform, shared axis, fades, dialog, side sheet |
| [material-web](https://github.com/material-components/material-web) | `cb209f39`, 2026-12-11 | web ripple, focus ring, Google's own `linear()` spring |
| [How motion works](https://m3.material.io/styles/motion/overview/how-it-works) and [its specs](https://m3.material.io/styles/motion/overview/specs) | read 2026-12-13 | spatial and effects, speeds, the published curves |
| [Easing and duration](https://m3.material.io/styles/motion/easing-and-duration/applying-easing-and-duration) | same | when to use each pair |
| [Transition patterns](https://m3.material.io/styles/motion/transitions/transition-patterns) and [applying transitions](https://m3.material.io/styles/motion/transitions/applying-transitions) | same | patterns, reduced motion |
| [Loading indicator](https://m3.material.io/components/loading-indicator/specs) | same | its sizes |
| [Qt source](https://code.qt.io/cgit/qt/qtdeclarative.git/) | 6.12.1 | `SpringAnimation`, `FrameAnimation`, the easing spline |
| [MDN compatibility data](https://github.com/mdn/browser-compat-data) | read 2026-12-13 | `linear()` support |
