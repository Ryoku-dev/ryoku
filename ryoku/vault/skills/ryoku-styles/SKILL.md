---
name: ryoku-styles
description: >
  Build or review UI and motion in one of Ryoku's four styles: Lithic, Material
  (Material 3, M3 Expressive), Adwaita and Fluent, in QML, C++ Qt Quick, Go with
  Gio, the web (Svelte and Wails, React and Electron) or a terminal. Use when
  someone draws a new part, app or window for Ryoku, or fixes one that looks wrong
  in a style. Triggers: ripple, state layer, corner morph, connected buttons,
  segmented control, slider, switch, elevation, shadow, wavy progress, loading
  indicator, Material Symbols, springs, easing, reduced motion, "make it look like
  Material", "it looks like Lithic with round corners". Not for changing the
  settings of a running desktop: use the ryoku skill.
---

# Ryoku styles

Everything Ryoku draws wears the style and the colours the reader chose once, in Settings ›
Appearance › Style. This skill says which page to read, in what order to work, and how to
prove the result. The numbers live in the pages, not here.

## When to use this skill

- Drawing a new part, window or app for Ryoku, in any stack.
- A part looks wrong in one style: a wrong corner, a doubled layer, a bounce that should not
  be there.
- Adding or changing a part in the shared library (`docs/lithic/library/`).

To change a bar, a theme or a setting on a running desktop, use the `ryoku` skill.

## Where the pages are

On an installed machine they are in `~/.local/share/ryoku/vault/wiki/styles/`, read-only, one
folder a style. In a Ryoku source checkout they are in `docs/`; there, read those. With neither,
read them at <https://github.com/ryoku-dev/ryoku/tree/main/docs>, and say so if you cannot. Never
fill in a number from memory. The library and the pictures some pages link to are only in the
checkout and online.

| The reader chose | Read |
|---|---|
| any style | `lithic/styles.md`: the rule every surface meets |
| Lithic | `lithic/look.md` first: its layers, cuts, springs and hover answers in numbers. Then `lithic/` |
| Material | `material/` |
| Adwaita | `adwaita/` |
| Fluent | `fluent/` |

Each folder has the same pages:

| Page | Answers |
|---|---|
| `README.md` | what the style is, and what to read next |
| `design.md`, `layout.md` | shape, elevation, type, window and spacing |
| `palette.md` | which colour role goes where |
| `components.md` | the exact sizes and states of one part |
| `motion.md` | what moves, on which spring or curve, and what must not |
| `working.md` | how to build it in your stack, with snippets that were run |
| `checklist.md` | the yes or no review |

A surface has to work in all four, so name the style you start in and check the other three.

## Order of work

In Lithic, read `lithic/look.md` before anything else and end with its yes or no list. The side,
the page and a card are three tones there; one dark tone for all is the most common mistake.

1. **Find the part in `components.md`.** If the shared library has it, use the library's part
   and stop. Do not draw a second one.
2. **Read its size, colours and states** in the style's own pages. Never carry a number from
   one style to another: a Material switch is not a rounded Lithic switch.
3. **Draw the still states**: rest, hover, focus, pressed, selected, disabled. Use roles for
   colours and the style's table for corners.
4. **Add motion last**, from `motion.md`. Ask what moves, what stays still, and what happens
   when the person changes their mind halfway.
5. **Turn on reduced motion.** Every state must still read.
6. **Check** it ([below](#check-it)) and go through `checklist.md`.

## Rules in every stack

- No colour value and no corner radius written by hand in a surface. No private style or
  colour picker.
- One part, one shape: the fill, the state layer, the ring and the clip share one corner.
- Draw one state layer, the strongest. Cut it by geometry, not by a mask.
- State changes at once. Motion only follows it, can be interrupted, and then stops.
- Nothing asks for frames at rest.
- Keep direct manipulation under the pointer in every surface, including docked and full-page views. Preserve the grab offset of a dragged row; shift neighboring rows to open a visible gap at the actual drop position, including across section boundaries. Let the list scroll near its edges while the grab stays active. Anchor a volume pill just above the cursor in both axes, not to the bar or slider edge. Show the displayed percentage without changing it on hover, and hide the pill on leave unless the drag is active.
- Opacity and colour never overshoot. A corner is clamped between 0 and half the height.

## Rules by stack

**QML.** Import `Lithic` and read `Lithic.style`, `Lithic.paint()` and `Lithic.duration()`. Build
controls on `QtQuick.Templates`. Do not animate a font's variable axes: memory grows with every
new value. Do not use `clip` or `layer.enabled` to round something. `SpringAnimation` is not
Material's spring; use the one in `material/motion.md`.

**C++ in Qt Quick.** Only for many copies, or a shape that changes every frame. Step on the GUI
thread and draw in `updatePaintNode`. Colours enter and leave a shader premultiplied.

**Go with Gio.** Use `kit` with `theme.NewFor(palette.ReadDesktop())`. Handle input before
layout. Gio blends in linear light, so mix state layers in sRGB. Keep op lists and images
between frames. Request a frame only while something moves. For sortable clickable rows, put a `pointer.PassOp` hit region over the draggable body (not trailing action buttons), and issue `pointer.GrabCmd` only after a movement threshold so a tap still clicks and touch scrolling still works. Keep the grabbed handler's coordinate origin fixed in the viewport even as rows and section headings shift or scroll; moving the input with the preview changes the coordinate basis of later events. Lay out the landing gap separately from the floating row. Use a paint-only `op.Defer` preview translated by the pointer delta, not a second interactive row; this keeps it visible outside scroller clips without adding competing hit targets.

**Web.** Use native inputs, `data-` attributes for state, and one `--moves` list for
transitions. Test in WebKitGTK as well as Chromium: a range input draws no `::before` there.
`linear()` is fine one way; it loses speed when reversed.

**Terminal.** The shared `term` package draws Lithic's frames in every style and follows only
the colours. Do not fake pills, shadows or ripples. A state must read without colour.

## Check it

Never test on the reader's live desktop. From the checkout:

```sh
cd docs/lithic/examples/qml
QT_FORCE_STDERR_LOGGING=1 QT_QPA_PLATFORM=offscreen QML_XHR_ALLOW_FILE_READ=1 \
    LITHIC_PAGE=controls LITHIC_MODE=dark LITHIC_DESIGN=material \
    LITHIC_CAPTURE_PATH=/var/tmp/controls.png qml6 -I ../../library/qml Gallery.qml
```

- `LITHIC_DESIGN` is `lithic`, `material`, `adwaita` or `fluent`. `LITHIC_MODE` is `dark`,
  `light` or `follow` (the wallpaper's colours). `LITHIC_PAGE` is `foundation`, `controls`,
  `lists` or `overlays`. Delete the picture afterwards.
- The offscreen platform draws no shaders. `material/working.md` has the script for a
  private GPU session, and the commands for Gio, the web and a terminal.
- Look at the picture beside the style's numbers. Then check hover, press, a quick tap, a
  change halfway, the keyboard, both ends of every range, reduced motion, and rest.

Say what you checked and what you did not.

## Examples

- *"The segmented control looks off in Material."* Read `material/components.md`,
  connected group. Check the gap of 2, the inner corners (8, pressed 4, chosen half the height)
  and that no plane slides. Fix the library's part, not the page that uses it.
- *"Add a ripple to this Svelte button."* Read `material/working.md`, Web. Use the `.state`
  class and the attachment, and only when the style is Material: the other three have none.
- *"Make this panel open nicely."* Read `motion.md` in the folder of the chosen style. The answer
  is different in each.
