# Motion

Motion in Ryoku answers the hand or a change of state, briefly, at the
display's own refresh rate, and stops. A window at rest may keep a little
life (a clock, a scan across the plates), but only while it is the focused
window and motion is allowed. Reduced motion makes the change land at once
without changing what the reader can do.

The springs, the sliding mark, the lift and the edge light are in
[look.md](look.md#springs) with their numbers. The examples below record how
Ryoku Settings (the Hub) moves. Paths: the Hub is
`ryoku/hub/quickshell/`, the QML library `docs/lithic/library/qml/Lithic/`.
Durations are in milliseconds. Most go through `Lithic.duration()`, which
returns 0 under reduced motion (`Lithic.qml:191-192`); the rest are skipped
or jump under reduced motion as [Reduced motion](#reduced-motion) lists.

## Choosing motion

Start with the question the motion answers: *did that press land, what
changed, or where did this panel come from?* If stopping it changes none of
those answers, leave it still. Material's
[transition guidance](https://m3.material.io/styles/motion/transitions/applying-transitions)
uses consistent directions and stable layouts. Its
[MotionScheme](https://developer.android.com/reference/kotlin/androidx/compose/material3/MotionScheme)
separates **effects** (colour and opacity) from **spatial motion** (position,
shape and size). Do the same with Lithic's existing tokens.

| Cause | What moves | What stays still |
|---|---|---|
| Hover or keyboard focus | A local wash for hover, a separate visible ring for focus. Use a settling curve for ink and opacity; they never bounce. | Pointer, text layout and hit area. |
| Press or select | Start feedback on press. Use the plaque's cut and small sink, or move the selected mark or knob. The setting or selection takes effect without waiting for the animation. | The list, row alignment and neighboring targets. |
| Open a different settings page | Keep the index and frame. Use a short arrival on the new page if it helps orientation. | No sliding a viewport's width between unrelated destinations, no replay on refresh. |
| Unfold more options | Reveal the adjacent rows from the opener. Only this group expands; its trigger is still usable during the move. | The selected page and opener's position. |
| Add a draft attachment | Make room above the composer, fade in the file chip and ease neighboring chips into place when one is removed. | The composer's bottom edge and the reader's place in earlier messages. |
| Send a chat message | Settle the new message with a short rise and fade. | Earlier messages and focus in the composer. |
| Open or dismiss an overlay | Use the matching scrim and return focus to the opener. Reverse anchored morphs on the same timeline; unanchored dialogs may dismiss faster. | The underlying page. |
| An important first use, detail expansion or result | One larger spatial cue if it makes the relation clearer. Keep it on the object, not on all of its neighbors. | Everything the reader can still act on. |

A new input takes over from the current visual position; it does not queue
another entrance or wait for the last one to settle. Use the big spring for
what changes place or size and the small one for a mark, a knob, an icon or a
lift ([look.md](look.md#springs)). The small one passes its end a little;
colour, opacity, pointer follow and page navigation never do.

Keep a stable input target even when its paint moves. Do not replace or
chase the native cursor, or measure layout on every pointer event. Prefer
opacity and transform for transient paint. Height is justified for a
bounded disclosure whose rows need to reflow, not for hover. Stop requesting
frames when motion settles; prove frame pacing on the target surface,
including fast pointer crossings and interrupted motion, rather than
deducing it from a duration or a screen recording.

See the [interaction study](examples/sheets/README.md#interaction-study) for
the same controls with and without these cues.

## Anchored dialogs and liquid selection

Use an anchored morph when a visible control opens a related dialog. Draw
one silhouette from the opener's exact bounds to the card's bounds. Let the
edges bow in flight and return to the style's cut at both ends. The headline,
details and actions follow the growing surface and are revealed at full
contrast, in that order. Clip them to the moving face; never fade the text in
or scale the glyphs. Release the clip at rest so it cannot crop focus.

On close, reverse the **same timeline**, including the reveal and scrim,
even if opening has not finished. Close the modal and restore focus when
the surface reaches the opener. Keep the opener's bounds fixed during press.
If there is no visible anchor, use the ordinary dialog transition.

For a contiguous sidebar list, move one highlight behind the rows. Let its
leading edge pull away while the trailing edge holds briefly. The front
lands first; the tail catches up, compresses once and settles. Apply
selection immediately; labels, focus and hitboxes stay still. Retarget from
the painted position and shape. Hover stays a separate clipped wash.

### The cut in motion

Keep a short, straight 45-degree face between the shoulders. Shorten the
cut as the face swells and blend its ends into the arc, so the moving cut
reads softly without becoming a radius. At rest use the component's normal
cut token. For a dialog that means the opener's cut at the start and the
card's cut at the end. A drawer or picker may use a different closing arc,
but an anchored dialog uses the same silhouette in both directions.
The parts themselves rest on their own
corners ([design.md](design.md#5-shape-the-cut-scale)). At rest the shoulders
take 0.27 of the cut along the edge and 0.19 into the face; in flight both
open to 0.32 and close again as the plane lands.

## Slider and loading feedback

The [slider and loader study](examples/sheets/control-motion.html) compares
native controls with three treatments. Inspired by the [Wake Slider](https://www.reactbits.dev/micro/wake-slider),
the slider raises a directional wake in one continuous track, without
bars or a separate thumb. The value boundary follows input immediately.
The waiting indicator borrows [Material 3's shape-changing cue](https://m3.material.io/components/loading-indicator/overview):
a masked lobe wraps inside a rotating, chamfered seal while work is pending.
Measurable progress uses a cut blade whose shoulders flex and settle
without passing the reported value.
Under reduced motion, keep the same status text and show a still waiting
mark or snap to the reported value.
The QML (`Slider`, `Working`, `BladeProgress`), web (`.l-slider`, `.l-working`,
`.l-blade-progress`) and Gio (`kit.Slider`, `kit.Working`, `kit.BladeProgress`)
libraries draw them; the terminal kit has no motion. Keep the value and
accessible status independent of paint.

## Checking the motion

Reduced motion skips the transitions without hiding content or changing
focus. Neither requests frames at rest. Compare matching open and close
frames in the target renderer; also check interrupted selection, keyboard
focus, light and dark, and narrow widths.

The [motion study](examples/sheets/overlay-motion.html) compares all four
patterns in one place. The QML library implements them with the timings
below.

## Feedback on smaller surfaces

Keep the hitbox still and move the smallest surface that explains the action.

| Surface | What moves | What stays still |
|---|---|---|
| Placard | A short swell at the leading edge settles into the cut. Dismiss back toward that edge. Pause the Undo clock while hovered or focused. | The message, focus and underlying layout. Do not steal focus when a notice appears. |
| Dropdown | The face unfolds from the trigger edge. Clip the options to the growing face at full opacity. | The trigger and option hitboxes. After keyboard open, focus the chosen or first enabled option. |
| Drawer | The panel advances from its owning edge. Bow only the moving edge, and release it at rest. | The adjacent page. Restore focus to the drawer trigger on close. |
| List and radios | Move one selection fill, or briefly compress the newly checked mark. Retarget from the painted position. | Text, row geometry, native arrow navigation and immediate selection. |
| Slider and dial | Track the value directly during the gesture. On a continuous wake slider, only the contour trails. | The value and hitbox. Never spring the value behind the pointer or hide keyboard steps. |
| Loader | Use a waiting seal when progress is unknown and a cut blade when it is measurable. Stop animating when work ends. | The layout and status text; under reduced motion show a still mark or the reported value. |

Use the quick token for control feedback. Give a drawer time to travel rather
than adding bounce to each child. Do not replay an entrance on hover, scroll,
or unrelated state changes. Reduced motion snaps to the same final state.

### Side drawers and dropdowns

The [side-by-side study](examples/sheets/overlay-motion.html) holds the
layout and colours constant. Compare a slide and fade with a side drawer
that extends from the frame, or compare a fade with a dropdown that opens
from its trigger. In the dropdown study, **Simulate bottom edge** moves the
trigger so the menu opens up instead.

- **Side drawer (`Lithic.Drawer` in QML).** Keep the owning edge straight and flush with the frame.
  Bow the leading edge outward on open and inward on close. The centre
  retreats ahead of the shoulders, and the edge settles into the large cut
  when fully extended. Keep the page in place. Use a scrim only when the
  panel blocks interaction with what is behind it. A persistent inspector
  needs neither a scrim nor modal focus.
- **Dropdown.** Measure the space above and below the trigger before
  opening. Keep the connecting edge still. The free edge swells away from
  the trigger on open and curls back towards it on close, whether the menu
  sits above or below. Keep the alignment and row geometry fixed.
- **Keep the cuts.** On close, blend the moving arc into the diagonal
  shoulders so it does not end in sharp points. Keep the straight faces
  and restore the component's token-sized 45-degree cuts at rest.
- **Retarget the outline.** Clip the final layout as the sheet moves.
  Labels stay at full opacity and never scale or slide on their own.
  If the direction changes midflight, start with the visible shape and
  ease into the opposite curve. Do not flip the bow in a single frame.
  Reduced motion changes the same state immediately.
- **Input follows the surface.** Do not focus or activate a still-clipped
  control. For a keyboard-opened picker, focus the selected option when
  revealed. Escape closes the topmost surface and returns focus to its
  trigger. Trap focus only in a modal drawer.

The study interpolates continuously on display frames, and its own times are a
little longer than the library's so the shapes can be followed. **Slow motion**
plays it at one-third speed. In an app take `drawerIn`/`drawerOut`,
`dropdownIn`/`dropdownOut`, `morph` and `glide` ([The durations](#the-durations)).
Without curved
clips, keep the anchored reveal and omit the bow. A longer study provides
more visible steps; it does not raise the display's refresh rate.

## The curves

| Curve | Where | Source |
|---|---|---|
| **big spring**, `Lithic.curveMove`, `cubic-bezier(0.21, 0.15, 0.18, 1.01)` | what changes place or size: pages, panels, folders, menus, dialogs | `tokens.json` `motion.curveMove`; `ChiselNumberBehavior.qml`; `Tone.travel` with `Tone.ease` |
| **small spring**, `Lithic.curveMark`, `cubic-bezier(0.25, 0.18, 0.2, 1.18)` | marks, knobs, icons, a lift, a cut, the folder chevron, the outline node | `tokens.json` `motion.curveMark`; `ChiselNumberBehavior { mark: true }` |
| **chisel**, `cubic-bezier(0.2, 0, 0, 1)` | colour and opacity | `tokens.json` `motion.curveTint`; `ChiselColorBehavior.qml` |
| `Easing.OutCubic` | the Hub's washes, fades and shades | `components/nav/NavRow.qml` |
| `Easing.InOutSine` | card sparkles and the badge emblem's light | `components/about/TradingCard.qml:659-693`; `components/badge/Emblem.qml:55-61` |

The other styles keep their own curves for the same names. The window animation
preview uses `Easing.OutBack`, because it shows the compositor's "pop" style
(`components/previews/AnimationPreview.qml`).

**Pointer follow is not a spring.** The Hub uses `Chase`
(`library/qml/Lithic/Chase.qml:4-35`): each frame it closes a share of the gap that
depends only on the time passed, `1 - exp(-rate × frameTime)`. At its rate of
28 per second it closes 90% of a move in about 80 ms. It never overshoots,
looks the same at 60 Hz and 165 Hz, runs only while a gap remains, and jumps
under reduced motion.

## The durations

The Hub's own vocabulary (`ryoku/hub/quickshell/Singletons/Tone.qml:39-43`):

| Name | ms | Used for |
|---|---:|---|
| `Tone.quick` | 120 | hover washes in, ink changes, crossfades, the scroll marker |
| `Tone.move` | 240 | a fade: a page, a shade |
| `Tone.travel` | 400 | what changes place, on `Tone.ease` with `Lithic.curveMove`: a row's lean, a page's rise, the narrow drawer |
| `Tone.unfold` | 400 | a folder or the section outline opening |
| `Tone.stagger` | 24 | between tree leaves sliding in (0 under reduced motion) |

The Lithic tokens the Hub uses (`tokens.json` `motion`; `LithicTokens.qml:37-78`):

| Token | ms | Used for |
|---|---:|---|
| `press` | 80 | a cut deepening, a tile pressing in, a plaque's content sinking |
| `spatial` | 400 | the big spring: a page, a panel, an unfold |
| `select` | 300 | the small spring: a mark, a knob, an icon, a lift |
| `pictureZoom` | 500 | a tile's picture zooming under the pointer |
| `hoverIn` / `hoverOut` | 130 / 130 | plaque fills, setting rows, search hits, page rows |
| `navigate` | 200 | page scroll jumps |
| `reveal` | 300 | a section's rise and fade; it rises `size.workPaneRise` (13) |
| `revealStagger` | 24 | between sections rising |
| `dialogIn` / `dialogOut` | 400 / 160 | a dialog with no visible opener rising 12 and dropping 8 |
| `morph` | 480 | a dialog growing out of its opener and closing back into it |
| `dropdownIn` / `dropdownOut` | 400 / 300 | a popover unfolding from its control and folding back |
| `drawerIn` / `drawerOut` | 480 / 400 | a drawer advancing from its edge and going back |
| `glide` | 570 | the sliding mark in lists, segments, tabs, filters and the tree, front first |
| `placardIn` / `placardOut` | 300 / 220 | a placard's swell in and its curl back |
| `placardLife` | 5000 | the Undo window and its draining blade |
| `highlight` | 1600 | a found setting row's highlight fading |
| `countUp` | 640 | Home's readings counting up |
| `wakeFollow` / `wakeSettle` | 75 / 155 | a slider's wake closing on its value and dying away |
| `bladeFlex` | 280 | `BladeProgress` easing to a new value |
| `seal`, `sweep` | 1480, 1280 | the waiting seal and indeterminate `BladeProgress`, while a job runs |

## Hover and press

| What | Motion | Source |
|---|---|---|
| tree row | the hover wash fades in over 120 and out over 240, OutCubic; the row leans 2 px inward over 400 on the big spring; the press wash is `Tone.press`; ink changes take 120 | `components/nav/NavRow.qml:62-131` |
| folder chevron | rotates 90 degrees over 300 on the small spring | `NavRow.qml` |
| plaque | hover fill 130; press deepens the cut from 4 to 6 (small: 3 to 5) and sinks the content 1 px over 80; its icon grows to 1.1 and shrinks to .86 | `Plaque.qml` |
| tile, picture card | rises 4 px over a glow of its picture's colour, the picture zooms to 1.045 over 500; a press shrinks it to .97 over 80 | `Lift.qml` |
| page pane | the outline lights in the accent within 190 px of the pointer | `EdgeLight.qml`, `Pane.qml` |
| icon button | wash over 120; the glyph scales to 0.85 on press; the close glyph turns 90 degrees on hover over 240 | `components/IconButton.qml:22-39` |
| setting row, search hit, page row | hover plane 130 in and out | `SettingRow.qml:143-146`; `components/SearchResults.qml:153-160`; `components/PageRow.qml:27-34` |
| Home figure, studio card, binder and viewer cards | tilt toward the pointer through `Chase`: up to 9 / 5, 8 / 6 and 7 / 5 degrees | `components/Home.qml`, `components/about/` |
| binder card | a hovered card lifts 8 px over 240, OutCubic | `components/about/Binder.qml:467-469` |

## Page transitions

- **A page change** fades the stage in over 240 and slides it from 14 px to
  its place over 400 on the big spring; the slide is 0 under reduced motion
  (`Hub.qml:1004-1022`).
- **Sections rise** as a page opens, the first five only: each fades in and
  settles from 13 px below over 300 on the big spring, 24 ms after the one
  before (`library/qml/Lithic/Reveal.qml:4-45`; `components/SettingsPage.qml:773-783`).
  Only opacity and a translate move, so nothing lays out again. A later
  rebuild of the page moves nothing.
- **Home's entrance**: its groups rise the same way, the carved word stamps
  from 1.06 to 1 over 300 on the chisel curve, and the readings count up over
  640.
- **The tree**: a folder unfolds its height over 400 on the big spring; its leaves
  slide in from 8 px to the side, 24 ms apart, over 400
  (`components/nav/NavFolder.qml`); within a folder the selection mark slides
  front first, its tail catching up, over 570, or lands at a new folder by
  fading in while it widens from 0.6 (`components/nav/NavTree.qml`); the
  section outline unfolds over 400 (`components/nav/NavOutline.qml:20-26`).
- **The sheet**: the folio numeral rolls over 480
  (`components/sheet/Folio.qml:38`), a plate develops over 1100
  (`components/sheet/Plate.qml:32`), the Activity map prints in from the left
  over 900, once (`components/sheet/Activity.qml:74-83`), and the masthead's
  scroll marker follows over 120 (`components/sheet/Masthead.qml:156`).
- **The sidebar**: search and the tree crossfade over 120; the tree peek fades
  over 160 and slides over 400 (`components/nav/HubSidebar.qml:105-139,
  196-200`); in a narrow window the drawer slides over 400 with its scrim
  (`Hub.qml:1024-1048`).
- **Overlays**: a dialog grows out of its opener over 480 and closes back
  along the same frames, or without one rises 12 over 400 and drops 8 over
  160 (`Dialog.qml`); a popover unfolds over 400 and folds over 300
  (`Popover.qml`); a placard swells in over 300 and curls back over 220
  (`Placard.qml`); the binder, card viewer and certificate shades fade over
  240; the binder's detail card grows from 0.94 while fading in from 0.5
  over 260.
- **The style preview** fades in from 0.35 over 240 when the style it shows
  changes (`pages/Style.qml:119-130`).

## Finite loops

- **The Updates dot** pulses three times when it appears (scale 1 to 1.5 over
  420, back over 520), then rests (`components/nav/NavRow.qml:238-243`).
- **`Working`**'s seal turns every 1480 ms and indeterminate
  **`BladeProgress`** sweeps every 1280 ms, only while a job is live.

## Motion at rest

The exact rule the Hub keeps:

1. **Life at rest runs only while Settings is the focused window and motion
   is allowed.** `Ambient.on` is bound to "the window is active and reduce
   motion is off" (`Hub.qml:405-410`). Everything below waits on it.
2. **While on** (`Singletons/Ambient.qml:7-60`):
   - a 1 s timer ticks the masthead's seconds and Home's clock;
   - every 11 s a scan crosses the dithered plates for 2.2 s, stepped at 30
     frames a second (a 33 ms timer) with a cosine ease
     (`components/sheet/Plate.qml:62-63`). Between scans nothing moves, so
     the window draws no frames;
   - on Home, the dust in the light drifts at about 15 frames a second (a
     66 ms timer), only while Home is shown and its plate is roomy
     (`components/Home.qml:426-433`);
   - the sidebar's live figures sample only while the Activity map is shown
     (`components/sheet/Activity.qml:30-37`);
   - Home's system card animates only while the pointer is on it
     (`components/Home.qml:604`).
3. **While off** (unfocused, or reduced motion): no timers and no scan; the
   masthead clock drops its seconds (`components/sheet/Masthead.qml:34`).
4. **Data is not motion.** Home samples its readings every 3 s while focused
   and every 15 s while not, and never once Home is left
   (`components/Home.qml:183`); each sample redraws once.
5. **Cards are still at rest.** Every card effect needs the pointer and
   motion allowed.
6. **One exception:** while the card studio is open on its Badge tab, the
   badge emblem's rim turns, whether or not the window is focused; reduced
   motion stops it (`components/about/CardEditor.qml:323`;
   `components/badge/Emblem.qml:20, 55-61`).

**Frame rates.** Every answer to the hand runs on Qt's animation clock at the
display's refresh rate (165 Hz on a 165 Hz screen), and pointer-follow runs
every frame through `Chase`; none of it is stepped by a timer. Only the
ambient life above is stepped, on purpose: the scan at 30 frames a second
because "a dither reads as stepped anyway" and the window then redraws a few
times a second on average (`Singletons/Ambient.qml:26-28`), the motes at 15,
the clock at 1.

Rendered headless, the window is never active, so `Ambient` stays off and a
render shows the window at rest.

## Reduced motion

Reduce motion has one home, the desktop's `theme.motion.reduce` in
`shell.json`. `Lithic.reduceMotion` reads it with the palette, so an app that
binds nothing still stops; the shell binds it to add low power, the saver and
games. When it is on:

- `Lithic.duration()` returns 0 and `Tone.stagger` is 0, so every change
  lands at once.
- `Reveal` never arms; `Chase` jumps; the folio swaps at once; a plate starts
  developed; the Activity map shows at once; the Updates dot does not pulse.
- `Ambient` is off; cards and the emblem are still.
- A placard keeps its Undo window on a timer, with its blade held whole
  (`Placard.qml:44-84`).

Layout, roles and copy stay identical.

## Other window shapes

A media or conversation window may move while nothing is touched, because
the motion is the content (music playing, an answer being made). The same
gate holds: it runs only while the cause lasts and motion is allowed, and
stops when the view is hidden. Ryotunes' wave progress, for example, moves
only while a track plays and motion is not reduced, its amplitude at 60
frames a second and its phase at 30 (`ryotunes-gio`
`internal/client/ui/look/wave.go:20-22, 150, 166`).

## Stack notes

**QML.** Paint the silhouette with `CutRect` at rest and a separate path or
clip while it moves. Pass every duration through `Lithic.duration()`, or use
`ChiselColorBehavior` and `ChiselNumberBehavior` for simple feedback. Use
Qt's animation clock and gate at-rest work through `Ambient`.

**Gio.** Use `kit` cuts, `anim.Tween` and `anim.Spring` for ordinary feedback.
For an anchored overlay, sample one progress value in both directions and
paint a clip with Gio ops while leaving layout and input bounds fixed.
Invalidate only while the contour moves; `anim.Reduced()` skips that motion.

**Web and Wails.** Keep the semantic dialog or picker, and drive the clip
separately from its hit areas. Respect `prefers-reduced-motion`; a Ryoku
desktop host also passes the desktop's reduce preference to `Lithic.setReduce()`.
Test the installed Wails app's webview, including its fallback where the
preferred clip primitive is unavailable. A Chromium preview is not native proof.
