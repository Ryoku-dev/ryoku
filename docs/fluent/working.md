# Working

How to draw Fluent in each stack. Use the shared library first: it reads the reader's style
and colours and draws all four styles. The code here is for what the library does not draw
yet, and for whoever builds it. The adoption steps are in
[../lithic/working.md](../lithic/working.md); this page adds only what Fluent needs.

Every block below was taken from a file that was run. What was checked is written under it.

## Before you write

1. Find the part in [components.md](components.md) and draw the library's version of it.
2. Colour from roles with a share ([palette.md](palette.md#which-ryoku-role-draws-it)).
   No colour values, apart from the black and white the shares are made of.
3. Take the corner from the library by the part's name. Radii below are written out only to
   be read.
4. Take durations through `Lithic.duration()` or the stack's own reduced motion test.
5. Draw light and dark, on Ryoku's colours and the wallpaper's.

## Three traps

- **A border that is one colour is not Fluent.** The ring needs its heavy edge, and that edge
  changes side with the mode.
- **Fills are translucent.** A gradient laid behind a translucent fill shows through it. The
  ring must be an actual ring, cut out in the middle.
- **Half pixels.** A 1 px ring at a scale of 1.25 or 1.5 must land on device pixels or it turns
  into a grey blur. Round the line, not the control.

## QML

Qt 6.8 or later, for `PathRectangle`. Put the three files in one folder.

### The control border

```qml
// FluentEdge.qml: the one pixel control border with its heavier edge
import QtQuick
import QtQuick.Shapes

Shape {
    id: edge
    property real radius: 4
    property color rest: "#12ffffff"     // most of the ring
    property color heavy: "#18ffffff"    // the edge that catches the eye
    property bool heavyBelow: false      // light mode and accent fills put it below

    preferredRendererType: Shape.CurveRenderer
    ShapePath {
        strokeWidth: -1
        fillRule: ShapePath.OddEvenFill
        fillGradient: LinearGradient {
            y1: edge.heavyBelow ? edge.height : 0
            y2: edge.heavyBelow ? edge.height - 3 : 3
            GradientStop { position: 0.33; color: edge.heavy }
            GradientStop { position: 1; color: edge.rest }
        }
        PathRectangle { width: edge.width; height: edge.height; radius: edge.radius }
        PathRectangle {
            x: 1; y: 1
            width: edge.width - 2; height: edge.height - 2
            radius: edge.radius - 1
        }
    }
}
```

The same item draws every outline with an edge. For a text field use 2 px and a stop of 0.5
in place of 3 and 0.33, with `heavyBelow: true`.

### A button

```qml
// FluentButton.qml
import QtQuick
import QtQuick.Templates as T
import Lithic

T.Button {
    id: root
    property bool accent: false
    readonly property bool dark: Lithic.dark
    readonly property color base: accent ? Lithic.sel : dark ? Lithic.fg : "#ffffff"
    readonly property real share: accent ? (!enabled ? 0.2 : down ? 0.8 : hovered ? 0.9 : 1)
        : dark ? (!enabled ? 0.04 : down ? 0.03 : hovered ? 0.08 : 0.06)
        : (!enabled || down ? 0.3 : hovered ? 0.5 : 0.7)

    implicitHeight: 32
    implicitWidth: Math.max(implicitHeight, label.implicitWidth + 24)
    hoverEnabled: true
    focusPolicy: Qt.StrongFocus

    background: Rectangle {
        radius: 4
        color: Lithic.alpha(root.base, root.share)
        Behavior on color { ColorAnimation { duration: Lithic.duration(83) } }
        FluentEdge {
            anchors.fill: parent
            visible: !(root.accent && root.down)
            heavyBelow: root.accent || !root.dark
            rest: root.accent ? Lithic.alpha(Lithic.onSel, 0.08) : Lithic.alpha(Lithic.fg, 0.07)
            heavy: root.down ? rest
                : root.accent ? Lithic.alpha("#000000", root.dark ? 0.14 : 0.4)
                : Lithic.alpha(Lithic.fg, root.dark ? 0.09 : 0.16)
        }
        Rectangle {                      // focus, outer ring: 2 px of ink
            anchors { fill: parent; margins: -3 }
            visible: root.visualFocus
            radius: 7
            color: "transparent"
            border { width: 2; color: Lithic.fg }
        }
        Rectangle {                      // focus, inner ring: 1 px of the other tone
            anchors { fill: parent; margins: -1 }
            visible: root.visualFocus
            radius: 5
            color: "transparent"
            border { width: 1; color: Lithic.alpha(Lithic.ground, 0.7) }
        }
    }
    contentItem: Text {
        id: label
        text: root.text
        font { family: Lithic.font.sans; pixelSize: 14 }
        color: !root.enabled ? Lithic.alpha(Lithic.fg, 0.36)
            : root.accent ? Lithic.onSel : root.down ? Lithic.fg2 : Lithic.fg
        horizontalAlignment: Text.AlignHCenter
        verticalAlignment: Text.AlignVCenter
    }
}
```

`accent: true` is the one default action. The fill animates; the ring and the text do not.

### The selection pill

```qml
// FluentPill.qml: the selection mark beside a column of items
import QtQuick
import Lithic

Item {
    id: pill
    property real target: 0              // the y the mark rests at
    property real lead: 0                // the edge that leaves first
    property real trail: 0               // the edge that follows
    readonly property real size: 16
    property real from: 0
    property bool ready: false

    onTargetChanged: {
        if (!ready)
            return;
        flight.stop();
        lead = trail = from;             // an unfinished move lands before the next one
        from = target;
        if (Lithic.reduceMotion)
            lead = trail = target;
        else
            flight.start();
    }
    Component.onCompleted: { lead = trail = from = target; ready = true; }

    SequentialAnimation {
        id: flight
        NumberAnimation {
            target: pill; property: "lead"; to: pill.target; duration: 200
            easing { type: Easing.BezierSpline; bezierCurve: [0.9, 0.1, 1, 0.2, 1, 1] }
        }
        NumberAnimation {
            target: pill; property: "trail"; to: pill.target; duration: 400
            easing { type: Easing.BezierSpline; bezierCurve: [0.1, 0.9, 0.2, 1, 1, 1] }
        }
    }
    Rectangle {
        width: 3
        radius: 1.5
        y: Math.min(pill.lead, pill.trail)
        height: pill.size + Math.abs(pill.lead - pill.trail)
        color: Lithic.sel
    }
}
```

Place it over the column, 4 from the left, and set `target` to the chosen row's `y` plus half
of what is left of its height after 16. It holds no item, so a list that recycles rows does
not matter.

**Checked:** `qmltestrunner` 6.12.1, offscreen, with the repository's `Lithic` module, in
`LITHIC_MODE=dark` and `light`. The button is 32 high; the ring's top is the brighter edge in
dark mode and its bottom the darker edge in light mode, read from pixels; the pill's leading
end arrives while the other is still on its way, and both are there after the run; with
`Lithic.reduceMotion` it is there at once.

```bash
QT_QPA_PLATFORM=offscreen LITHIC_DESIGN=fluent LITHIC_MODE=light \
  /usr/lib/qt6/bin/qmltestrunner -import docs/lithic/library/qml -input tst_fluent.qml
```

`/usr/bin/qmltestrunner` may be the one from Qt 5. It fails with "Library import requires a
version".

### Shadows

Use `RectangularShadow` (Qt 6.9) or `MultiEffect`, under the surface and outside its clip, with
the numbers from [design.md](design.md#elevation). A dialog needs two shadows. Draw the
1 px outline as well: in dark mode it does most of the work.

## C++

For the shared plugin, or a list with hundreds of controls.

### The shadow recipe

```cpp
// fluentshadow.h: WinUI's drop shadow recipe as numbers any renderer can use
#pragma once
#include <algorithm>

struct FluentShadow {
    double keyBlur = 0, keyY = 0, keyAlpha = 0;              // the directional shadow
    double ambientBlur = 0, ambientY = 0, ambientAlpha = 0;  // only above depth 32
};

// depth is the z a surface floats at: tooltip 16, flyout 32, dialog 128
inline FluentShadow fluentShadow(double depth, bool dark)
{
    const double e = std::min(64.0, depth / 2);
    if (e < 2)
        return {};
    if (e <= 16)
        return {e, e / 2, dark ? 0.26 : std::min(e / 100 + 0.06, 0.14), 0, 0, 0};
    return {e, e / 2, dark ? 0.37 : 0.19, e / 3, 2, dark ? 0.37 : 0.15};
}
```

### The border as one node

```cpp
// fluentedge.h: the one pixel border as one scene graph node, for lists with many controls
#pragma once
#include <QQuickItem>
#include <QSGGeometryNode>
#include <QSGVertexColorMaterial>
#include <QtMath>
#include <array>

class FluentEdge : public QQuickItem
{
    Q_OBJECT
    QML_ELEMENT
    Q_PROPERTY(QColor rest MEMBER m_rest NOTIFY changed)
    Q_PROPERTY(QColor heavy MEMBER m_heavy NOTIFY changed)
    Q_PROPERTY(qreal radius MEMBER m_radius NOTIFY changed)
    Q_PROPERTY(bool heavyBelow MEMBER m_below NOTIFY changed)

public:
    explicit FluentEdge(QQuickItem *parent = nullptr) : QQuickItem(parent)
    {
        setFlag(ItemHasContents);
        connect(this, &FluentEdge::changed, this, &QQuickItem::update);
    }

Q_SIGNALS:
    void changed();

protected:
    void geometryChange(const QRectF &now, const QRectF &before) override
    {
        QQuickItem::geometryChange(now, before);
        update();
    }

    QSGNode *updatePaintNode(QSGNode *old, UpdatePaintNodeData *) override
    {
        constexpr int steps = 8, count = (4 * (steps + 1) + 1) * 2;
        auto *node = static_cast<QSGGeometryNode *>(old);
        if (!node) {
            node = new QSGGeometryNode;
            auto *geometry = new QSGGeometry(QSGGeometry::defaultAttributes_ColoredPoint2D(), count);
            geometry->setDrawingMode(QSGGeometry::DrawTriangleStrip);
            node->setGeometry(geometry);
            node->setMaterial(new QSGVertexColorMaterial);
            node->setFlags(QSGNode::OwnsGeometry | QSGNode::OwnsMaterial);
        }
        auto *point = node->geometry()->vertexDataAsColoredPoint2D();
        const qreal w = width(), h = height(), r = qMin(m_radius, qMin(w, h) / 2);
        const std::array<QPointF, 4> centre{{{w - r, h - r}, {r, h - r}, {r, r}, {w - r, r}}};
        for (int i = 0; i < count / 2; ++i) {
            const int corner = (i / (steps + 1)) % 4;
            const qreal turn = M_PI_2 * (corner + qreal(i % (steps + 1)) / steps);
            for (const qreal reach : {r, r - 1}) {
                const qreal x = centre[corner].x() + reach * qCos(turn);
                const qreal y = centre[corner].y() + reach * qSin(turn);
                const QColor c = at(m_below ? h - y : y);
                (point++)->set(float(x), float(y), uchar(c.red() * c.alphaF()),
                               uchar(c.green() * c.alphaF()), uchar(c.blue() * c.alphaF()),
                               uchar(c.alpha()));
            }
        }
        node->markDirty(QSGNode::DirtyGeometry);
        return node;
    }

private:
    // full for the first pixel, gone by the third
    QColor at(qreal distance) const
    {
        const qreal t = qBound(0.0, (distance - 1) / 2, 1.0);
        auto mix = [t](int a, int b) { return int(a + (b - a) * t); };
        return QColor(mix(m_heavy.red(), m_rest.red()), mix(m_heavy.green(), m_rest.green()),
                      mix(m_heavy.blue(), m_rest.blue()), mix(m_heavy.alpha(), m_rest.alpha()));
    }

    QColor m_rest{255, 255, 255, 18}, m_heavy{255, 255, 255, 24};
    qreal m_radius = 4;
    bool m_below = false;
};
```

One strip of triangles with a colour at each corner, so a thousand controls add no textures and
can be batched. It has no smoothing of its own: give the window a multisampled surface
(`QSurfaceFormat::setSamples(4)`) or the corners will look stepped. The colours change only in
the last 3 px because the vertices lie on the corners; keep the radius at 3 or more.

**Checked:** compiled as C++20 with `-Wall -Wextra` against Qt 6.12.1 with no warnings from
these files. The recipe was tested at depths 2, 16, 32 and 128. The node was drawn on OpenGL
under Xvfb and its four edges read back.

## Go with Gio

```go
// edge.go: Fluent's control border and shadow recipe in Gio
package fluent

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Edge paints a one dp ring inside size: rest all the way round, heavy on the top edge,
// or on the bottom one when below is set. The change runs from 1 to 3 dp off that edge.
func Edge(gtx layout.Context, size image.Point, radius unit.Dp, rest, heavy color.NRGBA, below bool) {
	line := float32(max(gtx.Dp(1), 1))
	near, far := line, 3*line
	if below {
		near, far = float32(size.Y)-line, float32(size.Y)-3*line
	}
	inset := int(line) / 2
	ring := clip.UniformRRect(image.Rectangle{Min: image.Pt(inset, inset), Max: size.Sub(image.Pt(inset, inset))}, gtx.Dp(radius)-inset)
	outer := clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius)).Push(gtx.Ops)
	stroke := clip.Stroke{Path: ring.Path(gtx.Ops), Width: 2*line - 2*float32(inset)}.Op().Push(gtx.Ops)
	paint.LinearGradientOp{
		Stop1: f32.Pt(0, near), Color1: heavy,
		Stop2: f32.Pt(0, far), Color2: rest,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	stroke.Pop()
	outer.Pop()
}
```

Draw the fill first with `kit.Fill`, then the edge over it, then the label. `size` is in
pixels and the ring is always whole pixels. Ink for the disabled state is a colour, not an
opacity layer.

Use one `widget.Clickable` for the whole control. Keep the hit area at 32 dp when the drawing
is smaller. For the pill, animate its two ends with the times in
[motion.md](motion.md#the-navigation-pill) and ask for a frame only until it lands.

**Checked:** `go test` with gioui.org v0.10.3, the library's version, through
`gpu/headless` at scales of 1 and 2. The bottom line is the darkest, the ring is one dp at
both scales and the middle is untouched.

## Web

CSS and one function, for Chromium and for WebKitGTK, which Wails uses on Linux.

```css
/* fluent.css: a Fluent button on Ryoku's roles */
.fluent-button {
  --fill: color-mix(in srgb, var(--fg) 6%, transparent);
  --rest: color-mix(in srgb, var(--fg) 7%, transparent);
  --heavy: color-mix(in srgb, var(--fg) 9%, transparent);
  --toward: to bottom;                  /* dark: the bright edge is the top one */
  position: relative;
  box-sizing: border-box;
  min-height: 32px;
  padding: 5px 12px 6px;
  border: 0;
  border-radius: 4px;
  background: var(--fill);
  color: var(--fg);
  font: 400 14px/20px var(--font-sans, system-ui);
  transition: background-color 83ms linear;
}
.fluent-button::before {                /* the ring, cut out so the fill stays see-through */
  content: "";
  position: absolute;
  inset: 0;
  padding: 1px;
  border-radius: inherit;
  pointer-events: none;
  background: linear-gradient(var(--toward), var(--heavy) 1px, var(--rest) 3px);
  mask: linear-gradient(#000 0 0) content-box exclude, linear-gradient(#000 0 0);
}
.fluent-button:hover { --fill: color-mix(in srgb, var(--fg) 8%, transparent); }
.fluent-button:active {
  --fill: color-mix(in srgb, var(--fg) 3%, transparent);
  --heavy: var(--rest);
  color: var(--fg2);
}
[data-mode="light"] .fluent-button {
  --fill: rgb(255 255 255 / 70%);
  --rest: color-mix(in srgb, var(--fg) 6%, transparent);
  --heavy: color-mix(in srgb, var(--fg) 16%, transparent);
  --toward: to top;                     /* light: the dark edge is the bottom one */
}
[data-mode="light"] .fluent-button:hover { --fill: rgb(255 255 255 / 50%); }
[data-mode="light"] .fluent-button:active { --fill: rgb(255 255 255 / 30%); --heavy: var(--rest); }
.fluent-button:disabled { opacity: 1; color: color-mix(in srgb, var(--fg) 36%, transparent); }
.fluent-button:focus-visible {
  outline: 2px solid var(--fg);
  outline-offset: 1px;
  box-shadow: 0 0 0 1px var(--ground);
}
@media (prefers-reduced-motion: reduce) { .fluent-button { transition: none; } }
@media (forced-colors: active) {
  .fluent-button { border: 1px solid ButtonText; }
  .fluent-button::before { display: none; }
}
```

`--fg`, `--fg2` and `--ground` stand for the palette's variables; with the shared library use
its names (`docs/lithic/library/web/tokens.css`).

### The pill

```js
// pill.js: move the selection mark from one item to the next
export function movePill(mark, from, to, size = 16) {
  mark.getAnimations().forEach((running) => running.finish());
  mark.style.transform = `translateY(${to}px)`;
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) return null;
  const top = Math.min(from, to);
  const reach = Math.abs(to - from) + size;
  return mark.animate([
    { transform: `translateY(${from}px)`, height: `${size}px`, easing: "cubic-bezier(0.9, 0.1, 1, 0.2)" },
    { offset: 1 / 3, transform: `translateY(${top}px)`, height: `${reach}px`, easing: "cubic-bezier(0.1, 0.9, 0.2, 1)" },
    { transform: `translateY(${to}px)`, height: `${size}px` },
  ], 600);
}
```

`finish()` on the running animation is Fluent's own rule: a new choice lands the old one first.
The mark is 3 px wide, so its height can animate without moving anything else on the page.

**Checked:** Chromium, headless, and WebKitGTK 2.54.3 under Xvfb, with the same results. The
button is 32 high. A screenshot of each mode has the heavy edge where it belongs: below in
light mode, above in dark. The pill is 16 high at the start, 136 high after 200 ms for a move
of 120, and 16 high at the new place at the end. The focus and forced colours rules were not
exercised.

### Svelte, React and Electron

- In Svelte put the class on a real `<button>` and call `movePill()` from an `$effect` that
  remembers the last position.
- In React do not add Fluent UI React to get the look. Its tokens are the web's Fluent, with
  other corners and times. Use this CSS.
- In Electron draw the planes solid, as everywhere in Ryoku. Do not ask the window for Mica.

## Look at the result

1. Put the window beside a Windows 11 Settings screenshot in the same mode. Compare cards,
   the pill, a switch and the bottom edge of a button.
2. Turn the mode over while a control is hovered. The heavy edge must change side.
3. Use the wallpaper's palette in light mode. Cards must be the lightest plane.
4. Put one control at a scale of 1.25 and look at its ring with a magnifier.
5. Go through [checklist.md](checklist.md).
