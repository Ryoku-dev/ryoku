# Card rendering

Register `electron/ipc/card.mts` once with the other main handlers. Mounting card
views must not spawn new badge checks. Use one `onCardChanged` listener plus
`cardProfile()` per window, and call `afterWear()` once after a successful wear
or unwear. The profile can arrive before its badge. Pass the snapshot as
`CardState.profile` and invalidate the view when it changes.

- A pack takes the spec from badge status. Use `base: "design"` for the approved
  design and `base: "worn"` for the private pack.
- Use `cardsList()` before showing a received print, including after an import or
  an edition change. It refreshes the allowed picture names and revisions.
- Use `sceneOf(source)` to drive SceneView for designs and received scenes,
  not only `project.card.scene`. Give it the live scene's picking methods from
  `renderer.world()`.
- Every source but a design runs on the card's own clock while `playing` is
  true. `seconds` only sets a design's timeline and a capture's moment.
- The card uses 630 by 880 units. Use the same state for `planeBox`, `planeRect`
  and drawing. Capture time is in seconds. Captures keep the tilt uniforms while
  keeping the outer paper flat. Call `dispose()` when the view is released.
- Card passes receive `size` in card units and `rect` in target pixels from the
  top left. Composite over the existing premultiplied target.

## Still needed outside this folder

- Build: run `node src/render/card/build-rarity.mjs` in the `build` script
  after `tsc -p tsconfig.electron.json`. It writes `dist-electron/card-rarity.mjs`
  with the same Hub transform as Vite. Without it a packaged app's
  `cardProfile()` rejects, because the Node hook is not shipped.
- Tests: add `src/render/card/*.test.ts` (with the hook) to `npm test` and
  `src/render/card/card-ui.test.mjs` to `test:ui`, and run `test:ui` in CI.
  Add `docs/lithic/library/qml/Lithic/**` to the apps.yml path filter, since
  the card reads RyokuMark.qml and its type table follows LithicStyles.qml.
- Entrance: for a focused print, pass `entranceScale(sceneOf(source), ms)` as
  `CardState.entrance`, with `ms` counted from when it was shown and again from
  0 on Replay. Every other card keeps 1, as Binder tiles do in the Hub.
- Focus: a print source needs a focus or show-print flag. Without one a signed
  entry with a `printRev` always draws its print, and every print builds a live
  world where the Hub shows an unfocused card's poster.
- Room to turn: Qt draws a flipped or tilted card outside its box, and the near
  edge of a flip reaches 1.44 times the card's height. `render()` needs a margin
  in its contract, and the host an `out` about 200 card units taller above and
  below and 32 wider at each side, drawn without a clip.
- Motion scale: export `Lithic.motionScale` with the look and add it to the
  render context. The card scales its 390 ms flip by it and the host the 900 ms
  entrance.
- Colours: export `gold`, `lapis`, `stone1` and `stone4` with the look and add
  them to the roles in `context.ts`. Until then the card falls back to `amber`,
  `sel`, `ground` and `fg`.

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
