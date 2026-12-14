# Working

How to build a part in Adwaita in each stack. The shared library draws every part, so most
work is in the style file and the library, not in an app. Use this page when you change
the library, or when an app needs a part the library does not have.

## Order of work

1. Find the part in [components.md](components.md). If it is there, use the library's part.
2. Take its planes and washes from [palette.md](palette.md), as roles.
3. Set sizes from the table. Use a minimum height, so larger text can grow the part.
4. Draw rest, hover, pressed, on, focus, disabled and high contrast before any motion.
5. Add motion from [motion.md](motion.md). Check first that the part moves at all.
6. Check it against the stock widget, side by side
   ([Compare](#compare-with-the-real-thing)).

Three traps catch every stack:

- **Washes in light need 0.8.** Adwaita's light ink is already at 80 percent.
- **Overlapping washes add up.** Put the hover wash on the part's own fill. A row inside a
  row would light twice.
- **The ring is not a border.** It must not move the content or change the size.

## Springs

Each helper takes libadwaita's own numbers: damping ratio, mass, stiffness, epsilon and
clamp. Each starts from the painted value, and the stateful ones keep the speed. All
accept a ratio of 1 or less, which is all libadwaita uses. With reduced motion they land
at once.

| For | Ratio | Mass | Stiffness | Epsilon | Clamp |
|---|---:|---:|---:|---:|---|
| dialog | 0.62 | 1 | 500 | 0.01 | when closing |
| bottom sheet | 0.8 | 1 | 400 | 0.0001 | when closing |
| page | 1 | 1 | 1000 | 0.001 | when going back |
| side drawer | 1 | 0.5 | 500 | 0.001 | when hiding |

## QML

`SpringAnimation` in Qt Quick has `spring` and `damping` on a scale of its own, so
libadwaita's numbers do not fit it. This type runs the same equation on Qt's frame clock:

```qml
import QtQuick
import Lithic

// One value moved by a libadwaita spring. ratio is 1 or less.
QtObject {
    id: root

    property real ratio: 1
    property real mass: 1
    property real stiffness: 500
    property real epsilon: 0.001
    // stop at the first arrival instead of passing the target: for what closes
    property bool clamp: false

    property real value: 0
    property real velocity: 0
    readonly property bool running: frames.running

    function go(to: real) {
        if (Lithic.reduceMotion || Math.abs(to - value) < 1e-9) {
            frames.stop();
            velocity = 0;
            value = to;
            return;
        }
        frames.from = value;
        frames.to = to;
        frames.push = velocity;
        frames.restart();
    }

    function at(ms: real, from: real, to: real, v0: real): point {
        const natural = Math.sqrt(stiffness / mass), decay = ratio * natural;
        const swing = natural * Math.sqrt(Math.max(0, 1 - ratio * ratio));
        const t = ms / 1000, x0 = from - to, push = decay * x0 + v0, e = Math.exp(-decay * t);
        const s = swing > 1e-6 ? Math.sin(swing * t) / swing : t, c = Math.cos(swing * t);
        // x is the place, y the speed
        return Qt.point(to + e * (x0 * c + push * s), e * (v0 * c - (decay * push + swing * swing * x0) * s));
    }

    readonly property real restsAfter: -Math.log(epsilon) / (ratio * Math.sqrt(stiffness / mass)) * 1000

    property FrameAnimation frames: FrameAnimation {
        property real from
        property real to
        property real push
        onTriggered: {
            const ms = elapsedTime * 1000, now = root.at(ms, from, to, push);
            const arrived = root.clamp && (to - now.x) * Math.sign(to - from) <= root.epsilon;
            if (arrived || !root.clamp && ms >= root.restsAfter) {
                stop();
                root.velocity = 0;
                root.value = to;
            } else {
                root.velocity = now.y;
                root.value = now.x;
            }
        }
    }
}
```

A dialog opens with it like this:

```qml
AdwSpring { id: move; ratio: 0.62; mass: 1; stiffness: 500; epsilon: 0.01 }

function open() { move.clamp = false; move.go(1); }
function close() { move.clamp = true; move.go(0); }

// on the card; opacity stops at 1 while the scale passes it
scale: 0.8 + 0.2 * move.value
opacity: Math.min(1, move.value)
```

For the parts that ease, use Qt's own curves, which match GTK's: `Easing.OutQuad` at 200 for
washes and `Easing.OutCubic` at 100 for the switch. Pass every duration through
`Lithic.duration()`.

A boxed switch row, with the whole row as the control. `T` is `QtQuick.Templates`, so the
keys, the drag and the accessible role come with it:

```qml
import QtQuick
import QtQuick.Templates as T
import Lithic

// A switch row in a boxed list: the whole row is the control.
T.SwitchDelegate {
    id: row

    required property string title
    property string detail: ""
    property bool first: false
    property bool last: false
    readonly property real wash: Lithic.dark ? 1 : 0.8
    readonly property color knob: Lithic.white

    implicitHeight: 54 + (last ? 0 : 1)
    Accessible.name: title
    Accessible.description: detail

    background: Rectangle {
        topLeftRadius: row.first ? 12 : 0
        topRightRadius: topLeftRadius
        bottomLeftRadius: row.last ? 12 : 0
        bottomRightRadius: bottomLeftRadius
        color: Lithic.planes("adwaita").card

        Rectangle {
            anchors.fill: parent
            topLeftRadius: parent.topLeftRadius
            topRightRadius: parent.topRightRadius
            bottomLeftRadius: parent.bottomLeftRadius
            bottomRightRadius: parent.bottomRightRadius
            color: Lithic.alpha(Lithic.fg, (row.down ? 0.08 : row.hovered ? 0.03 : 0) * row.wash)
            border.width: row.visualFocus ? 2 : 0
            border.color: Lithic.sel
            Behavior on color { ColorAnimation { duration: Lithic.duration(200); easing.type: Easing.OutQuad } }
        }
        Rectangle {
            visible: !row.last
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
            height: 1
            color: Lithic.vein
        }
    }

    contentItem: Item {
        Column {
            anchors { left: parent.left; leftMargin: 14; right: track.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
            spacing: 3
            Text { width: parent.width; text: row.title; color: Lithic.fg; font.pixelSize: 15; elide: Text.ElideRight }
            Text { width: parent.width; visible: text !== ""; text: row.detail; color: Lithic.fg2; font.pixelSize: 12; elide: Text.ElideRight }
        }
        Rectangle {
            id: track
            anchors { right: parent.right; rightMargin: 14; verticalCenter: parent.verticalCenter }
            width: 46; height: 26; radius: 13
            color: row.checked ? Lithic.sel : Lithic.alpha(Lithic.fg, (row.hovered ? 0.2 : 0.15) * row.wash)
            Behavior on color { ColorAnimation { duration: Lithic.duration(200); easing.type: Easing.OutQuad } }
            Rectangle {
                width: 20; height: 20; radius: 10; y: 3
                x: 3 + 20 * row.visualPosition
                color: row.checked && Lithic.contrastRatio(row.knob, Lithic.sel) < 2 ? Lithic.onSel : row.knob
                Behavior on x { NumberAnimation { duration: Lithic.duration(100); easing.type: Easing.OutCubic } }
            }
        }
    }
}
```

Notes for QML:

- Set four corner radii on a `Rectangle` for the first and last row. Do not clip the card:
  a clip costs a batch and cuts the ring.
- Draw the card's shadow under the list once. Do not give each row one.
- Do not put a transition on a `Popup` for a menu. Set `enter` and `exit` to null.
- In a real surface take the sizes from the style file. They are written out here to be
  read.

## C++

For a `QQuickItem` or a scene graph node in a plugin. Qt's easing takes a plain function,
so one curve stands for one spring:

```cpp
#pragma once
#include <QEasingCurve>
#include <cmath>

// A spring as libadwaita defines one. ratio is 1 or less; times are seconds.
struct AdwSpring {
    double ratio = 1, mass = 1, stiffness = 500, epsilon = 0.001;
    bool clamp = false; // stop at the first arrival: for what closes

    double decay() const { return ratio * std::sqrt(stiffness / mass); }

    // the place from 0 to 1; v0 is the start speed in whole moves per second
    double at(double t, double v0 = 0) const
    {
        const double b = decay();
        const double swing = std::sqrt(stiffness / mass * std::max(0.0, 1 - ratio * ratio));
        const double s = swing > 1e-6 ? std::sin(swing * t) / swing : t;
        return 1 + std::exp(-b * t) * ((v0 - b) * s - std::cos(swing * t));
    }

    int duration() const
    {
        if (!clamp)
            return int(-std::log(epsilon) / decay() * 1000);
        int ms = 1;
        while (1 - at(ms / 1000.0) > epsilon)
            ++ms;
        return ms;
    }
};

// Qt takes a plain function, so each spring gets its own: a dialog opening.
inline constexpr AdwSpring dialogOpen{0.62, 1, 500, 0.01};

inline QEasingCurve dialogOpenCurve()
{
    QEasingCurve curve;
    curve.setCustomType([](qreal t) {
        return t >= 1 ? 1.0 : dialogOpen.at(t * dialogOpen.duration() / 1000.0);
    });
    return curve;
}
```

Run `dialogOpenCurve()` in a `QVariantAnimation` for `dialogOpen.duration()` milliseconds,
from 0 to 1. A curve always starts from rest. For a surface the reader can catch halfway,
call `at()` per frame with the current speed, as the QML type does.

- Advance from the frame's own time (`QQuickWindow::beforeSynchronizing`, or an
  animation), never from a timer.
- Round corners, rings and washes are plain `QSGRectangleNode` or `Rectangle` work. No
  shader is needed for any part here except a soft shadow.

## Go with Gio

`anim.Spring` in the library is critically damped, with one `Omega`. That covers the ratio
1 springs: the page is `Omega` 31.6 (√1000), and the drawer is the same. It cannot
overshoot, so a dialog and a sheet need this one:

```go
package adwaita

import (
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"
)

// Spring moves one value as a libadwaita spring does. Ratio is 1 or less.
type Spring struct {
	Ratio, Mass, Stiffness, Epsilon float64
	Clamp                           bool // stop at the first arrival: for what closes

	from, to, push, value, speed float64
	start                        time.Time
}

// At returns the place and the speed at t seconds of a move.
func (s *Spring) At(t, from, to, v0 float64) (value, speed float64) {
	natural := math.Sqrt(s.Stiffness / s.Mass)
	decay := s.Ratio * natural
	swing := natural * math.Sqrt(max(0, 1-s.Ratio*s.Ratio))
	x0, sin := from-to, t
	if swing > 1e-6 {
		sin = math.Sin(swing*t) / swing
	}
	cos, fade, push := math.Cos(swing*t), math.Exp(-decay*t), decay*x0+v0
	return to + fade*(x0*cos+push*sin), fade * (v0*cos - (decay*push+swing*swing*x0)*sin)
}

// Go starts a move from where the value is, at the speed it has.
func (s *Spring) Go(gtx layout.Context, to float64) {
	s.from, s.to, s.push, s.start = s.value, to, s.speed, gtx.Now
}

// Value advances to gtx.Now and asks for another frame only while moving.
func (s *Spring) Value(gtx layout.Context) float32 {
	if s.value == s.to && s.speed == 0 {
		return float32(s.to)
	}
	t := gtx.Now.Sub(s.start).Seconds()
	value, speed := s.At(t, s.from, s.to, s.push)
	rest := -math.Log(s.Epsilon) / (s.Ratio * math.Sqrt(s.Stiffness/s.Mass))
	arrived := s.Clamp && (s.to-value)*math.Copysign(1, s.to-s.from) <= s.Epsilon
	if anim.Reduced() || arrived || !s.Clamp && t >= rest {
		value, speed = s.to, 0
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}
	s.value, s.speed = value, speed
	return float32(value)
}
```

A row of a boxed list. Only the first and last row carry the card's corner:

```go
package adwaita

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// BoxedRow lays content in one row of a boxed list: 54 tall and the line under it, with the
// card's 12 corner on the first and last row only.
func BoxedRow(gtx layout.Context, card, line color.NRGBA, first, last bool, content layout.Widget) layout.Dimensions {
	height, radius := gtx.Dp(54), gtx.Dp(12)
	if !last {
		height += gtx.Dp(1)
	}
	size := image.Pt(gtx.Constraints.Max.X, height)
	shape := clip.RRect{Rect: image.Rectangle{Max: size}}
	if first {
		shape.NW, shape.NE = radius, radius
	}
	if last {
		shape.SW, shape.SE = radius, radius
	}
	defer shape.Push(gtx.Ops).Pop()
	paint.Fill(gtx.Ops, card)
	if !last {
		rule := clip.Rect{Min: image.Pt(0, height-gtx.Dp(1)), Max: size}
		paint.FillShape(gtx.Ops, line, rule.Op())
	}
	gtx.Constraints = layout.Exact(image.Pt(size.X, gtx.Dp(54)))
	layout.Inset{Left: unit.Dp(14), Right: unit.Dp(14)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, content)
	})
	return layout.Dimensions{Size: size}
}
```

Notes for Gio:

- `anim.Tween` defaults to Lithic's chisel curve. Set `Ease`: `anim.EaseOutCubic` is
  the switch's, and 1 - (1 - t)² is close to ease-out-quad for a wash.
- `th.Corner` and `th.Planes` give the style's shapes and planes. Take a wash from
  `th.R.Fg` with its alpha.
- Gio has no blurred shadow. Use a 1 px ring at 3 percent and a soft rectangle under it,
  or the ring alone.
- Read `gtx.Now` once per frame. Two springs in one frame must see the same time.

## Web

CSS can play a spring through `linear()`, which takes sampled points and allows overshoot.
One helper makes both the position and the easing:

```js
// A spring as libadwaita defines one: damping ratio, mass, stiffness. ratio is 1 or less,
// times are milliseconds, v0 is the start speed in whole moves per second.
export function spring({ ratio = 1, mass = 1, stiffness, epsilon = 0.001, clamp = false }) {
  const natural = Math.sqrt(stiffness / mass);
  const decay = ratio * natural;
  const swing = natural * Math.sqrt(Math.max(0, 1 - ratio * ratio));
  const at = (ms, v0 = 0) => {
    const t = ms / 1000, push = v0 - decay;
    const wave = swing > 1e-6
      ? (push / swing) * Math.sin(swing * t) - Math.cos(swing * t)
      : push * t - 1;
    return 1 + Math.exp(-decay * t) * wave;
  };
  let duration = Math.trunc((-Math.log(epsilon) / decay) * 1000);
  if (clamp)
    for (duration = 1; 1 - at(duration) > epsilon; duration++);
  return { at, duration };
}

// The same spring as a CSS timing function, for a transition or element.animate().
export function springEasing(options, points = 40) {
  const { at, duration } = spring(options);
  const stops = Array.from({ length: points + 1 }, (_, i) =>
    i === points ? "1" : at((duration * i) / points).toFixed(4));
  return { duration, easing: `linear(${stops.join(", ")})` };
}
```

Use it with the Web Animations API, which can start from the painted value:

```js
import { springEasing } from "./spring.js";

const open = springEasing({ ratio: 0.62, mass: 1, stiffness: 500, epsilon: 0.01 });
card.animate([{ scale: 0.8 }, { scale: 1 }], open);
card.animate([{ opacity: 0 }, { opacity: 1 }], open);
```

A button and a boxed list. The wash is one number per state:

```css
.adw-button {
  --fill-at: 10;
  box-sizing: border-box;
  min-block-size: 34px;
  padding: 5px 17px;
  border: 0;
  border-radius: 9px;
  font-weight: 700;
  color: var(--lithic-fg);
  /* light text is drawn at 80%, so its washes are too; palette.js sets the colour scheme */
  background-color: light-dark(
    color-mix(in srgb, var(--lithic-fg) calc(var(--fill-at) * 0.8%), transparent),
    color-mix(in srgb, var(--lithic-fg) calc(var(--fill-at) * 1%), transparent));
  outline: 0 solid transparent;
  outline-offset: 4px; /* the ring comes in from 4 px further out */
  transition: 200ms cubic-bezier(0.25, 0.46, 0.45, 0.94);
  transition-property: background-color, outline-color, outline-width, outline-offset;
}
.adw-button:hover { --fill-at: 15; }
.adw-button:active { --fill-at: 30; }
.adw-button:focus-visible { outline: 2px solid var(--lithic-sel); outline-offset: -2px; }
.adw-button:disabled { opacity: 0.5; }
.adw-button.suggested { color: var(--lithic-on-gold); background-color: var(--lithic-gold); }
.adw-button.suggested:focus-visible { outline-offset: 1px; }

.adw-list {
  margin: 0;
  padding: 0;
  list-style: none;
  border-radius: 12px;
  background: var(--lithic-stone4);
  box-shadow: 0 0 0 1px rgb(0 0 6 / 3%), 0 1px 3px 1px rgb(0 0 6 / 7%), 0 2px 6px 2px rgb(0 0 6 / 3%);
}
.adw-list > li {
  display: flex;
  align-items: center;
  gap: 6px;
  min-block-size: 54px;
  padding-inline: 14px;
}
.adw-list > li + li { border-block-start: 1px solid var(--lithic-vein); }

@media (prefers-reduced-motion: reduce) {
  .adw-button { transition: none; }
}
```

Notes for the web:

- Use `outline` for the ring. It takes no space and follows the corner.
- `light-dark()` follows the element's `color-scheme`, which `library/web/palette.js` sets.
- In Wails, test in the packaged WebKitGTK window. Chromium showing it right proves nothing
  there.
- In React and Svelte keep the native element: `button`,
  `input type="checkbox" role="switch"`, `dialog`. `showModal()` gives the focus trap,
  Escape and the top layer.

## Compare with the real thing

A GTK program is the best reference. This lists the size of any stock widget, with no
window on the reader's screen and none of their theme:

```sh
env XDG_CONFIG_HOME=$(mktemp -d -p /var/tmp) GSETTINGS_BACKEND=memory ADW_DISABLE_PORTAL=1 \
    GDK_BACKEND=x11 GSK_RENDERER=cairo ADW_DEBUG_COLOR_SCHEME=prefer-light \
    xvfb-run -a python3 measure.py
```

```python
import gi
gi.require_version("Adw", "1")
from gi.repository import Adw, GLib, Gtk

Adw.init()
rows = Gtk.ListBox(selection_mode=Gtk.SelectionMode.NONE, css_classes=["boxed-list"])
widgets = {
    "button": Gtk.Button(label="Save"),
    "switch": Gtk.Switch(),
    "list": rows,
}
box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
for widget in widgets.values():
    widget.set_halign(Gtk.Align.START)
    box.append(widget)
for title in ("One", "Two"):
    widgets[f"row {title}"] = row = Adw.SwitchRow(title=title)
    rows.append(row)

loop = GLib.MainLoop()


def report():
    for name, widget in widgets.items():
        _, rect = widget.compute_bounds(box)
        print(f"{name:10} {rect.get_width():g} x {rect.get_height():g}")
    loop.quit()


Adw.Window(content=box, default_width=600, default_height=400).present()
GLib.timeout_add(500, report)
loop.run()
```

`XDG_CONFIG_HOME` matters. A Ryoku desktop themes GTK through `~/.config/gtk-4.0`, so
without it you measure Ryoku's colours. `ADW_DEBUG_HIGH_CONTRAST=1` and
`ADW_DEBUG_ACCENT_COLOR=teal` show the other looks. It needs PyGObject, libadwaita and
Xvfb.

For Ryoku's own side, render privately as [Lithic's page](../lithic/working.md#verify)
shows, with `LITHIC_DESIGN=adwaita`.

## How the snippets were checked

On 2026-12-13, from files in scratch, and pasted here unchanged.

| Snippet | Check | Result |
|---|---|---|
| reference | `AdwSpringAnimation` of libadwaita 1.10.0, 11 springs of ratio 1 or less, every 25 ms | the values in [motion.md](motion.md#the-maths) |
| `AdwSpring.qml` | `qmltestrunner`, Qt 6.12.1, offscreen: values, speed, overshoot, clamp, reduced motion | largest difference 2.2e-16 |
| `BoxedSwitchRow.qml` | the same run: 55 and 54 tall, click on the row, click on the switch, Space; looked at in light | pass |
| `adw_spring.h` | `g++ -std=c++20 -Wall -Wextra`, Qt 6.12.1: values, durations, curve peak 1.084 | 2.2e-16 |
| `spring.go`, `row.go` | `go vet` and `go test` against the library in this repository | 2.2e-16 |
| `spring.js` | node 26: values and durations | 2.2e-16 |
| `adwaita.css`, `linear()` | headless Chromium: button 34, rows 54 and 55, wash 8% in light and 10% in dark, mid-move scale 1.0159 | pass |
| dialog in QML | `qmltestrunner`: peak 1.017, reopened while closing, ends at 0.8 and clear | pass |
| dialog on the web | headless Chromium: peak 1.0166, opacity never over 1 | pass |
| `measure.py` | libadwaita 1.10.0 and GTK 4.24.2 under Xvfb | button 34, row 54, switch 46 × 26 |

Not checked: the CSS in WebKitGTK, and the QML and Gio rows in a running Ryoku window.
