# Effects: the Hub's card shaders as WebGL2 passes

`src/render/fx/<id>/index.ts` default-exports a `PassModule` (`core/types.ts`) for each Qt shader a card
uses. `<id>/<id>.frag` is the Hub's `ryoku/hub/quickshell/shaders/<id>.frag` moved to GLSL ES 3.00 by
hand: the uniform block becomes plain uniforms of the same names, `texture()` becomes `tex()` and nothing
else changes but four `pow(x, 2.0)` of a possibly negative x, now `sq(x)` (GLSL leaves those undefined;
the drivers the Hub runs on square them). Each header names the Hub file, its sha256 and the desktop
commit it was ported from (`1f47947a0`). `fx.test.ts` fails when a Hub shader changes or a port's
uniforms drift: port the shader again and update the hash.

| id | Hub users | input sampler |
|---|---|---|
| `foil` | TradingCard.qml:467 (face), :578 (window); design/DesignEffects.qml:53 | none |
| `sweep` | TradingCard.qml:938 (Secret rare); DesignEffects.qml:64 | none |
| `diamond` | TradingCard.qml:418 (Secret rare border); DesignEffects.qml:80 | none |
| `design-atmosphere` | DesignEffects.qml:92 (hexgrid, circuit, scan, embers, aurora as `mode` 0 to 4) | none; `emission` in params |
| `design-art` | design/ArtLayers.qml:91 | none; `source0` to `source3`, `lettering` in params |
| `scene` | SceneLens.qml:30 | `source` |
| `sticker` | CardSticker.qml:97 | `source` (the 148 x 148 ink map, nearest) |
| `plate` | CardFigure.qml:200 (dithered hero); components/sheet/Plate.qml:64 | `src` |
| `rim` | Home.qml:560 (the figure in Home's plate view, not the card) | `source` |
| `light` | Home.qml:504 (behind that figure, not the card) | none |
| `scene-depth` | SceneOverlay.qml:53 (a received print's parallax sheet) | `source` |

## Params

A param reaches the uniform of its name, as the QML item's property does: a colour as any CSS colour
(premultiplied, as Qt premultiplies a `color` it hands a shader), `vector2d` and `vector4d` as arrays, a
`real` as a number, a sampler as a `THREE.Texture`. A missing uniform is zero, except the item's own size
bindings, which default from `rect`: `size` (foil, sweep, diamond, design-atmosphere, light), `srcSize`
(plate), `texel` (rim) and `aspect` (design-art). Drawing at a scale other than one, pass them yourself in
item units, as the QML binds them. `rect`, `opacity` and `blend` are the contract's reserved keys.

Textures must be premultiplied, bottom row first (as the app's render targets are) and `NoColorSpace`
(Qt converts nothing), with the filter of the QML item's `smooth`. The bindings that make the values
(DesignEffects, ArtLayers, SceneLens, CardSticker, SceneOverlay, Home) belong to whoever ports those
items. Tilt arrives as `shift` (foil, diamond, design-atmosphere, design-art), `motion.xy` (scene),
`camera.xy` (scene-depth) and inside the sticker's `sweep` (CardSticker:
`0.57 - 0.76 sin(2 pi phase) + 0.23 tilt.x - 0.16 tilt.y`). `sweep.frag` reads no tilt: its `pos` is
`Shimmer.at` (`@hub/components/about/Shimmer.js`).

## Harness

`#/harness/fx/<id>?<params>&w=&h=` draws a pass over dark squares. A value `a|b|c` makes a contact sheet,
one cell per choice side by side, each cell the pass's item. A fixture's name (`photo`, `figure`,
`paper`, `sheet`, `words`, `checker`; `fixtures.ts`, all made up) becomes that picture, and `input=<name>`
binds the input sampler (default `checker`). `t` is the clock: `time`, and for sweep `pos` as a looped
card has it. `target=1` draws into a render target first and lays it over the ground, as a card would
(on the GPU the same pixels as drawing on the canvas for every pass, within one level in 255 under
SwiftShader). A shader that fails to compile fails the route.

```
node scripts/shot.mjs '#/harness/fx/foil?w=945&h=440&shift=-1,-0.6|0,0|1,0.6&c1=%23d9a441' out.png --size 945x440
```

## Against Qt

`parity/parity.mjs` shoots each route of `parity/routes.txt` (17 sheets, every pass, three tilts for
foil, diamond, the scene's foil and the sticker) and draws the same cells with Qt from the Hub's `.qsb`
in a sandbox box's private weston (PySide6, `grabWindow`), then compares them cell by cell. Its pictures
hold QML renders: keep them outside the repo and the notes.

```
node --import ./src/qmljs/hook.mjs src/render/fx/parity/parity.mjs /var/tmp/card-studio-wt/wp9-parity/gpu --gpu
```

On this PC's GPU (both sides on the RTX 4060) foil, sweep, diamond and the sticker match to the bit;
the rest are within one level in 255, except where the shader quantizes a sampled value (the scene's
ascii, pixel and dither filters, the plate's dots): there a value on a step's edge lands either side,
in at most 0.26 % of a cell's pixels. Under SwiftShader the hashes built on `sin()` of
large numbers give other facets and sparks (diamond, embers, light's motes), and steps that land on a
pixel boundary (the scene's filters at half size, the plate at `dotScale` 1.5) fall either way, as they
would on another GPU.

The quad is Qt's own (QQuickGridMesh: two triangles split from top left to bottom right); with three's
plane, split the other way, 9.5 % of the plate's pixels at `dotScale` 1.5 came out different.
