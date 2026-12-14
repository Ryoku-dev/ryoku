# Working

How to build a Material 3 part, and make it move, in each stack Ryoku uses: QML, C++ in Qt
Quick, Go with Gio, the web (Svelte in Wails, React in Electron) and the terminal.

Sizes and colours live in [components.md](components.md) and [palette.md](palette.md), and
the springs in [motion.md](motion.md). This page is about drawing them well. The numbers
inside a snippet come from those pages; if one differs, the page wins.

Every snippet here was run on 2026-12-13. [How it was checked](#how-the-snippets-were-checked)
says how, and what was not.

## Contents

- [Order of work](#order-of-work) and [what each stack does](#what-each-stack-does)
- [QML](#qml), [C++ in Qt Quick](#c-in-qt-quick), [Go with Gio](#go-with-gio),
  [Web](#web), [Terminal](#terminal)
- [Performance traps](#performance-traps), with measurements
- [Check it](#check-it)
- [Learn from these](#learn-from-these): shells, libraries and what each gets wrong
- [Agent skills](#agent-skills) worth reading, and their mistakes
- [Where the sources disagree](#where-the-sources-disagree) and [Sources](#sources)

## Order of work

1. **Look for the part in the library.** [components.md](components.md) names the QML, web
   and Go type of each one. Use it: it already follows all four styles. Build by hand only
   to change the library, or for a part it lacks.
2. **Take roles, never values.** The snippets hold baseline purple as literals so that each
   file runs alone. In Ryoku every one of them is a role from [palette.md](palette.md).
3. **Draw the still states first:** rest, hover, focus, pressed, selected, disabled. Most
   faults are a wrong corner or a doubled layer, and motion hides them.
4. **Let the part own its corner.** One number drives the fill, the state layer and the
   focus ring. Three copies of it drift apart in the middle of a morph.
5. **Add the spring** from [motion.md](motion.md#part-by-part): spatial for place, size and
   corner, effects for colour and opacity.
6. **Clamp what is drawn, not the spring.** A spatial spring passes its target, so a radius
   can fall below 0 or rise above half the height.
7. **Turn on reduced motion** and check that every state still reads.
8. **Measure it at rest.** Nothing may ask for a frame when nothing moves.

## What each stack does

| Part | QML | Gio | Web |
|---|---|---|---|
| State layer | a `Rectangle` with the same corners | an opaque mix of fill and ink | a background gradient |
| Ripple | a radial gradient filling a rounded path | a disc inside the part's clip | a radial gradient with animated `@property` numbers |
| Corner morph | `radius` bound to a spring | `clip.RRect` each frame | `border-radius` with `linear()` |
| Connected group | `topLeftRadius` and the other three | the four corners of `clip.RRect` | logical corner properties |
| Shadow | two `RectangularShadow` | one blurred picture, kept | one `box-shadow` with two parts |
| Wave | a fragment shader | a recorded stroke, slid | an SVG path, slid |
| Loading | `Shape`, or a scene graph node | `clip.Path` | SVG `d` attribute |
| Symbol axes | `font.variableAxes`, fixed values | none: outlines made ahead of time | `font-variation-settings` |

Two rules hold everywhere. **Cut the layer by geometry, not by a mask.** A mask needs its own
texture, and clipping to a rectangle leaves square corners of colour showing. **Draw one layer,
the strongest state.** Hover under press adds up to 18 %.

## QML

The shared library already has `Ripple.qml` (used by `CutRect.qml`), `Lithic.style` for the
numbers and `Lithic.duration()` for reduced motion. The recipes below use only Qt, so they show
the whole technique.

### The spring

Save `step()` from [motion.md](motion.md#build-it) as `spring.js`, with `.pragma library` as
its first line. This drives it. The `ready` flag stops a part from springing in from zero when
it is created.

```qml
// Spring.qml: motion.md's step() on the frame clock; it starts at rest on its target.
import QtQuick
import "spring.js" as Physics

FrameAnimation {
    id: root

    property real target: 0
    property real damping: 0.6
    property real stiffness: 800
    property real epsilon: 0.05     // in the value's unit: 0.05 of a pixel, 0.002 of a share
    property bool reduced: false    // Lithic.reduceMotion in Ryoku
    property real value: 0
    property real velocity: 0
    property bool ready: false

    function settle() { value = target; velocity = 0; stop(); }

    onReducedChanged: if (reduced) settle()
    onTargetChanged: !ready || reduced ? settle() : start()
    onTriggered: {
        [value, velocity] = Physics.step(value, velocity, target, damping, stiffness, Math.min(frameTime, 0.064));
        if (Math.abs(value - target) < epsilon && Math.abs(velocity) < epsilon * Math.sqrt(stiffness))
            settle();
    }
    Component.onCompleted: { settle(); ready = true; }
}
```

### State layer and ripple

The ripple is a gradient inside a path with the part's own corners. There is no mask, no clip
and no texture, and the `Loader` means a still button costs one invisible rectangle, which Qt
does not draw at all.

```qml
// StateLayer.qml: hover, focus and the ripple, cut by geometry, never by a mask.
pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Shapes

Item {
    id: root

    property color ink: "#ffffff"          // the content colour of the surface
    property real leftRadius: 0
    property real rightRadius: leftRadius
    property bool hovered: false
    property bool focused: false           // keyboard focus only
    property bool pressed: false
    property point at                      // where the press landed
    readonly property bool busy: grow.running || fade.running || pressed

    property real grown: 0                 // 0..1 over 450 ms
    property real centring: 0
    property real alpha: 0

    anchors.fill: parent

    onPressedChanged: {
        if (pressed) {
            fade.stop();
            grow.restart();
        } else {
            fade.restart();
        }
    }

    Rectangle {
        anchors.fill: parent
        topLeftRadius: root.leftRadius; bottomLeftRadius: root.leftRadius
        topRightRadius: root.rightRadius; bottomRightRadius: root.rightRadius
        color: root.ink
        opacity: root.focused ? 0.10 : root.hovered ? 0.08 : 0
        Behavior on opacity { NumberAnimation { duration: 150 } }
    }

    ParallelAnimation {
        id: grow
        NumberAnimation {
            target: root; property: "grown"; from: 0; to: 1; duration: 450
            easing.type: Easing.BezierSpline; easing.bezierCurve: [0.2, 0, 0, 1, 1, 1]
        }
        NumberAnimation { target: root; property: "centring"; from: 0; to: 1; duration: 450 }
        NumberAnimation { target: root; property: "alpha"; from: 0; to: 0.10; duration: 75 }
    }
    SequentialAnimation {                  // a quick tap still shows for 225 ms
        id: fade
        PauseAnimation { duration: Math.max(0, 225 - 450 * root.centring) }
        NumberAnimation { target: root; property: "alpha"; to: 0; duration: 150 }
    }

    Loader {
        anchors.fill: parent
        active: root.busy
        sourceComponent: Shape {
            id: shape
            readonly property real r0: Math.max(width, height) * 0.3
            readonly property real r1: Math.hypot(width, height) / 2 + 10
            readonly property real r: r0 + (r1 - r0) * root.grown
            readonly property real cx: root.at.x + (width / 2 - root.at.x) * root.centring
            readonly property real cy: root.at.y + (height / 2 - root.at.y) * root.centring
            readonly property color on: Qt.alpha(root.ink, root.alpha)
            preferredRendererType: Shape.CurveRenderer

            ShapePath {
                strokeWidth: -1
                fillGradient: RadialGradient {
                    centerX: shape.cx; centerY: shape.cy; centerRadius: shape.r
                    focalX: shape.cx; focalY: shape.cy
                    GradientStop { position: 0; color: shape.on }
                    GradientStop { position: 0.97; color: shape.on }
                    GradientStop { position: 1; color: Qt.alpha(root.ink, 0) }
                }
                PathRectangle {
                    width: shape.width; height: shape.height
                    topLeftRadius: root.leftRadius; bottomLeftRadius: root.leftRadius
                    topRightRadius: root.rightRadius; bottomRightRadius: root.rightRadius
                }
            }
        }
    }
}
```

- `leftRadius` and `rightRadius` are enough for every part here. `Item` already owns final
  members named `left`, `right` and `layer`, so a property of that name does not load.
- The 3 % ramp at the end of the gradient is the antialiasing. Without it the edge is jagged.
- `Shape.CurveRenderer` smooths its own outline. The default renderer needs multisampling.
- A library part passes `Lithic.reduceMotion` down and sets the layer without the growth.

### Button that changes corner

```qml
// PressButton.qml: 40 tall, round at rest, 8 pressed.
import QtQuick
import QtQuick.Templates as T

T.Button {
    id: root
    property color fill: "#6750a4"
    property color ink: "#ffffff"
    readonly property real corner: Math.max(0, Math.min(height / 2, round.value))

    implicitWidth: label.implicitWidth + leftPadding + rightPadding
    implicitHeight: 40
    leftPadding: 16; rightPadding: 16
    opacity: enabled ? 1 : 0.38      // a library fades ink 0.38 and fill 0.10 apart

    Spring {
        id: round
        target: root.down ? 8 : root.height / 2
        damping: 1; stiffness: 1600   // effects: the label sits on this shape
    }

    background: Rectangle {
        color: root.fill
        radius: root.corner
        StateLayer {
            ink: root.ink
            leftRadius: root.corner
            hovered: root.hovered; focused: root.visualFocus; pressed: root.down
            at: Qt.point(root.pressX, root.pressY)
        }
    }
    contentItem: Text {
        id: label
        text: root.text
        color: root.ink
        font.pixelSize: 14; font.weight: Font.Medium
        horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter
    }
}
```

`Templates` brings keys, focus, the role and `pressX`. The corner uses the effects spring,
because a label sits on it ([which spring](motion.md#buttons-and-choices)).

### Connected group

Each segment owns its inner corners. Nothing slides between them. The gap is real space, not a
line.

```qml
// ConnectedGroup.qml: one choice; the gap is 2 and the corners tell the state.
pragma ComponentBehavior: Bound
import QtQuick
import QtQuick.Templates as T

Row {
    id: root
    property var model: []
    property int current: 0
    signal chosen(int index)
    spacing: 2

    Repeater {
        model: root.model
        T.Button {
            id: seg
            required property int index
            required property string modelData
            readonly property bool on: index === root.current
            readonly property color ink: on ? "#ffffff" : "#4a4458"
            readonly property bool first: index === 0
            readonly property bool last: index === root.model.length - 1

            height: 40
            implicitWidth: Math.max(48, label.implicitWidth + 32)
            onClicked: root.chosen(index)
            Accessible.role: Accessible.RadioButton
            Accessible.name: modelData
            Accessible.checked: on

            Spring { id: inner; target: seg.down ? 4 : seg.on ? 20 : 8; damping: 0.6; stiffness: 800 }

            background: Rectangle {
                id: plate
                readonly property real start: seg.first ? 20 : Math.max(0, inner.value)
                readonly property real end: seg.last ? 20 : Math.max(0, inner.value)
                color: seg.on ? "#6750a4" : "#e8def8"
                topLeftRadius: start; bottomLeftRadius: start
                topRightRadius: end; bottomRightRadius: end
                StateLayer {
                    ink: seg.ink
                    leftRadius: plate.start; rightRadius: plate.end
                    hovered: seg.hovered; focused: seg.visualFocus; pressed: seg.down
                    at: Qt.point(seg.pressX, seg.pressY)
                }
            }
            contentItem: Text {
                id: label
                text: seg.modelData; color: seg.ink
                font.pixelSize: 14; font.weight: Font.Medium
                horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter
            }
        }
    }
}
```

- `Math.max(0, inner.value)` matters: going from 8 to 4 the spring passes to 3.6, and a small
  resting corner would go negative. Qt limits the other end to half the height by itself.
- Outer corners stay at 20 in every state, pressed too.
- Add arrow keys and one tab stop in a real part. `ButtonGroup` and `KeyNavigation` do it.

### Slider with a tall handle

The track is two pieces with a gap, so nothing is painted under the handle.

```qml
// TallSlider.qml: 16 track, 4 x 44 handle, 6 either side of it.
import QtQuick
import QtQuick.Templates as T

T.Slider {
    id: root
    readonly property real knob: pressed || visualFocus ? 2 : 4
    readonly property real mid: 2 + visualPosition * (width - 4)
    readonly property real lead: Math.max(0, mid - knob / 2 - 6)
    readonly property real tail: Math.min(width, mid + knob / 2 + 6)

    implicitWidth: 240; implicitHeight: 44

    background: Item {
        Rectangle {
            width: root.lead; height: 16; y: 14
            color: "#6750a4"
            topLeftRadius: Math.min(8, width / 2); bottomLeftRadius: topLeftRadius
            topRightRadius: 2; bottomRightRadius: 2
        }
        Rectangle {
            x: root.tail; width: root.width - root.tail; height: 16; y: 14
            color: "#e8def8"
            topLeftRadius: 2; bottomLeftRadius: 2
            topRightRadius: Math.min(8, width / 2); bottomRightRadius: topRightRadius
            Rectangle {
                width: 4; height: 4; radius: 2
                x: parent.width - 8; y: 6
                visible: parent.width >= 12
                color: "#4a4458"
            }
        }
    }
    handle: Rectangle {
        x: root.mid - root.knob / 2
        width: root.knob; height: 44; radius: width / 2
        color: "#6750a4"
    }
}
```

Let `Templates.Slider` work out the value. Never put a spring on `visualPosition`: the handle
must stay under the pointer. Only its width may animate.

### Switch

```qml
// M3Switch.qml: 52 x 32; the handle is 16 off, 24 on, 28 held.
import QtQuick
import QtQuick.Templates as T

T.Switch {
    id: root
    implicitWidth: 52; implicitHeight: 32

    Spring { id: travel; target: root.visualPosition; damping: 0.6; stiffness: 800; epsilon: 0.001 }
    Spring { id: size; target: root.down ? 28 : root.checked ? 24 : 16; damping: 0.6; stiffness: 800 }

    indicator: Rectangle {
        width: 52; height: 32; radius: 16
        color: root.checked ? "#6750a4" : "#e6e0e9"
        border.width: root.checked ? 0 : 2
        border.color: "#79747e"
        Behavior on color { ColorAnimation { duration: 200 } }

        Rectangle {                        // the 40 state layer, drawn under the handle
            width: 40; height: 40; radius: 20
            x: knob.x + knob.width / 2 - 20; y: -4
            color: root.checked ? "#6750a4" : "#1d1b20"
            opacity: root.down || root.visualFocus ? 0.10 : root.hovered ? 0.08 : 0
        }
        Rectangle {
            id: knob
            width: size.value; height: width; radius: width / 2
            x: 16 + 20 * travel.value - width / 2; y: 16 - height / 2
            color: root.checked ? (root.hovered || root.down ? "#eaddff" : "#ffffff")
                                : (root.hovered || root.down ? "#49454f" : "#79747e")
        }
    }
}
```

Bind the place to `visualPosition`, not to `checked`, and a drag works without more code.
The handle is placed by its centre, so growing does not push it sideways.

### Shadow

Two shadows make one level: a tight key shadow and a soft ambient one.

```qml
// Elevation.qml: the key and the ambient shadow of one level.
import QtQuick
import QtQuick.Effects

Item {
    id: root
    property int level: 1                  // 0..5
    property real radius: 12
    // key y, key blur, ambient y, ambient blur, ambient spread
    readonly property var row: [[0, 0, 0, 0, 0], [1, 2, 1, 3, 1], [1, 2, 2, 6, 2],
                                [1, 3, 4, 8, 3], [2, 3, 6, 10, 4], [4, 4, 8, 12, 6]][level]
    anchors.fill: parent
    visible: level > 0

    RectangularShadow {
        anchors.fill: parent
        radius: root.radius; color: Qt.rgba(0, 0, 0, 0.15)
        offset: Qt.vector2d(0, root.row[2]); blur: root.row[3] * 1.2; spread: root.row[4]
    }
    RectangularShadow {
        anchors.fill: parent
        radius: root.radius; color: Qt.rgba(0, 0, 0, 0.30)
        offset: Qt.vector2d(0, root.row[0]); blur: root.row[1] * 1.2
    }
}
```

- **Multiply a CSS blur by 1.2.** Qt's documentation gives that factor for
  `RectangularShadow`.
- It works the shadow out in the shader. `MultiEffect` would render the part to a texture and
  blur it, which is only worth it for a shape that is not a rounded rectangle.
- Give it the part's live radius. Per-corner radii need Qt 6.11. Set `cached: true` only if
  neither size nor radius changes.
- [style.json](style.json) holds one shadow a level (offset, blur, strength) because every
  stack can draw that. Use this pair where Google's look matters.

### Wavy progress

A shader draws the wave, its gap, the rest of the track and the stop in one quad, with no
JavaScript in a frame.

```glsl
#version 440
// wave.frag: a wavy bar, its gap, the rest of the track and the stop.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float progress;    // 0..1
    float amplitude;   // px, 0..3
    float wavelength;  // px
    float phase;       // px
    float px;          // one device pixel, in item pixels
    vec2 size;         // px
    vec4 ink;
    vec4 rail;
};

float capsule(vec2 p, float a, float b, float r) {
    return length(vec2(p.x - clamp(p.x, a, b), p.y)) - r;
}

float cover(float d) { return clamp(0.5 - d / px, 0.0, 1.0); }

void main() {
    const float r = 2.0, gap = 4.0;
    vec2 p = qt_TexCoord0 * size - vec2(0.0, size.y * 0.5);
    float right = size.x - r, head = mix(r, right, progress);

    float k = 6.2831853 / wavelength;
    float x = clamp(p.x, r, head);
    float slope = amplitude * k * cos(k * (x - phase));
    float off = p.y - amplitude * sin(k * (x - phase));
    float d = p.x == x ? abs(off) / sqrt(1.0 + slope * slope) : length(vec2(p.x - x, off));
    float bar = progress > 0.0 ? cover(d - r) : 0.0;

    float from = progress > 0.0 ? head + gap + 2.0 * r : r;
    float rest = from <= right ? cover(capsule(p, from, right, r)) : 0.0;
    float stop = cover(length(p - vec2(right, 0.0)) - r) * step(from, right);

    vec4 color = mix(rail * rest, ink, max(bar, stop));
    fragColor = color * qt_Opacity;
}
```

Compile it with
`/usr/lib/qt6/bin/qsb --glsl "100 es,120,150" --hlsl 50 --msl 12 -o wave.frag.qsb wave.frag`.

```qml
// WavyBar.qml: the determinate linear wave; the shader does the work.
import QtQuick

ShaderEffect {
    id: root
    property real value: 0
    property color ink: "#6750a4"
    property color rail: "#e8def8"
    property real wavelength: 40
    property real amplitude: value <= 0.1 || value >= 0.95 ? 0 : 3
    readonly property real progress: travel.value
    property real phase: 0
    readonly property real px: 1 / Screen.devicePixelRatio
    readonly property size size: Qt.size(width, height)

    implicitWidth: 240; implicitHeight: 10
    fragmentShader: Qt.resolvedUrl("wave.frag.qsb")   // a bare name resolves where it is used

    Spring { id: travel; target: root.value; damping: 1; stiffness: 50; epsilon: 0.001 }
    Behavior on amplitude {
        NumberAnimation {
            duration: 500
            easing.type: Easing.BezierSpline
            easing.bezierCurve: root.value >= 0.95 || root.value <= 0.1 ? [0.3, 0, 0.8, 0.15, 1, 1]
                                                                        : [0.2, 0, 0, 1, 1, 1]
        }
    }
    NumberAnimation on phase {              // one wavelength a second
        running: root.visible && root.amplitude > 0
        from: 0; to: root.wavelength; duration: 1000; loops: Animation.Infinite
    }
    Accessible.role: Accessible.ProgressBar
}
```

- Dividing by `sqrt(1 + slope * slope)` turns a vertical distance into the distance across the
  line. Without it the stroke is thin on the steep parts.
- `Qt.resolvedUrl` is needed. On a component's root, a bare file name is looked up beside the
  file that *uses* the component.
- `active` is a reserved word in GLSL, and a uniform cannot be called `layer`.

### Loading indicator

The seven shapes as radii around a centre, worked out once. The outlines come from
[motion.md](motion.md#the-loading-shapes). Every stack below uses this file or its output.

```js
// shapes.mjs: outlines as radii around the centre, for QML, node and the web.
const at = (a, d, r) => ({ x: d * Math.cos(a), y: d * Math.sin(a), r });

function star(points, inner, rounding) {
    return Array.from({ length: points * 2 }, (_, i) =>
        at(Math.PI * i / points, i % 2 ? inner : 1, rounding));
}

// Points are [x, y, rounding] in a unit box, as in MaterialShapes.kt.
function repeated(points, reps, mirror) {
    const polar = points.map(([x, y, r]) =>
        ({ a: Math.atan2(y - 0.5, x - 0.5), d: Math.hypot(x - 0.5, y - 0.5), r: r || 0 }));
    const sections = mirror ? reps * 2 : reps, step = 2 * Math.PI / sections, out = [];
    for (let s = 0; s < sections; s++) {
        const flipped = mirror && s % 2 === 1;
        for (let k = 0; k < polar.length; k++) {
            const p = polar[flipped ? polar.length - 1 - k : k];
            if (flipped && p === polar[0]) continue;
            out.push(at(step * s + (flipped ? step - p.a + 2 * polar[0].a : p.a), p.d, p.r));
        }
    }
    return out;
}

// Replaces each corner by its arc; arcs that do not fit share the edge.
function rounded(v) {
    const n = v.length, out = [];
    const edge = i => Math.hypot(v[(i + 1) % n].x - v[i].x, v[(i + 1) % n].y - v[i].y);
    const corner = v.map((p, i) => {
        const a = v[(i + n - 1) % n], b = v[(i + 1) % n];
        const da = Math.hypot(a.x - p.x, a.y - p.y), db = Math.hypot(b.x - p.x, b.y - p.y);
        const u = [(a.x - p.x) / da, (a.y - p.y) / da], w = [(b.x - p.x) / db, (b.y - p.y) / db];
        const half = Math.acos(Math.max(-1, Math.min(1, u[0] * w[0] + u[1] * w[1]))) / 2;
        return { u, w, half, cut: p.r / Math.tan(half) };
    });
    const fit = i => Math.min(1, edge(i) / (corner[i].cut + corner[(i + 1) % n].cut || 1));
    v.forEach((p, i) => {
        const c = corner[i], cut = c.cut * Math.min(fit((i + n - 1) % n), fit(i));
        if (cut < 1e-6) { out.push([p.x, p.y]); return; }
        const r = cut * Math.tan(c.half), d = r / Math.sin(c.half);
        const mx = c.u[0] + c.w[0], my = c.u[1] + c.w[1], m = Math.hypot(mx, my);
        const cx = p.x + mx / m * d, cy = p.y + my / m * d;
        const a0 = Math.atan2(p.y + c.u[1] * cut - cy, p.x + c.u[0] * cut - cx);
        let sweep = Math.atan2(p.y + c.w[1] * cut - cy, p.x + c.w[0] * cut - cx) - a0;
        sweep = Math.atan2(Math.sin(sweep), Math.cos(sweep));
        for (let k = 0; k <= 12; k++)
            out.push([cx + r * Math.cos(a0 + sweep * k / 12), cy + r * Math.sin(a0 + sweep * k / 12)]);
    });
    return out;
}

// Centres the outline on its bounds, scales it to a 1 x 1 box, then reads the
// distance to it in `samples` directions. Every shape here is star-shaped.
function radii(outline, samples, turn) {
    const c = Math.cos(turn), s = Math.sin(turn);
    let pts = outline.map(([x, y]) => [x * c - y * s, x * s + y * c]);
    const xs = pts.map(p => p[0]), ys = pts.map(p => p[1]);
    const x0 = Math.min(...xs), x1 = Math.max(...xs), y0 = Math.min(...ys), y1 = Math.max(...ys);
    const size = Math.max(x1 - x0, y1 - y0);
    pts = pts.map(([x, y]) => [(x - (x0 + x1) / 2) / size, (y - (y0 + y1) / 2) / size]);
    return Array.from({ length: samples }, (_, k) => {
        const dx = Math.cos(2 * Math.PI * k / samples), dy = Math.sin(2 * Math.PI * k / samples);
        let best = 0;
        pts.forEach(([ax, ay], i) => {
            const [bx, by] = pts[(i + 1) % pts.length], ex = bx - ax, ey = by - ay;
            const det = dx * ey - dy * ex;
            if (Math.abs(det) < 1e-12) return;
            const t = (ax * ey - ay * ex) / det, u = (ax * dy - ay * dx) / det;
            if (t > 0 && u >= -1e-9 && u <= 1 + 1e-9) best = Math.max(best, t);
        });
        return best;
    });
}

// The seven loading shapes, in order: soft burst, 9-sided cookie, pentagon,
// pill, sunny, 4-sided cookie, oval.
export function loadingShapes(samples = 120) {
    const oval = Array.from({ length: 96 }, (_, i) =>
        [Math.cos(Math.PI * i / 48), 0.64 * Math.sin(Math.PI * i / 48)]);
    const up = -Math.PI / 2;
    return [
        [rounded(repeated([[0.193, 0.277, 0.053], [0.176, 0.055, 0.053]], 10, false)), 0],
        [rounded(star(9, 0.8, 0.5)), up],
        [rounded(repeated([[0.5, -0.009, 0.172], [1.03, 0.365, 0.164], [0.828, 0.97, 0.169]], 1, true)), 0],
        [rounded(repeated([[0.961, 0.039, 0.426], [1.001, 0.428], [1, 0.609, 1]], 2, true)), 0],
        [rounded(star(8, 0.8, 0.15)), 0],
        [rounded(repeated([[1.237, 1.236, 0.258], [0.5, 0.918, 0.233]], 4, false)), 0],
        [oval, -Math.PI / 4],
    ].map(([outline, turn]) => radii(outline, samples, turn));
}
```

```qml
// LoadingPath.qml: the loading indicator with nothing but Qt Quick Shapes.
import QtQuick
import QtQuick.Shapes
import "shapes.mjs" as Shapes

Item {
    id: root
    property color color: "#6750a4"
    readonly property var shapes: Shapes.loadingShapes(72)
    property int step: 6                  // the first beat makes it 7, the first shape
    property real turn: 0
    implicitWidth: 48; implicitHeight: 48

    function outline(p) {                   // runs once a frame while morphing
        const a = shapes[step % 7], b = shapes[(step + 1) % 7], s = 38 * 0.833, out = [];
        for (let i = 0; i <= 72; i++) {
            const r = s * (a[i % 72] + (b[i % 72] - a[i % 72]) * p), t = i * Math.PI / 36;
            out.push(Qt.point(24 + r * Math.cos(t), 24 + r * Math.sin(t)));
        }
        return out;
    }

    Spring { id: morph; target: 1; damping: 0.6; stiffness: 200; epsilon: 0.002 }
    Timer {
        interval: 650; repeat: true; triggeredOnStart: true; running: root.visible
        onTriggered: { root.step++; morph.value = 0; morph.velocity = 0; morph.start(); }
    }
    NumberAnimation on turn { from: 0; to: 360; duration: 4666; loops: Animation.Infinite; running: root.visible }

    Shape {
        anchors.fill: parent
        rotation: root.turn + 90 * (root.step + morph.value)
        preferredRendererType: Shape.CurveRenderer
        ShapePath {
            strokeWidth: -1; fillColor: root.color
            PathPolyline { path: root.outline(morph.value) }
        }
    }
}
```

- This is motion.md's [short cut](motion.md#in-each-stack): radii, not matched corners. It is
  right for a 48 spinner and wrong for a large shape. For those use the matched pairs, or the
  C++ port of Google's library [listed below](#learn-from-these).
- 38 counts the corners before the shapes are fitted to a circle they can turn in. The drawn
  shape is 38 × 0.833, about 32.
- Do not clamp the progress to 1. The part above 1 is the bounce.

### Material Symbols

Two fixed faces and a crossfade:

```qml
// Symbol.qml: two fixed faces and a crossfade, not an animated FILL axis.
pragma ComponentBehavior: Bound
import QtQuick

Item {
    id: root
    property string name
    property bool filled: false
    property int size: 24
    property color ink: "#1d1b20"
    property bool dark: false
    implicitWidth: size; implicitHeight: size

    component Face: Text {
        anchors.centerIn: parent
        text: root.name
        color: root.ink
        font.family: "Material Symbols Rounded"
        font.pixelSize: root.size
        renderType: Text.NativeRendering   // the default renderer tears overlapping contours
        Behavior on opacity { NumberAnimation { duration: 150 } }
    }
    Face {
        opacity: root.filled ? 0 : 1
        font.variableAxes: ({ FILL: 0, wght: 400, GRAD: root.dark ? -25 : 0, opsz: 24 })
    }
    Face {
        opacity: root.filled ? 1 : 0
        font.variableAxes: ({ FILL: 1, wght: 400, GRAD: root.dark ? -25 : 0, opsz: 24 })
    }
}
```

- **Never animate `FILL`, `wght`, `GRAD` or `opsz` in QML.** Qt keeps a font engine for every
  set of values it has seen. 600 values on 12 icons took **1159 MB**; two faces take 4 MB.
- **Set `renderType: Text.NativeRendering`.** The outlines of Material Symbols overlap, and the
  default distance-field renderer draws the overlaps as holes in a filled icon.
- `font.variableAxes` needs Qt 6.7. Set all four axes, or `opsz` stays at the font's default.
- Use `GRAD: -25` for light icons on dark, so they do not look bolder.

## C++ in Qt Quick

Write C++ when many copies run at once, or when a shape changes every frame. One button does
not need it.

### One quad for the state layer and the ripple

This shader replaces the rectangle and the path of `StateLayer.qml`, with four free corners:

```glsl
#version 440
// ripple.frag: the state layer and the ripple of one rounded box, in one quad.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float tint;      // 0, 0.08 hover or 0.10 focus
    float press;     // ripple opacity, 0..0.10
    float reach;     // ripple radius, px
    float px;        // one device pixel, in item pixels
    vec2 size;       // px
    vec2 centre;     // ripple centre, px
    vec4 corners;    // top left, top right, bottom right, bottom left
    vec4 ink;        // the content colour
};

void main() {
    vec2 p = qt_TexCoord0 * size, q = p - size * 0.5;
    vec2 side = q.x < 0.0 ? corners.xw : corners.yz;
    float r = q.y < 0.0 ? side.x : side.y;
    vec2 e = abs(q) - size * 0.5 + r;
    float box = min(max(e.x, e.y), 0.0) + length(max(e, 0.0)) - r;
    float shape = clamp(0.5 - box / px, 0.0, 1.0);
    float drop = clamp(0.5 - (length(p - centre) - reach) / px, 0.0, 1.0);
    float a = tint + press * drop * (1.0 - tint);
    fragColor = ink * a * shape * qt_Opacity;      // Qt hands ink over premultiplied
}
```

```qml
// RippleQuad.qml: the numbers the shader needs; animate them as StateLayer does.
import QtQuick

ShaderEffect {
    property real tint: 0
    property real press: 0
    property real reach: 0
    property point centre
    property vector4d corners
    property color ink: "#ffffff"
    readonly property real px: 1 / Screen.devicePixelRatio
    readonly property size size: Qt.size(width, height)
    blending: true
    fragmentShader: Qt.resolvedUrl("ripple.frag.qsb")
}
```

- **Colours arrive premultiplied and must leave premultiplied.** Qt multiplies a `color`
  property by its alpha before the shader sees it. Scale all four numbers together. Multiplying
  `rgb` by alpha once more darkens a translucent ink, which an opaque one hides.
- Uniforms are matched to properties by name. `qt_Matrix` and `qt_Opacity` must come first.
- The software renderer draws no `ShaderEffect` at all. Keep `StateLayer.qml` where that runs.

### A shape that morphs

A scene graph node takes over the outline that `LoadingPath.qml` builds in JavaScript. It
writes 241 vertices and allocates nothing.

```cpp
// morphshape.h: a filled outline between two radius tables, with no JavaScript per frame.
#pragma once
#include <QColor>
#include <QList>
#include <QQuickItem>

class MorphShape : public QQuickItem
{
    Q_OBJECT
    QML_ELEMENT
    Q_PROPERTY(QList<qreal> from MEMBER m_from NOTIFY changed)
    Q_PROPERTY(QList<qreal> to MEMBER m_to NOTIFY changed)
    Q_PROPERTY(qreal progress MEMBER m_progress NOTIFY changed)   // may pass 1: a spring does
    Q_PROPERTY(QColor color MEMBER m_color NOTIFY changed)

public:
    explicit MorphShape(QQuickItem *parent = nullptr);

signals:
    void changed();

protected:
    QSGNode *updatePaintNode(QSGNode *old, UpdatePaintNodeData *) override;
    void geometryChange(const QRectF &now, const QRectF &before) override;

private:
    QList<qreal> m_from, m_to;
    qreal m_progress = 0;
    QColor m_color = Qt::black;
};
```

```cpp
// morphshape.cpp
#include "morphshape.h"
#include <QQuickWindow>
#include <QSGGeometryNode>
#include <QSGVertexColorMaterial>
#include <cmath>
#include <numbers>

MorphShape::MorphShape(QQuickItem *parent) : QQuickItem(parent)
{
    setFlag(ItemHasContents);
    connect(this, &MorphShape::changed, this, &QQuickItem::update);
}

void MorphShape::geometryChange(const QRectF &now, const QRectF &before)
{
    QQuickItem::geometryChange(now, before);
    update();
}

// A fan to the inner edge and a one-pixel strip that fades to nothing, so the
// outline is smooth without multisampling.
QSGNode *MorphShape::updatePaintNode(QSGNode *old, UpdatePaintNodeData *)
{
    const int n = int(qMin(m_from.size(), m_to.size()));
    if (n < 3 || width() <= 0 || m_color.alpha() == 0) {
        delete old;
        return nullptr;
    }
    auto *node = static_cast<QSGGeometryNode *>(old);
    if (!node || node->geometry()->vertexCount() != 2 * n + 1) {
        delete old;
        node = new QSGGeometryNode;
        auto *g = new QSGGeometry(QSGGeometry::defaultAttributes_ColoredPoint2D(), 2 * n + 1, 9 * n);
        g->setDrawingMode(QSGGeometry::DrawTriangles);
        quint16 *i = g->indexDataAsUShort();
        for (int k = 0; k < n; ++k) {
            const quint16 a = 1 + 2 * k, b = 1 + 2 * ((k + 1) % n);
            for (int v : {0, int(a), int(b), int(a), a + 1, int(b), int(b), a + 1, b + 1})
                *i++ = quint16(v);
        }
        node->setGeometry(g);
        node->setMaterial(new QSGVertexColorMaterial);
        node->setFlags(QSGNode::OwnsGeometry | QSGNode::OwnsMaterial);
    }
    const float cx = width() / 2, cy = height() / 2, size = qMin(width(), height());
    const float fade = 0.5 / window()->effectiveDevicePixelRatio();
    const float a = m_color.alphaF();                       // the material wants premultiplied
    const uchar r = qRound(m_color.red() * a), g = qRound(m_color.green() * a),
                b = qRound(m_color.blue() * a), o = m_color.alpha();
    auto *v = node->geometry()->vertexDataAsColoredPoint2D();
    v[0].set(cx, cy, r, g, b, o);
    for (int k = 0; k < n; ++k) {
        const float t = 2 * std::numbers::pi_v<float> * k / n, c = std::cos(t), s = std::sin(t);
        const float d = size * (m_from[k] + (m_to[k] - m_from[k]) * m_progress);
        v[1 + 2 * k].set(cx + (d - fade) * c, cy + (d - fade) * s, r, g, b, o);
        v[2 + 2 * k].set(cx + (d + fade) * c, cy + (d + fade) * s, 0, 0, 0, 0);
    }
    node->markDirty(QSGNode::DirtyGeometry);
    return node;
}
```

```cmake
cmake_minimum_required(VERSION 3.21)
project(m3shapes CXX)
set(CMAKE_CXX_STANDARD 20)
find_package(Qt6 REQUIRED COMPONENTS Quick)
qt_standard_project_setup(REQUIRES 6.8)
qt_add_qml_module(m3kit URI Ryoku.M3 VERSION 1.0 SOURCES morphshape.h morphshape.cpp)
target_link_libraries(m3kit PRIVATE Qt6::Quick)
```

In QML it replaces the `Shape`, with the timer and the spring of `LoadingPath.qml` unchanged:

```qml
import Ryoku.M3

MorphShape {
    from: root.shapes[root.step % 7]
    to: root.shapes[(root.step + 1) % 7]
    progress: morph.value
    rotation: root.turn + 90 * (root.step + morph.value)
}
```

- **The one-pixel strip is the antialiasing.** Without it the outline is jagged, unless
  the window is multisampled, and that costs every part in the window.
- Use `QSGVertexColorMaterial` with premultiplied bytes. Set the flags that own the geometry
  and the material, or both leak.
- Keep the vertex count fixed, so a frame writes numbers and allocates nothing.
- `updatePaintNode` runs on the render thread while the GUI thread waits. Read members there
  and nothing else. [Where to step the spring](motion.md#c-in-qt-quick) is in motion.md.
- A node that changes every frame leaves its batch. That is fine for one spinner, not for a
  hundred rows.

## Go with Gio

Gio's own `widget/material` still has the Material 2 look, and no maintained Material 3 package
for Gio exists. Use `kit` from the shared library, which follows the reader's style, and these
recipes for what it lacks. They need only Gio.

### The spring and a clock

`Spring` is the type in [motion.md](motion.md#gio). This file adds the one call the parts use:

```go
// motion.go: motion.md's Spring and Step, and the one call the parts here use.
package main

import (
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

var reduce bool // the desktop's theme.motion.reduce

// to moves s towards target in dp; the first call starts at rest there.
func to(gtx layout.Context, s *Spring, z, k, target float64) float64 {
	if s.K == 0 {
		s.Z, s.K, s.Rest = z, k, 0.05
		s.Snap(target)
	}
	s.Set(target)
	return s.Value(gtx, 1, reduce)
}

// phase runs 0..1 over period for as long as it is drawn.
func phase(gtx layout.Context, period time.Duration) float64 {
	gtx.Execute(op.InvalidateCmd{})
	return float64(gtx.Now.UnixNano()%int64(period)) / float64(period)
}

// Step is motion.md's formula: position and speed after t seconds.
func Step(x, v, target, z, k, t float64) (float64, float64) {
	w, e := math.Sqrt(k), x-target
	if z >= 1 {
		b, d := v+w*e, math.Exp(-w*t)
		return target + (e+b*t)*d, (b - w*(e+b*t)) * d
	}
	s, q := z*w, w*math.Sqrt(1-z*z)
	b, d := (v+s*e)/q, math.Exp(-s*t)
	n, c := math.Sincos(q * t)
	return target + d*(e*c+b*n), d * ((b*q-s*e)*c - (e*q+s*b)*n)
}
```

### State layer, button, group, slider and switch

```go
// controls.go: state layer, button, connected group, slider and switch.
package main

import (
	"image"
	"image/color"
	"math"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

var (
	primary   = color.NRGBA{0x67, 0x50, 0xa4, 0xff}
	onPrimary = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	tonal     = color.NRGBA{0xe8, 0xde, 0xf8, 0xff}
	onTonal   = color.NRGBA{0x4a, 0x44, 0x58, 0xff}
	highest   = color.NRGBA{0xe6, 0xe0, 0xe9, 0xff}
	outline   = color.NRGBA{0x79, 0x74, 0x7e, 0xff}
)

// over is ink at opacity a on an opaque ground, mixed as QML and CSS mix it.
// Gio blends in linear light, where a 10 % white reads like 25 %.
func over(ground, ink color.NRGBA, a float64) color.NRGBA {
	mix := func(g, i uint8) uint8 { return uint8(math.Round(float64(g) + (float64(i)-float64(g))*a)) }
	return color.NRGBA{mix(ground.R, ink.R), mix(ground.G, ink.G), mix(ground.B, ink.B), 0xff}
}

func box(size image.Point, left, right int) clip.RRect {
	most := min(size.X, size.Y) / 2
	left, right = min(max(left, 0), most), min(max(right, 0), most)
	return clip.RRect{Rect: image.Rectangle{Max: size}, NW: left, SW: left, NE: right, SE: right}
}

func disc(gtx layout.Context, x, y, r float64, c color.NRGBA) {
	if r <= 0 {
		return
	}
	at := image.Rect(int(math.Round(x-r)), int(math.Round(y-r)), int(math.Round(x+r)), int(math.Round(y+r)))
	paint.FillShape(gtx.Ops, c, clip.Ellipse(at).Op(gtx.Ops))
}

// ease is cubic-bezier(0.2, 0, 0, 1), solved for x by bisection.
func ease(x float64) float64 {
	lo, hi := 0.0, 1.0
	for range 20 {
		t := (lo + hi) / 2
		if 0.6*(1-t)*(1-t)*t+t*t*t < x {
			lo = t
		} else {
			hi = t
		}
	}
	return lo * lo * (3 - 2*lo)
}

// stateLayer paints ground and what the pointer does to it, inside the clip the
// caller has pushed, so it takes any shape.
func stateLayer(gtx layout.Context, c *widget.Clickable, ground, ink color.NRGBA) {
	size := gtx.Constraints.Min
	if gtx.Focused(c) {
		ground = over(ground, ink, 0.10)
	} else if c.Hovered() {
		ground = over(ground, ink, 0.08)
	}
	paint.Fill(gtx.Ops, ground)
	w, h := float64(size.X), float64(size.Y)
	for _, p := range c.History() {
		age := gtx.Now.Sub(p.Start).Seconds()
		a := 0.10 * min(age/0.075, 1)
		if !p.End.IsZero() { // a quick tap still shows for 225 ms
			a = 0.10 * (1 - (age-max(p.End.Sub(p.Start).Seconds(), 0.225))/0.150)
			a = min(a, 0.10*min(age/0.075, 1))
		}
		if a <= 0 {
			continue
		}
		t := min(age/0.450, 1)
		from, to := max(w, h)*0.3, math.Hypot(w, h)/2+float64(gtx.Dp(10))
		x := float64(p.Position.X) + (w/2-float64(p.Position.X))*t
		y := float64(p.Position.Y) + (h/2-float64(p.Position.Y))*t
		disc(gtx, x, y, from+(to-from)*ease(t), over(ground, ink, a))
		if t < 1 || !p.End.IsZero() {
			invalidate(gtx)
		}
	}
}

type Button struct {
	Click  widget.Clickable
	corner Spring
}

// Layout draws w in a 40 dp filled button, round at rest and 8 dp pressed.
func (b *Button) Layout(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return b.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		target := 20.0
		if b.Click.Pressed() {
			target = 8
		}
		r := gtx.Dp(unit.Dp(to(gtx, &b.corner, 1, 1600, target)))
		gtx.Constraints.Min.Y = gtx.Dp(40)
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			defer box(gtx.Constraints.Min, r, r).Push(gtx.Ops).Pop()
			stateLayer(gtx, &b.Click, primary, onPrimary)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(tight(gtx), w)
			})
		})
	})
}

// tight lets Center take the width of its content and the height it was given.
func tight(gtx layout.Context) layout.Context {
	gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
	gtx.Constraints.Min.X = 0
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(400))
	return gtx
}

type Group struct {
	Current int
	clicks  []widget.Clickable
	inner   []Spring
}

// Layout draws n labels as one connected group and returns the new choice.
func (g *Group) Layout(gtx layout.Context, n int, label func(i int, ink color.NRGBA) layout.Widget) layout.Dimensions {
	if len(g.clicks) != n {
		g.clicks, g.inner = make([]widget.Clickable, n), make([]Spring, n)
	}
	for i := range n { // input first, so this frame already shows the choice
		if g.clicks[i].Clicked(gtx) {
			g.Current = i
		}
	}
	items := make([]layout.FlexChild, 0, 2*n)
	for i := range n {
		if i > 0 {
			items = append(items, layout.Rigid(layout.Spacer{Width: 2}.Layout))
		}
		items = append(items, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			on, c, s := i == g.Current, &g.clicks[i], &g.inner[i]
			target, fill, ink := 8.0, tonal, onTonal
			if on {
				target, fill, ink = 20, primary, onPrimary
			}
			if c.Pressed() {
				target = 4
			}
			inner := gtx.Dp(unit.Dp(max(to(gtx, s, 0.6, 800, target), 0)))
			left, right := inner, inner
			if i == 0 {
				left = gtx.Dp(20)
			}
			if i == n-1 {
				right = gtx.Dp(20)
			}
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.RadioButton.Add(gtx.Ops)
				semantic.SelectedOp(on).Add(gtx.Ops)
				gtx.Constraints.Min = image.Pt(gtx.Dp(48), gtx.Dp(40))
				return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					defer box(gtx.Constraints.Min, left, right).Push(gtx.Ops).Pop()
					stateLayer(gtx, c, fill, ink)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(tight(gtx), label(i, ink))
					})
				})
			})
		}))
	}
	return layout.Flex{}.Layout(gtx, items...)
}

// slider draws f over the full width: 16 track, 4 x 44 handle, 6 either side.
func slider(gtx layout.Context, f *widget.Float) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(44))
	gtx.Constraints = layout.Exact(size)
	f.Layout(gtx, layout.Horizontal, 2)
	knob := gtx.Dp(4)
	if f.Dragging() {
		knob = gtx.Dp(2)
	}
	mid := gtx.Dp(2) + int(math.Round(float64(f.Value)*float64(size.X-gtx.Dp(4))))
	bar := func(x0, x1, left, right int, c color.NRGBA) {
		if x1 <= x0 {
			return
		}
		r := box(image.Pt(x1-x0, gtx.Dp(16)), left, right)
		r.Rect = r.Rect.Add(image.Pt(x0, gtx.Dp(14)))
		paint.FillShape(gtx.Ops, c, r.Op(gtx.Ops))
	}
	gap := knob/2 + gtx.Dp(6)
	bar(0, mid-gap, gtx.Dp(8), gtx.Dp(2), primary)
	bar(mid+gap, size.X, gtx.Dp(2), gtx.Dp(8), tonal)
	if size.X-mid-gap >= gtx.Dp(12) {
		disc(gtx, float64(size.X-gtx.Dp(6)), float64(size.Y)/2, float64(gtx.Dp(2)), onTonal)
	}
	handle := image.Rect(mid-knob/2, 0, mid-knob/2+knob, size.Y)
	paint.FillShape(gtx.Ops, primary, clip.UniformRRect(handle, knob/2).Op(gtx.Ops))
	return layout.Dimensions{Size: size}
}

type Switch struct {
	Bool         widget.Bool
	travel, size Spring
}

func (s *Switch) Layout(gtx layout.Context) layout.Dimensions {
	return s.Bool.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Switch.Add(gtx.Ops)
		size := image.Pt(gtx.Dp(52), gtx.Dp(32))
		x, d, track, ink := 16.0, 16.0, highest, outline
		if s.Bool.Value {
			x, d, track, ink = 36, 24, primary, onPrimary
		}
		if s.Bool.Pressed() {
			d = 28
		}
		pill := clip.UniformRRect(image.Rectangle{Max: size}, size.Y/2)
		paint.FillShape(gtx.Ops, track, pill.Op(gtx.Ops))
		if !s.Bool.Value {
			line := gtx.Dp(2) // a stroke straddles its path: inset it by half
			in := clip.UniformRRect(image.Rectangle{Max: size}.Inset(line/2), size.Y/2-line/2)
			paint.FillShape(gtx.Ops, outline, clip.Stroke{Path: in.Path(gtx.Ops), Width: float32(line)}.Op())
		}
		px := func(v float64) float64 { return v * float64(gtx.Metric.PxPerDp) }
		at := px(to(gtx, &s.travel, 0.6, 800, x))
		if s.Bool.Pressed() || s.Bool.Hovered() { // outside the track the page shows: keep it translucent
			halo := primary
			halo.A = 0x14
			disc(gtx, at, px(16), px(20), halo)
		}
		disc(gtx, at, px(16), px(to(gtx, &s.size, 0.6, 800, d))/2, ink)
		return layout.Dimensions{Size: size}
	})
}
```

- **Gio blends in linear light.** A 10 % white layer looks like 25 %. Mix an opaque colour in
  sRGB, as `over()` does, or use `palette.SRGBAlpha` from the shared library
  (`docs/lithic/library/go/palette/washes.go`). Measured on a held button: `#816EB3`, where CSS
  gives `#816EB4`.
- **Handle input before you lay out**, or the change shows one frame late.
- `Clickable.History` holds every press with its place and time, so the ripple needs no state
  of its own and two quick presses overlap properly.
- A `clip.Stroke` straddles its path. Inset the shape by half the line.

### Shadow, wave and loading

```go
// surfaces.go: shadow, wavy progress and the loading indicator.
package main

import (
	_ "embed"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

func invalidate(gtx layout.Context) { gtx.Execute(op.InvalidateCmd{}) }

// key y, key blur, ambient y, ambient blur, ambient spread
var levels = [6][5]float64{{}, {1, 2, 1, 3, 1}, {1, 2, 2, 6, 2}, {1, 3, 4, 8, 3}, {2, 3, 6, 10, 4}, {4, 4, 8, 12, 6}}

// Shadow keeps one blurred picture: Gio has no blur, and uploading a texture
// each frame is the cost to avoid.
// ponytail: one picture per size; cut it into nine parts if the size animates.
type Shadow struct {
	made  [4]int
	image paint.ImageOp
}

func (s *Shadow) Layout(gtx layout.Context, size image.Point, radius, level int) {
	if level <= 0 {
		return
	}
	m := gtx.Dp(24)
	if want := [4]int{size.X, size.Y, radius, level}; s.made != want {
		s.made, s.image = want, paint.NewImageOp(shadow(size, float64(radius), m, levels[level], float64(gtx.Metric.PxPerDp)))
	}
	defer op.Offset(image.Pt(-m, -m)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size.Add(image.Pt(2*m, 2*m))}.Push(gtx.Ops).Pop()
	s.image.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func shadow(size image.Point, r float64, m int, l [5]float64, dp float64) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, size.X+2*m, size.Y+2*m))
	w, h := float64(size.X)/2, float64(size.Y)/2
	cover := func(x, y, spread, blur float64) float64 {
		r := r + spread
		qx, qy := math.Abs(x)-w-spread+r, math.Abs(y)-h-spread+r
		d := math.Min(math.Max(qx, qy), 0) + math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) - r
		return math.Erfc(d/(blur/2*math.Sqrt2)) / 2 // a CSS blur of B is a sigma of B/2
	}
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			px, py := float64(x-m)+0.5-w, float64(y-m)+0.5-h
			a := 0.30 * cover(px, py-l[0]*dp, 0, l[1]*dp)
			b := 0.15 * cover(px, py-l[2]*dp, l[4]*dp, l[3]*dp)
			light := (1 - a) * (1 - b) // Gio blends in linear light: carry the sRGB result over
			img.SetNRGBA(x, y, color.NRGBA{A: uint8(255 * (1 - math.Pow(light, 2.2)))})
		}
	}
	return img
}

// Wave records its stroke once and slides it: Gio caches a path by the op list
// that holds it, so a still list costs nothing to draw again.
type Wave struct {
	ops  op.Ops
	call op.CallOp
	made [2]int
}

func (w *Wave) Layout(gtx layout.Context, progress float64) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(10))
	px := func(v float64) float64 { return v * float64(gtx.Metric.PxPerDp) }
	length, amp, r, y := px(40), px(3), px(2), float64(size.Y)/2
	if want := [2]int{size.X, gtx.Dp(40)}; w.made != want {
		w.made = want
		w.ops.Reset()
		rec := op.Record(&w.ops)
		var p clip.Path
		p.Begin(&w.ops)
		p.MoveTo(f32.Pt(0, 0))
		for x, sign := 0.0, 1.0; x < float64(size.X)+2*length; x, sign = x+length/2, -sign {
			p.QuadTo(f32.Pt(float32(x+length/4), float32(sign*2*amp)), f32.Pt(float32(x+length/2), 0))
		}
		paint.FillShape(&w.ops, primary, clip.Stroke{Path: p.End(), Width: float32(2 * r)}.Op())
		w.call = rec.Stop()
	}
	head := r + (float64(size.X)-2*r)*min(max(progress, 0), 1)
	slide := phase(gtx, time.Second) * length
	func() {
		defer clip.Rect{Min: image.Pt(int(r), 0), Max: image.Pt(int(head), size.Y)}.Push(gtx.Ops).Pop()
		defer op.Affine(f32.Affine2D{}.Offset(f32.Pt(float32(slide-length), float32(y)))).Push(gtx.Ops).Pop()
		w.call.Add(gtx.Ops)
	}()
	for _, x := range []float64{r, head} { // the clip cuts the ends square: cap them
		t := math.Mod(x-slide+length, length) / length * 2 // half waves
		s := math.Mod(t, 1)
		lift := 4 * amp * s * (1 - s)
		if t >= 1 {
			lift = -lift
		}
		disc(gtx, x, y+lift, r, primary)
	}
	if from := head + 2*r + px(4); from < float64(size.X)-r {
		rail := image.Rect(int(from-r), int(y-r), size.X, int(y+r))
		paint.FillShape(gtx.Ops, tonal, clip.UniformRRect(rail, int(r)).Op(gtx.Ops))
		disc(gtx, float64(size.X)-r, y, r, primary)
	}
	return layout.Dimensions{Size: size}
}

//go:embed loading.json
var loadingJSON []byte // written by node from shapes.mjs

var loading = func() (t [7][]float64) {
	if err := json.Unmarshal(loadingJSON, &t); err != nil {
		panic(err)
	}
	return
}()

type Loading struct{ start time.Time }

func (l *Loading) Layout(gtx layout.Context) layout.Dimensions {
	if l.start.IsZero() {
		l.start = gtx.Now
	}
	invalidate(gtx)
	const beat = 0.650
	t := gtx.Now.Sub(l.start).Seconds()
	step := int(t / beat)
	at, _ := Step(0, 0, 1, 0.6, 200, t-float64(step)*beat) // the closed form needs no state
	a, b := loading[step%7], loading[(step+1)%7]
	size := float64(gtx.Dp(48))
	turn := 2 * math.Pi * (t/4.666 + (float64(step)+at)/4)
	var p clip.Path
	p.Begin(gtx.Ops)
	for i := range a {
		r := size * 38 / 48 * 0.833 * (a[i] + (b[i]-a[i])*at)
		sin, cos := math.Sincos(turn + 2*math.Pi*float64(i)/float64(len(a)))
		point := f32.Pt(float32(size/2+r*cos), float32(size/2+r*sin))
		if i == 0 {
			p.MoveTo(point)
		} else {
			p.LineTo(point)
		}
	}
	p.Close()
	paint.FillShape(gtx.Ops, primary, clip.Outline{Path: p.End()}.Op())
	return layout.Dimensions{Size: image.Pt(int(size), int(size))}
}
```

- **Gio has no blur.** Blur once into an image and keep the `ImageOp`. Making a new one each
  frame uploads a texture each frame. `gioui.org/x/component` stacks solid rounded rectangles
  instead, which shows as bands.
- **Gio caches a path by the op list that holds it**, together with its scale. Record the wave
  once in its own `op.Ops` and move it with `op.Affine`. Twenty waves went from 15.3 MB and
  16,152 allocations a frame to 351 KB and 173.
- `loading.json` is the output of `loadingShapes(120)`, written by `node`.
- Reduced motion: pass `reduce` to the spring, hold one shape, and do not call `phase`.

### Icons

The library's `symbols` package holds outlines made ahead of time at weight 400, with an
optional filled form. Gio cannot set a font's axes, so there is no weight, grade or optical
size to choose at run time. Crossfade the two forms for a selected icon.

## Web

Wails windows on Linux use WebKitGTK; Electron uses Chromium. The same CSS draws the same
picture in both, with three exceptions listed under the stylesheet. Take the colours from the
shared `palette.js`, and the two spring strings from [motion.md](motion.md#web).

### The stylesheet

```css
/* m3.css: Material 3 surfaces without a library. Colours come from the theme. */
@property --grow { syntax: "<number>"; inherits: false; initial-value: 0; }
@property --press { syntax: "<percentage>"; inherits: false; initial-value: 0%; }
@property --hover { syntax: "<percentage>"; inherits: false; initial-value: 0%; }
@property --px { syntax: "<length-percentage>"; inherits: false; initial-value: 50%; }
@property --py { syntax: "<length-percentage>"; inherits: false; initial-value: 50%; }

:root {
    --fast-spatial: 359ms var(--m-spring-60);     /* both strings are in motion.md */
    --effects: 231ms var(--m-spring-100);
    --elevation-1: 0 1px 2px rgb(0 0 0 / .3), 0 1px 3px 1px rgb(0 0 0 / .15);
    --elevation-2: 0 1px 2px rgb(0 0 0 / .3), 0 2px 6px 2px rgb(0 0 0 / .15);
    --elevation-3: 0 1px 3px rgb(0 0 0 / .3), 0 4px 8px 3px rgb(0 0 0 / .15);
    --elevation-4: 0 2px 3px rgb(0 0 0 / .3), 0 6px 10px 4px rgb(0 0 0 / .15);
    --elevation-5: 0 4px 4px rgb(0 0 0 / .3), 0 8px 12px 6px rgb(0 0 0 / .15);
}

/* State layer and ripple: a background of the surface itself, so every corner
   cuts it and nothing needs overflow: hidden. m3.mjs sets the four numbers. */
.state {
    --wash: color-mix(in srgb, currentColor var(--hover), transparent);
    --drop: color-mix(in srgb, currentColor var(--press), transparent);
    --reach: calc(var(--r0, 0px) + (var(--r1, 0px) - var(--r0, 0px)) * var(--grow));
    background-image:
        linear-gradient(var(--wash), var(--wash)),
        radial-gradient(circle at var(--px) var(--py), var(--drop) var(--reach), transparent calc(var(--reach) + 1px));
    /* one list, so a press cannot drop the corner's own transition */
    transition: var(--moves, outline-width 0s), --hover 150ms linear, --press var(--fade, 150ms) linear;
}
.state:hover { --hover: 8%; }
.state:is(:focus-visible, :has(:focus-visible)) { --hover: 10%; }
.state[data-pressed] { --press: 10%; --fade: 75ms; }
.state[data-ripple] {
    animation: ripple 450ms cubic-bezier(.2, 0, 0, 1) forwards, ripple-centre 450ms linear forwards;
}
@keyframes ripple { from { --grow: 0; } to { --grow: 1; } }
@keyframes ripple-centre { to { --px: 50%; --py: 50%; } }

/* Button: 40 tall, round at rest, 8 pressed. */
.button {
    height: 40px; padding: 0 16px; border: 0; border-radius: 20px;
    background-color: var(--primary); color: var(--on-primary);
    font: 500 14px/20px system-ui; cursor: pointer;
    --moves: border-radius var(--effects);
}
.button[data-pressed] { border-radius: 8px; }
.button:disabled { opacity: .38; cursor: default; background-image: none; }

/* Connected group: native radios give the arrow keys and the single tab stop. */
.group { display: inline-flex; gap: 2px; border: 0; margin: 0; padding: 0; }
.group label {
    display: grid; place-items: center; height: 40px; min-width: 48px; padding: 0 16px;
    box-sizing: border-box; border-radius: 8px; cursor: pointer;
    background-color: var(--secondary-container); color: var(--on-secondary-container);
    font: 500 14px/20px system-ui;
    --moves: border-radius var(--fast-spatial);
}
.group input { position: absolute; opacity: 0; pointer-events: none; }
.group label:has(:checked) { border-radius: 20px; background-color: var(--primary); color: var(--on-primary); }
.group label[data-pressed] { border-radius: 4px; }
.group label:first-child { border-start-start-radius: 20px; border-end-start-radius: 20px; }
.group label:last-child { border-start-end-radius: 20px; border-end-end-radius: 20px; }

.button:focus-visible, .group label:has(:focus-visible), .switch:focus-visible {
    outline: 3px solid var(--secondary); outline-offset: 2px;
}

/* Slider: a native range in a span. WebKitGTK draws no ::before or ::after on a
   range input, so the track belongs to the span. m3.mjs keeps --v at 0..1. */
.slider {
    --at: calc(2px + (100% - 4px) * var(--v, 0)); --knob: 4px;
    position: relative; display: inline-block; width: 240px; height: 44px;
}
.slider:has(:active, :focus-visible) { --knob: 2px; }
.slider::before, .slider::after { content: ""; position: absolute; top: 14px; height: 16px; }
.slider::before {
    left: 0; width: max(0px, calc(var(--at) - var(--knob) / 2 - 6px));
    border-radius: 8px 2px 2px 8px; background: var(--primary);
}
.slider::after {
    left: calc(var(--at) + var(--knob) / 2 + 6px); right: 0; border-radius: 2px 8px 8px 2px;
    background: radial-gradient(circle at calc(100% - 6px) 50%, var(--on-secondary-container) 1.5px, transparent 2.5px)
        var(--secondary-container);
}
.slider input {
    position: absolute; inset: 0; z-index: 1; width: 100%; margin: 0;
    appearance: none; background: none; outline: none; cursor: pointer;
}
.slider input::-webkit-slider-thumb {
    appearance: none; width: 4px; height: 44px; border-radius: 2px;
    background: linear-gradient(var(--primary), var(--primary)) center / var(--knob) 100% no-repeat;
}

/* Switch: a native checkbox; the handle is its ::before. */
.switch {
    appearance: none; position: relative; width: 52px; height: 32px; margin: 0; cursor: pointer;
    box-sizing: border-box; border: 2px solid var(--outline); border-radius: 16px;
    background: var(--surface-container-highest);
    transition: background-color var(--effects), border-color var(--effects);
}
.switch::before {
    --d: 16px;
    content: ""; position: absolute; left: 14px; top: 14px; width: var(--d); height: var(--d);
    translate: -50% -50%; border-radius: 50%; background: var(--outline);
    transition: left var(--fast-spatial), width var(--fast-spatial), height var(--fast-spatial),
                box-shadow 15ms linear;
}
.switch:checked { border-color: var(--primary); background: var(--primary); }
.switch:checked::before { --d: 24px; left: 34px; background: var(--on-primary); }
.switch:active::before { --d: 28px; }
.switch:hover::before { box-shadow: 0 0 0 calc((40px - var(--d)) / 2) color-mix(in srgb, var(--primary) 8%, transparent); }

/* Wavy progress: one wave drawn wide, slid by a transform, and capped round. */
.wave { display: block; width: 240px; height: 10px; overflow: visible; }
.wave .run { animation: wave 1s linear infinite; }
.wave .cap { animation: cap .5s cubic-bezier(.37, 0, .63, 1) infinite alternate; }
@keyframes wave { to { transform: translateX(40px); } }
@keyframes cap { from { transform: translateY(var(--amp)); } to { transform: translateY(calc(-1 * var(--amp))); } }

/* A variable axis needs @font-face: a family found through the system ignores it. */
@font-face { font-family: "Symbols"; src: url("symbols.ttf"); font-weight: 100 700; font-display: block; }
.symbol {
    font: 400 24px/1 "Symbols"; font-variation-settings: "FILL" var(--fill, 0), "GRAD" 0, "opsz" 24;
    transition: --fill 150ms linear;
}
@property --fill { syntax: "<number>"; inherits: true; initial-value: 0; }
.symbol.on { --fill: 1; }

.loading { width: 48px; height: 48px; color: var(--primary); }

@media (prefers-reduced-motion: reduce) {
    .state, .state[data-ripple], .button, .group label, .switch, .switch::before { transition-duration: 0s; animation: none; }
    .state[data-ripple] { --grow: 1; --px: 50%; --py: 50%; }
    .wave .run, .wave .cap { animation: none; }
}
@media (forced-colors: active) { .state { background-image: none; } }
```

WebKitGTK differs from Chromium in these, all tested in 2.54.3:

| Trap | What to do |
|---|---|
| `::before` and `::after` draw nothing on `<input type="range">` | put the track on a wrapper `span`. They do work on a checkbox |
| the CSS `d` property does not exist | set the `d` attribute, or animate `clip-path: path()` |
| `corner-shape` does not exist | do not depend on it |

In both engines:

- **`FILL` is ignored on a family the system provides.** Load the font with `@font-face`.
- A pressed rule that sets `transition` again drops the corner's own transition. Compose the
  list from a variable, as `--moves` does.
- `color-mix(in srgb, currentColor 8%, transparent)` is the state layer in one line. It
  follows the content colour without a second token.
- `linear()` cannot carry speed into a new target. For something a person turns around in
  mid-flight, use `SpringTo` from [motion.md](motion.md#web).

### What CSS cannot know

Where the press landed, the slider's value, and the two animated drawings:

```js
// m3.mjs: the parts of Material 3 that CSS cannot know.
import { loadingShapes } from "./shapes.mjs";

const calm = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

/** Gives a .state element its ripple. Returns the function that removes it. */
export function ripple(node) {
    let since = 0, timer = 0;
    const down = (x, y) => {
        clearTimeout(timer);
        const { width: w, height: h } = node.getBoundingClientRect();
        const set = (k, v) => node.style.setProperty(k, `${v}px`);
        set("--px", x); set("--py", y);
        set("--r0", Math.max(w, h) * 0.3); set("--r1", Math.hypot(w, h) / 2 + 10);
        node.removeAttribute("data-ripple");
        void node.offsetWidth;                       // restart the growth on a second press
        node.setAttribute("data-ripple", "");        // stays, so the growth ends behind the fade
        node.setAttribute("data-pressed", "");
        since = performance.now();
    };
    // a quick tap still shows for 225 ms
    const up = () => {
        timer = setTimeout(() => node.removeAttribute("data-pressed"), Math.max(0, 225 - (performance.now() - since)));
    };
    const pointer = e => {
        if (e.button) return;
        const box = node.getBoundingClientRect();
        down(e.clientX - box.left, e.clientY - box.top);
        addEventListener("pointerup", up, { once: true });
        addEventListener("pointercancel", up, { once: true });
    };
    const keydown = e => {
        if (e.key === " " || e.key === "Enter") e.repeat || down(node.clientWidth / 2, node.clientHeight / 2);
    };
    node.addEventListener("pointerdown", pointer);
    node.addEventListener("keydown", keydown);
    node.addEventListener("keyup", up);
    return () => {
        node.removeEventListener("pointerdown", pointer);
        node.removeEventListener("keydown", keydown);
        node.removeEventListener("keyup", up);
    };
}

/** Keeps --v on <span class="slider"><input type="range"></span>. */
export function slider(node) {
    const input = node.querySelector("input"), { min, max } = input;
    const set = () => node.style.setProperty("--v", (input.value - min) / (max - min));
    input.addEventListener("input", set);
    set();
    return () => input.removeEventListener("input", set);
}

/** Draws a determinate wave, value 0..1, into <svg class="wave" viewBox="0 0 240 10">. */
export function wave(svg, value, width = 240) {
    const head = 2 + (width - 4) * value, amp = value <= 0.1 || value >= 0.95 ? 0 : 3;
    const id = svg.dataset.wave ??= `wave-${crypto.randomUUID()}`;
    let d = "M-40 5", sign = 1;
    for (let x = -40; x < width + 40; x += 20, sign = -sign) d += `q10 ${sign * amp * 2} 20 0`;
    // a clip cuts the stroke square, so a disc rides each end: same beat, its own phase
    const cap = x => `<circle class="cap" cx="${x}" cy="5" r="2" style="--amp:${amp}px;animation-delay:${
        -(((0.25 - x / 40) % 1) + 1) % 1}s"/>`;
    const rest = head + 8 < width - 2 ? `<path d="M${head + 8} 5H${width - 2}" stroke="var(--secondary-container)"/>` : "";
    svg.innerHTML = `<clipPath id="${id}"><path d="M2 -2H${head}V12H2z"/></clipPath>
        <g fill="none" stroke-width="4" stroke-linecap="round">
        <g clip-path="url(#${id})"><path class="run" d="${d}" stroke="var(--primary)"/></g>${rest}</g>
        <g fill="var(--primary)">${cap(2)}${cap(head)}<circle cx="${width - 2}" cy="5" r="2"/></g>`;
}

/** Runs the loading indicator in <svg class="loading" viewBox="-24 -24 48 48"><path/></svg>. */
export function loading(svg) {
    const shapes = loadingShapes(120), path = svg.querySelector("path"), size = 38 * 0.833;
    const w = Math.sqrt(200), d = w * 0.8;
    const spring = t => 1 - Math.exp(-0.6 * w * t) * (Math.cos(d * t) + 0.75 * Math.sin(d * t));
    let frame = 0;
    const draw = now => {
        const t = now / 1000, step = Math.floor(t / 0.65), p = calm() ? 0 : spring(t % 0.65);
        const a = shapes[step % 7], b = shapes[(step + 1) % 7];
        const turn = calm() ? 0 : 2 * Math.PI * (t / 4.666 + (step + p) / 4);
        let out = "";
        for (let i = 0; i < 120; i++) {
            const r = size * (a[i] + (b[i] - a[i]) * p), at = turn + Math.PI * i / 60;
            out += `${i ? "L" : "M"}${(r * Math.cos(at)).toFixed(2)} ${(r * Math.sin(at)).toFixed(2)}`;
        }
        path.setAttribute("d", out + "Z");
        frame = requestAnimationFrame(draw);
    };
    const watch = new IntersectionObserver(([e]) => {   // nothing runs out of sight
        cancelAnimationFrame(frame);
        if (e.isIntersecting) frame = requestAnimationFrame(draw);
    });
    watch.observe(svg);
    return () => { watch.disconnect(); cancelAnimationFrame(frame); };
}
```

State is kept in `data-` attributes, not classes, because Svelte and React both write `class`
and would remove it.

### Svelte in Wails

An attachment runs when the element appears and runs the returned function when it goes:

```svelte
<script>
    import { ripple } from "./m3.mjs";
    let { label, options, value = $bindable() } = $props();
    const name = $props.id();
</script>

<fieldset class="group" aria-label={label}>
    {#each options as option (option)}
        <label class="state" {@attach ripple}>
            <input type="radio" {name} value={option} bind:group={value}>{option}
        </label>
    {/each}
</fieldset>
```

`{@attach}` needs Svelte 5.29. On older versions wrap the same function in an action:
`use:` expects `{ destroy }` back, not a function.

Check in WebKitGTK, not only in a browser: a missing slider track does not show in Chromium.
Follow the desktop's `theme.motion.reduce` as well as the media query; the two can differ.

### React in Electron

Since React 19 a `ref` may return its own cleanup, so the same function fits with no wrapper:

```jsx
import { useId } from "react";
import { ripple } from "./m3.mjs";

export function Range({ label, options, value, onChange }) {
    const name = useId();
    return (
        <fieldset className="group" aria-label={label}>
            {options.map(option => (
                <label className="state" ref={ripple} key={option}>
                    <input type="radio" name={name} checked={option === value} onChange={() => onChange(option)} />
                    {option}
                </label>
            ))}
        </fieldset>
    );
}
```

On React 18 call `ripple(ref.current)` in `useEffect` and return its result. Pass a stable
function as the `ref`: an inline arrow is a new function each render and attaches again.

## Terminal

A terminal has cells, not corners. The shared `term` package therefore **draws Lithic's frames
whatever the style**, and follows only the reader's colours, light or dark, contrast and tint
(`docs/lithic/library/go/term/style.go`). The output below is the same, byte for byte, with
`LITHIC_DESIGN=lithic` and `LITHIC_DESIGN=material`.

```go
// main.go: a terminal under the Material style: the reader's colours, Lithic's frames.
package main

import (
	"fmt"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/term"
)

func main() {
	th := term.NewThemeFor(palette.ReadDesktop())
	fmt.Println(term.RenderPlaque(th, term.Plaque{Label: "Install", Kind: term.PlaqueGold, Focused: true}))
	fmt.Println(term.RenderToggle(th, term.Toggle{Label: "Restart when done", On: true}))
	fmt.Println(term.RenderBladeProgress(th, term.BladeProgress{Width: 40, Fraction: 0.6, Active: true}))
}
```

| Material idea | In a terminal |
|---|---|
| Pill, corner morph, shadow | nothing. Do not imitate a pill with half-circle glyphs: they need a patched font and break in the console |
| State layer | a mixed background colour on the focused cells, plus the focus mark |
| Ripple | nothing |
| Selected | the `container` role behind the text, and a mark that reads without colour |
| Wavy progress | a flat bar and the percentage as text |
| Loading indicator | `term.RenderWorking`, a few frames a second; a still word when motion is reduced |
| Symbols | a word, or a glyph from the library's own set |

Test on a real PTY, at 80 and 120 columns, with `LITHIC_GLYPHS=console` and `unicode`.

## Performance traps

Measured on one machine (Mesa, GL). Read the ratios, not the totals.

| Trap | Cost | Do this |
|---|---|---|
| Animating `FILL` in QML | 600 values on 12 icons: 1159 MB kept | two faces, 4 MB |
| `clip: true` on 40 items | 81 batches. Without it, 2 | round the item's own rectangle |
| `layer.enabled` on 40 items | 40 alpha batches and 40 textures | draw the shape as geometry |
| A mask (`OpacityMask`, `MultiEffect`) for the ripple | one or two textures a part, all the time | a gradient in a path, or a shader |
| `Shape` in place of `Rectangle` | 40 with the curve renderer still make 2 batches, but each path is rebuilt when it changes | `Rectangle` for anything rounded, `Shape` while it morphs |
| `Canvas` redrawn each frame | raster on the CPU, then an upload | a shader or a node |
| A path built in JavaScript each frame | 73 points: fine for one spinner | C++ for many |
| A cached shadow that animates | a new texture each frame | `cached: false` while it moves |
| A new Gio path each frame | 20 waves: 16,152 allocations | keep the op list |
| A new Gio `ImageOp` each frame | an upload each frame | keep it until the size changes |
| Animating `border-radius` or `box-shadow` on a list | a repaint each frame for each row | only on the part under the pointer |
| `clip-path` animated during a drag | material-web turns it off in its own slider | set it directly |
| `requestAnimationFrame` out of sight | frames for nothing | `IntersectionObserver` |

Two corrections to common advice. Qt's `clip` does **not** render to a texture: it uses the
scissor, or the stencil when turned, and what it costs is batching. And a `Rectangle` that is
fully transparent with no border makes **no node**, so an idle state layer is free
(`qquickrectangle.cpp`).

To see batches, run with `QSG_RENDERER_DEBUG=render`. To see frames asked for at rest, use
`QSG_RENDER_TIMING=1`: the output must stop.

## Check it

Render off the reader's screen, as [Lithic's page](../lithic/working.md#verify) explains. The
shared gallery takes the style from the environment:

```sh
cd docs/lithic/examples/qml
QT_FORCE_STDERR_LOGGING=1 QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    LITHIC_PAGE=controls LITHIC_MODE=dark LITHIC_DESIGN=material \
    LITHIC_CAPTURE_PATH=/var/tmp/material.png qml6 -I ../../library/qml Gallery.qml
```

The offscreen platform draws in software. `Shape`, shaders and `RectangularShadow` need a GPU
renderer, so check those in a private headless weston:

```sh
#!/bin/sh
# weston.sh: run a command in a private headless weston that draws with GL.
# Use: ./weston.sh qml6 -I imports Page.qml
d=$(mktemp -d "${TMPDIR:-/var/tmp}/m3.XXXX")
XDG_RUNTIME_DIR=$d weston --backend=headless --renderer=gl --width=1000 --height=800 \
    --socket=wl-m3 --idle-time=0 >"$d/log" 2>&1 &
p=$! i=0
while [ ! -S "$d/wl-m3" ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
XDG_RUNTIME_DIR=$d WAYLAND_DISPLAY=wl-m3 QT_QPA_PLATFORM=wayland \
    QT_FORCE_STDERR_LOGGING=1 timeout 40 "$@"
r=$?
kill $p; wait $p 2>/dev/null; rm -rf "$d"; exit $r
```

For the web, take a picture in both engines. Chromium has `--headless --screenshot`; for
WebKitGTK open the page in a small window under `xvfb-run`.

Then look for these, and go through [checklist.md](checklist.md):

- Hold the pointer near a round corner. No colour may show outside the shape.
- Press and let go at once. The ripple still shows.
- Press again before it fades. It starts over without a flash.
- Turn a switch back in mid-flight. It slows and turns, it does not jump.
- Put the slider at 0 and at 100. The ends stay round and the stop disappears under the handle.
- Reduced motion: every state is still there and nothing moves.
- Leave it alone for a second. No frames are drawn.

## Learn from these

Read on 2026-12-13. **GPL code may be studied, not copied**: describe the idea and write it
again. "Right" and "wrong" are against Google's numbers, not a judgement of the project; many
of the differences are choices.

### Shells in QML

| Project | Licence, commit | Right | Wrong or different |
|---|---|---|---|
| [Dux Shell](https://github.com/duxlabs-dev/dux-shell) and its DCommon submodule | MIT; `7c1023d1`, `416b0054` | **The best one to read.** The ripple shader has Compose's exact geometry and times. Corners of a group and of a button each have their own spring. The standard group widens 15 % | the wave is 20 long by default; the slider is 24 thick; the loading morph is clamped, so it never bounces |
| [end-4 dots-hyprland](https://github.com/end-4/dots-hyprland) | GPL-3.0; `cbd6bd02` | connected groups, a tall-handle slider and symbols long before others | the ripple takes 1200 ms and always masks through a layer; the loading beat is 800; the wave is redrawn on a `Canvas` each frame; `FILL` moves in steps of 0.1 |
| [ii-p3drovfx](https://github.com/P3DROVFX/ii-p3drovfx) | GPL-3.0; `3086c28f` | the wave is one shape slid sideways; `FILL` is only 0 or 1; the ripple loads on demand | the wave is 22 long at 900 ms; the ring does not move |
| [Caelestia](https://github.com/caelestia-dots/shell) | GPL-3.0; `b51fdb35` | the ripple is a gradient in a path, with no mask; real matched morphs through m3shapes | the switch is not 52 × 32; the loading turn is 60 degrees; the wave repaints a painted item each frame |
| [iNiR](https://github.com/snowarch/iNiR) | GPL-3.0; `28365436` | the wave is painted once and moved; the layer lives only while a ripple runs | the fluid ripple shader does not premultiply, so its edge is wrong on light |

| To see | Open |
|---|---|
| Ripple and state layer | DCommon `Widgets/StateLayer.qml`, `Widgets/DRipple.qml`, `Shaders/frag/ripple.frag`; Caelestia `components/StateLayer.qml`; end-4 and p3drovfx `modules/common/widgets/RippleButton.qml`; iNiR `modules/common/widgets/FluidRipple.frag` |
| Button press | DCommon `Widgets/DButton.qml`, `Common/PressBounce.qml`; Caelestia `components/controls/ButtonBase.qml` |
| Connected group | DCommon `Widgets/DButtonGroup.qml`, `DButtonGroupSegment.qml`; end-4 `GroupButton.qml`, `SelectionGroupButton.qml`; Caelestia `plugin/src/Caelestia/Components/buttonrow.cpp` |
| Wavy progress | DCommon `Shaders/frag/wave_progress.frag`, `circular_wavy_progress.frag`, `Widgets/M3WaveProgress.qml`; p3drovfx `M3EWavyProgressBar.qml`; iNiR `WavyLine.qml` |
| Loading shapes | DCommon `Widgets/DLoadingIndicator.qml`, `MaterialShapeData.js`; Dux `quickshell/Widgets/MorphShape.qml`; end-4 `MaterialLoadingIndicator.qml` |
| Switch and slider | DCommon `Widgets/DToggle.qml`, `DSlider.qml`; end-4 `StyledSwitch.qml`, `StyledSlider.qml`; Caelestia `StyledSwitch.qml`, `FilledSlider.qml` |
| Shadow | DCommon `Common/ElevationShadow.qml`, `Shaders/frag/elevation_rect.frag`; Caelestia `components/effects/Elevation.qml`; end-4 `StyledRectangularShadow.qml` |
| Springs | DCommon `Common/SpringMath.js`, `SpringMotion.qml` |
| Symbols | DCommon `Widgets/DIcon.qml` (a crossfade); p3drovfx and end-4 `MaterialSymbol.qml` |
| Surface colours | `Common/Appearance.qml` in DCommon; `modules/common/Appearance.qml` in end-4 |

### Shapes

| Project | Licence, commit | Note |
|---|---|---|
| [androidx graphics-shapes](https://github.com/androidx/androidx/tree/androidx-main/graphics/graphics-shapes) | Apache-2.0; `32813ea6` | the original. `Morph.kt`, `FeatureMapping.kt`, `RoundedPolygon.kt`. The shapes themselves are in Compose's `MaterialShapes.kt` |
| [m3shapes](https://github.com/soramanew/m3shapes) | Apache-2.0; `8a6fe896` | a C++ port for Qt with a scene graph node. Corners are matched as Google does. **The one to use for large shapes** |
| [rounded-polygon-qmljs](https://github.com/end-4/rounded-polygon-qmljs) | Apache-2.0; `e31ec4cb` | a JavaScript port drawn on a `Canvas`. Right shapes, but it repaints on the CPU, and an interrupted morph starts again from the last target, not from what is on screen |

### Toolkits and libraries

| Project | Licence, commit | State | Use it for |
|---|---|---|---|
| [Qt Quick Controls Material](https://code.qt.io/cgit/qt/qtdeclarative.git/tree/src/quickcontrols/material) | LGPL-3.0, GPL or commercial; `737dae2b`, 6.12 | maintained. Material 3 sizes with older colours; a 4 track with a round knob; no Expressive part and no morph | its templates, not its look |
| [Gio widgets](https://github.com/gioui/gio) and [gio-x](https://github.com/gioui/gio-x) | Unlicense or MIT; `140e82ce`, `ed3a0828` | maintained. Material 2 | `widget.Clickable`, never `material.Button` |
| [giov](https://github.com/igolaizola/giov) | Unlicense or MIT; `657ba5f4` | the only Material 3 set for Gio found. Last change 2023-02-24 | reading |
| [material-web](https://github.com/material-components/material-web) | Apache-2.0; `cb209f39` | its README says maintenance mode until new maintainers come. Its `labs/gb` folder still gets new work: Expressive button, group, slider and switch, with a ripple in CSS alone | **the best web reference**: `labs/gb/components/`. Do not depend on the package |
| [m3-svelte](https://github.com/KTibow/m3-svelte) | Apache-2.0 or GPL-3.0-only; `24951158` | active, Svelte 5. Springs as `linear()`. Group corners do not morph; the loading indicator turns 154 degrees in a 5 s loop; the wave is rebuilt each frame; layers are 8 % and 12 % | structure, `src/lib/forms/` |
| [m3e](https://github.com/matraic/m3e) | MIT; `75751611` | active web components with React wrappers. Springs and loading match Compose. The ripple is a blurred disc scaled by 4, which Compose's is not | `packages/web/src/core/shared/` |
| [m3eui](https://github.com/boltguo/m3eui) | Apache-2.0; `1ad47009` | active, React. Springs, ripple and loading numbers match. Geometry is worked out in JavaScript each frame, but it stops out of sight. Its effects curve is its own | `packages/m3eui/src/internal/ripple.tsx`, `hooks/useM3ESpring.ts` |

No maintained C++ or KDE library with Expressive parts was found. m3shapes covers shapes only.

## Agent skills

Found on skills.sh and GitHub and read as text. **None was installed or run.** Licence is what
the repository states; "none" means none was found, so take ideas only. Ryoku's own is
`ryoku/vault/skills/ryoku-styles/SKILL.md`.

| Skill | Licence | Teaches | Against Google's sources | We take |
|---|---|---|---|---|
| [Qt agent skills](https://github.com/TheQtCompanyRnD/agent-skills) (`qt-qml`, `qt-qml-review`, `qt-qml-profiler`, `qt-ui-design`) `6b14b705` | Qt commercial or BSD-3-Clause | QML rules, review, profiling | not about Material. Says `clip` forces an offscreen pass and that a transparent `Rectangle` still paints; Qt's own source says neither | the binding and delegate rules |
| [abhixv m3-expressive](https://github.com/aiskillstore/marketplace/tree/main/skills/abhixv/m3-expressive) | none | Expressive tokens, and which spring to use | every spring and curve checked is right | **marking each number "from M3" or "my decision"** |
| [material-expressive-skill](https://github.com/asimawdah/material-expressive-skill) `626f5341` | MIT | a process for design and review | gives few numbers, and says when there is none | refusing to invent a number |
| [android-skills material-3-expressive](https://github.com/albermonte/android-skills) `e9e2f49b` | none | token dumps from the site | sizes match Compose; the springs listed are the standard scheme's | nothing more than Compose gives |
| [material-3-skill](https://github.com/hamen/material-3-skill) `14385f2b` | MIT | baseline tokens and components, widely installed | puts height down to a tint of `primary` (8 %, 11 %), which the tone roles replaced; says Expressive is not on the web, though material-web `labs/gb` has some; names an `md-button-group` element that material-web does not have | the layout of its tables |
| [shelbeely agent skills](https://github.com/shelbeely/shelbeely-agent-skills) `df8b8dbc` | Apache-2.0 | Material motion and the web | its "expressive spring" curve peaks at 13.8 % and its "standard" one at 16.3 %; Google's are 9.5 % and 0.2 %. Spring values are given in words only | nothing |
| [css-spring](https://github.com/motiondivision/ai-kit) `293de53a` | none | springs as `linear()` | right: `linear()` cannot carry speed, and felt time is not settling time | both warnings |
| [motion-design-skill](https://github.com/LottieFiles/motion-design-skill) `d77a9fc8` | MIT | motion in general | not about Material; its durations are its own | asking what a motion is for |
| [giokit skill](https://github.com/hhhapz/giokit) `467348a9` | MIT | Gio rules for one kit | not about Material; the Gio rules hold | input before layout; keep vector shapes; test on a made-up clock |
| [quickshell-skills](https://github.com/hicham-bouchikhi/quickshell-skills) `3736ed26` and [quickshell-skill](https://github.com/dabstractor/quickshell-skill) `d3b231ca` | MIT; none | Quickshell types | not about Material | a list of types to look up |

No skill covered Material 3 in C++ Qt Quick or in Gio.

## Where the sources disagree

| Question | Sources | Ryoku follows |
|---|---|---|
| Ripple growth | Compose: 225, its older curve. material-web: 450, standard | 450 and a fade of 150, as [style.json](style.json) says |
| Ripple edge | Compose: hard. material-web: soft, at least 75 wide | hard, with a small ramp for smoothness |
| Button corner spring | token and MDC: fast spatial. `Button.kt`: default effects, on purpose | `Button.kt`, as [motion.md](motion.md#where-the-sources-disagree) decides. [components.md](components.md#corners-that-change) states the general rule |
| When the loading morph ends | Compose stops its spring at a threshold of 0.1, about 300 ms in and near its peak, then lands | let it settle: the landing is not visible at this size, and no jump is needed |
| Slider handle | Compose cuts from 4 to 2. material-web takes 100 | 100. The snippets cut, to stay short |

Not published: a ripple for the keyboard (Ryoku starts it in the middle), a terminal form of
anything, and a shadow token.

## How the snippets were checked

The blocks on this page are the files that were run, put in by a script, not typed again.

| Stack | Check |
|---|---|
| QML | `qmltestrunner`, 9 tests passed: the spring's peak and rest, reduced motion in mid-flight, corners 20, 8 and 20 of the button, a quick tap that still shows at 210 ms, the group's choice and corners, the slider's geometry, the switch's 16, 28 and 24. Then drawn with Qt 6.12 on GL in a private weston and looked at. `qmllint` gave no warning |
| C++ | built with CMake and drawn in the same weston: seven shapes, a morph past 1, a half-transparent one, four different corners on the ripple, and a half-transparent ink read back as a pixel. Both shaders built with `qsb` |
| Gio | `go vet`, and `go test` on Gio 0.10.3 with a headless window, real pointer events and a made-up clock: spring peak, corners, group choice, and a pixel of the layer. Benchmarks for the wave |
| Web | drawn in Chromium 158 and WebKitGTK 2.54.3, with the corner, growth and group values read back in both. The final timing was read back in WebKitGTK only |
| Svelte, React | Svelte 5.57.2 compiled with no warning and React 19.3 was bundled. Both pressed, chose and let go correctly in WebKitGTK and Chromium |
| Terminal | run on a PTY in two styles and compared byte for byte |

**Not checked:** a packaged Wails app, Electron itself, a real phone or Google's own app beside
ours, a screen reader, and frame times on weak hardware.

## Sources

All read 2026-12-13. Google code is Apache-2.0. Nothing was copied; values are facts, restated.

| Source | Version | Settled |
|---|---|---|
| [androidx/androidx](https://github.com/androidx/androidx) | `32813ea6` | `material-ripple` geometry and times, `Button.kt`, `Switch.kt`, `Slider.kt`, `WavyProgressIndicator.kt`, `LoadingIndicator.kt`, `MaterialShapes.kt`, tokens |
| [material-web](https://github.com/material-components/material-web) | `cb209f39` | shadow values, the 450 ms ripple, CSS techniques in `labs/gb` |
| [Qt source](https://code.qt.io/cgit/qt/qtdeclarative.git/) | `737dae2b`, 6.12 | `Rectangle` nodes, clipping, the Material style |
| Qt 6.12 documentation: [RectangularShadow](https://doc.qt.io/qt-6/qml-qtquick-effects-rectangularshadow.html), [Shape](https://doc.qt.io/qt-6/qml-qtquick-shapes-shape.html), [PathRectangle](https://doc.qt.io/qt-6/qml-qtquick-pathrectangle.html), [font](https://doc.qt.io/qt-6/qml-qtquick-font.html), [ShaderEffect](https://doc.qt.io/qt-6/qml-qtquick-shadereffect.html), [scene graph renderer](https://doc.qt.io/qt-6/qtquick-visualcanvas-scenegraph-renderer.html) | 6.12 | the blur factor, versions, batching, premultiplied output |
| [Gio source](https://github.com/gioui/gio) | `140e82ce` | linear blending, the path cache (`gpu/gpu.go`), `Clickable.History` |
| [Svelte attachments](https://svelte.dev/docs/svelte/@attach), [React refs](https://react.dev/reference/react-dom/components/common#ref-callback) | 5.57, 19.3 | cleanup functions |
| Projects in [Learn from these](#learn-from-these) and [Agent skills](#agent-skills) | commits beside each | their own rows |
