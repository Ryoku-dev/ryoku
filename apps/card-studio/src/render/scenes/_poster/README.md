# Scene fallbacks

When a world is unavailable or fails, the card can use
`scenes._poster.create(ctx, settings)` from the registry, or import
`createPoster` from `./index.ts`. Pass the original scene settings. The
result follows the same `SceneInstance` lifetime as a live world. Await
`ready` before drawing and create a new instance on a preset change.
Print and cards without a world bypass this helper.

Both stills for a world load through `studio://posters` so a night change
is immediate. Cloud draws the card's own points. Moonfang falls back to
its canvas renderer, which also covers shaders that do not link (its
`ready` rejects). Moon jelly has no poster and `create` throws, as QML
has no still for it. `SceneView.poster()` differs here: it names
`dragon.webp` and `tidepool.webp`, which do not exist, so try this helper
first. The app's startup gate hands off to QML when WebGL2 is missing,
so every scene and poster gets a renderer.

## Checks

Run these from the Card Studio folder. The second check needs the built
app and uses the sandbox's SwiftShader window.

```sh
node --import ./src/qmljs/hook.mjs --test src/render/scenes/dragon/rig.test.ts
npm run build
node --test src/render/scenes/_poster/scenes-ui.test.mjs
```

For a QML comparison use the scene directly with the same time and
settings. The Moonfang and Moon jelly templates have empty background
planes. Moonfang uses flat triangle normals because the Quick 3D repeater
drops the extra normal field on the vertex arrays. Moon jelly fades to
transparent with the previous colour to match Qt's premultiplied gradients.
