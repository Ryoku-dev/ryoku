# Renderer core (WP2)

The window's one WebGL2 renderer, its frame scheduler and clock, the plane renderer (a port of
the Hub's `PlaneView.qml`, `LayerItem.qml`, `MorphContours.qml` and `CurvedLetters.qml`, from
0ed936273, unchanged at origin/unstable-dev 3dd4b8264), the card view every surface uses, PNG
capture and the plane harness.

| File | What it holds |
|---|---|
| `context.ts` | `createRenderContext`, `applyLook`, the scheduler (`onFrame`, `redraw`, `invalidate`, `framesDrawn`), the shared `clock`, `contextEpoch`, `target`, `blit` |
| `effect.ts` | What LayerItem asks of Qt's MultiEffect: the colour steps, the smoothstep mask, the blur (padding, five half-size four-tap levels, tent weights) and the one shader every layer piece draws with |
| `raster.ts` | Loads (library and asset SVGs stretched as Qt stretches them, pictures, animated frames through `ImageDecoder`, fonts), what holds them, and the Canvas 2D drawing of a layer's body: text with Qt's Fit, curved letters, paths and morphs |
| `layer.ts` | One layer: its body rasterised per content and texel step, then shadow, outline ring and tone drawn through its pose |
| `planes.ts` | `createPlaneRenderer` (the `PlaneRenderer` contract), `planeEntries`, `qmlLayers` |
| `canvas.tsx` | `CardCanvas` (the `CardCanvasProps` contract) |
| `view.ts` | What a card view shows and where (`fit`, `cardState`), apart from React so the tests reach it |
| `capture.ts` | `capturePng`: a card or plane at exact pixels to PNG bytes in memory |
| `harness.ts` | `#/harness/plane/<template>/<plane>`, the synthetic fixtures and the measurements below |
| `fixtures/` | Made-up pictures for the fixtures: a still PNG, a four-frame animated WebP, an SVG |
| `goldens/` | `_kinds` and `_styles` at t 0 and 1.25 on SwiftShader, which `parity.mjs --goldens` compares against |

## How a plane draws

Everything is laid out in plane pixels at the plane's bake size (`Studio.planeSize`), exactly as
Qt lays it out; the size asked of `plane()` only sets the resolution. For each visible layer, bottom
first with its mirror copy just above:

1. The body (LayerItem's `body` item) is drawn on a canvas covering the silhouette rect (the box,
   plus half the line for stroked paths) at `texels()` of the box's on-screen size, starting at
   the silhouette's top left as Qt's ShaderEffectSource does; the pieces read nothing outside it.
   It is redrawn only when its key changes: the picture and texel step for vectors and pictures,
   the frame for animations, the exact box for text and paths (Qt lays those out to the box), the
   morph's moment for morphs.
2. The shadow (blurred once per body and blur amount, with blurMultiplier 1 and Qt's brightness 1
   and colorization), the outline (LayerItem's ring of copies, 8 to 24 per ring and up to three
   rings, composited in one shader loop) and the tone (the silhouette, or the fill's gradient
   through it, tinted, adjusted, masked; with `adjust.blur` the tone is drawn flat and blurred as
   `layer.enabled` does) are three quads through the pose matrix, the mirror and the plane.
3. The plane is one render of all those quads into the plane's target. A moving layer costs three
   quads and no rasterising.

`qml` layers draw nothing here (they run the reader's own QML, only on the desktop):
`qmlLayers(project, plane?)` lists them so the card can badge them.

## Frames and the clock

Nothing draws at rest. A view registers its draw with `onFrame`; `redraw(draw)` asks for one more
frame for that view alone, `invalidate()` for every view (a load landed, the look or the screen's
scale changed; `ctx.dpr` follows the scale). A view that throws is reported and the others still
draw. The clock advances once per frame in which some view plays, so views that play together
show the same moment; a paused view keeps the moment it stopped on, and under reduced motion
nothing plays.

## Pictures and memory

A plane renderer holds the loads its last drawing of each plane asked for; dropping a plane or
disposing the renderer lets go. A load nobody holds stays 5 s (so undo or a layer shown again
does not load again, like Qt's pixmap cache), then its bitmaps and decoder close and it is
forgotten, so a picture that failed is tried again when next shown. Fonts stay. What stays is
what the window's views show: a still is at most 2048 px a side (16 MB decoded, `studio import`
fits it), an animation its file and at most 24 decoded frames of at most 1024 px (4 MB each).
An animation whose frame will not decode (Chromium then closes its decoder) keeps the frames it
has, shows the last one drawn and counts as ready.

## CardCanvas

It fits the card, or with `focusPlane` the plane alone over the plate at the plane's bake size
and aspect, as the editor's stage is (Canvas.qml). An explicit `view` counts in those units: card
units for the card, plane units for a focused plane. Focused, the pointer drives no world.
`profile`, `editingPin` and `previewPin` are taken as extra props (`CardViewProps` in `view.ts`)
until `CardCanvasProps` carries them: the classic face and the worn badge read the profile, and
the editor's pin reads the two flags.

## Sharing the renderer

`CardCanvas` draws the card into its own target, blits that into the top left corner of the shared
canvas (which only grows) and copies the corner into its own 2D canvas. Measured with
`share=100` (three views, 630x880, 315x440 and 158x220, the time to share one frame of all three,
`gl.finish()` after): the corner way takes a median 0.3 to 0.5 ms on the GPU (p95 at most 1.2)
and 0.5 ms on SwiftShader; resizing the shared canvas to each view in turn takes 6 to 10 ms on the
GPU (p95 up to 14.8) and 26 ms on SwiftShader, since every resize reallocates its drawing buffer.

## Measurements

`node scripts/parity.mjs --drag 240` runs on a mapped window in the sandbox's private weston:

- `drag=240`: the `_drag` fixture (64 layers: glowing icons, gradient shapes, outlined paths, text)
  moved every frame through the scheduler. On an RTX 4060, after the review fixes, the frame builds
  in 0.8 ms of CPU (median; p95 1.3, max 2.2) and 0.37 ms of GPU by timer query (median; p95 10,
  max 13); 0 frames in the 2 s after. The timer's tail is time waiting for the display, not dropped
  frames: in the review's probe frames came every 16.7 ms, none over 20.
- `views=1`: three `CardCanvas` views draw 120 frames in 2 s of play and 0 in 2 s at rest.
- `share=100`: the numbers above.

A hidden window (`scripts/shot.mjs`) gets about one animation frame a second, so frame counts only
mean something on the mapped window.

## Parity

`node scripts/parity.mjs [--only crest,fox] [--at 0,1.25] [--fixtures]` makes each template's
project with the worktree's own `ryoku-hub` in a sandbox, renders every drawn plane at its bake size
with `studio render --plane --at` (on the worktree's Hub QML, which matches that Go) and with this
renderer (SwiftShader, device pixel ratio 1), and writes the mean and max error per plane
(premultiplied, 0 to 255) with a difference picture to `/var/tmp/card-studio-wt/parity-wp2`
(outside the repo: the QML pictures stay private). `--fixtures` adds `_kinds` and `_styles`, whose
raster pictures go in with `studio import`; Go takes no SVG pictures and the web draws no QML, so
those layers are left out of both sides.

The run of 2026-12-20 after the review fixes: 82 template planes at t 0 and 1.25 differ by 0.28
levels on average (median 0.14; the first run had 0.29 and 0.13). The worst are puppet background
(1.09), neon art1 (0.92) and orbit emblem (0.91), all on edges and thin lines. The fixtures:
`_styles` 0.23, `_kinds` 0.32 at t 0 and 0.90 at 1.25 (the WebP frames Qt piles up, below).

Known differences, all small in the numbers:

- Edges: Qt draws a vector at twice its size and samples it once into a box-sized silhouette;
  here the twice-size texture is sampled through the pose with mipmaps. Edges move by a fraction
  of a pixel, which is where every max error sits. Like Qt's, a turned layer's edge is not
  smoothed, and a layer that fills the plane keeps its outer pixels whole (fox background row 0
  went from 40 levels off to 0 when the raster lost its clear border, morph background from 1.1
  to 0.82). Some small layers' outer edges are now sharper than Qt's, which spreads them over two
  pixels (root art1's window, an outline with a glow: 0.13 to 0.18); 16 template planes got worse
  by more than 0.02 and 8 better. Why Qt spreads those edges is not found yet.
- Fonts: the web carries Geologica Regular, Medium and Bold and Martian Mono. This machine has no
  Geologica Regular, so Qt draws body text (400) and lighter weights in Medium; CJK fallbacks also
  differ (`paper`).
- Animated WebP: Qt starts an animation without alpha on the file's background colour (img2webp
  writes white) and skips dispose-to-background for frames without alpha, so it smears frames
  over each other; browsers start clear and dispose. The web paints Qt's background colour (see
  `webpBackground`) but follows the browser's disposal. Go's imports store only what changed
  between frames, so every imported animation shows this. It needs a decision: Go writing whole
  frames, or the web taking the frames apart and piling them as Qt does. On the fixture's frames,
  img2webp's `-kmax 1` writes every frame after the first whole (48 x 48, no blending) and marks
  the file as having alpha, so Qt has nothing to pile; `-kmax 0` writes the same file as today.
  Whole frames make larger files.
- `Morph.sample` gets its points from the browser's `getPointAtLength` where Qt asks
  `Path.pointAtPercent`, so letters on a curve and morph points can sit slightly differently.
- A mask under a blurred shadow is aligned with the unpadded silhouette and moves with the shadow;
  whether Qt stretches it over the padded rect is not verified (no template uses a mask).

## Tests

`node --import ./src/qmljs/hook.mjs --test src/render/core/*.test.ts` in `apps/card-studio`: the
arithmetic that needs no GPU, the scheduler and the clock, the loads a plane holds (with a fake
fetch, ImageDecoder and canvas), a card view's fit, and the defects found while porting and in
review. `npm test` does not run them until its glob takes `src/**/*.test.ts`.

`node scripts/parity.mjs --goldens` (after `npm run build`) draws `_kinds` and `_styles` at t 0 and
1.25, 315 x 440, on SwiftShader at device pixel ratio 1, and compares them with the PNGs in
`goldens/` (mean at most 0.1 levels, at most 0.1% of pixels off by more than 16); it exits 1 when
one differs. `--update` writes them again, after a change that is meant to show.

## Harness

`#/harness/plane/<template>/<plane>?t=&w=&h=` draws one plane at the canvas size. Options:
`capture=1` (PNG in `window.__harnessCapture`, base64), `drag=<frames>`, `share=<rounds>`,
`views=1` (results added to `window.__harnessInfo`). Templates starting with `_` are made here:
`_kinds`, `_styles`, `_drag`, and `_given` (a project.json the opening script sets in
`window.__harnessProject`, with `window.__harnessAssets` naming its pictures among the fixtures).
