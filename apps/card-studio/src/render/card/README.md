# Card rendering

Register `electron/ipc/card.mts` once with the other main handlers. Mounting card
views must not spawn new badge checks. Use one `onCardChanged` listener plus
`cardProfile()` per window, and call `afterWear()` once after a successful wear
or unwear. The profile can arrive before its badge. Pass the snapshot as
`CardState.profile` and invalidate the view when it changes.

For packaging, run `node src/render/card/build-rarity.mjs` after compiling main
and include the resulting module in `dist-electron`. It uses the same Hub
transform as Vite. A build running from the source checkout can also use the
Node hook.

- A pack takes the spec from badge status. Use `base: "design"` for the approved
  design and `base: "worn"` for the private pack.
- Use `cardsList()` before showing a received print, including after an import or
  an edition change. It refreshes the allowed picture names and revisions.
- Use `sceneOf(source)` to drive SceneView for designs and received scenes.
  Give it the live scene's picking methods from `renderer.world()`.
- The card uses 630 by 880 units. Use the same state for `planeBox`, `planeRect`
  and drawing. Capture time is in seconds. Captures keep the tilt uniforms while
  keeping the outer paper flat. Call `dispose()` when the view is released.
- Card passes receive `size` in card units and `rect` in target pixels from the
  top left. Composite over the existing premultiplied target.

## Checks

Run from the app folder after building.

```sh
node --import ./src/qmljs/hook.mjs --test src/render/card/*.test.ts
node --test src/render/card/card-ui.test.mjs
```

The sandbox tests use an isolated copy of main and synthetic pictures in a
hidden Electron window. Recording passes check capture inputs even without
shaders. The card harness also uses synthetic data. Its route accepts a template
or `classic` with `t`, `tilt=x,y`, `back=1`, `pin=1`, `style` and `preset`.
