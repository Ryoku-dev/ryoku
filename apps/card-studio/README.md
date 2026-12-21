# Card Studio

Card Studio designs the system card: an Electron window with a React renderer. Go
(`ryoku-hub studio ...`) owns every lasting change and every share, so the app is a client of
`ryoku-hub`, never a second writer. The plan is
`notes/card-studio-electron/design.md` in the owner's ryoku-dev tree.

## Build, run, test, shoot

Node 24 or newer, npm and Go. From `apps/card-studio`:

```sh
npm ci
node node_modules/electron/install.js   # only when npm skipped install scripts (an allow-scripts list)
npm run check      # tsc for the renderer and for electron/
npm test           # node --test: units, no display (run it isolated, R1 below)
npm run build      # dist-electron/ (main, preload), dist/ (renderer), dist-native/lithic-desktop-json
npm start          # the app, a real window
npm run test:ui    # after a build: the real main process, headless, against the real ryoku-hub
node scripts/shot.mjs '#/harness/scene/_demo?t=1' out.png [--size 630x880] [--swiftshader]
```

`shot.mjs` loads a route of the built app in a hidden window (`show: false`), waits for
`window.__harnessReady` with nothing `aria-busy` or animating, captures the page and exits non-zero on
`window.__harnessError` or after 30 s. `'#/'` shoots the shell. `--swiftshader` draws WebGL on the
CPU on Chromium's headless platform, so it needs no display. It never joins the shell bus.

**Isolation (design.md R1).** Every Electron or `ryoku-hub` run, in a test, a journey, a shot or by hand,
goes through `scripts/sandbox.mjs`: a private `XDG_RUNTIME_DIR` with no `ryoku-shell.sock` (a test window
on the owner's bus would take their `studio open` clicks), a fresh Electron `--user-data-dir`, temporary
`HOME` and XDG roots, the worktree's own `ryoku-hub` first on PATH, and mapped windows only inside its
private headless weston. Until the sandbox is in a branch, run `shot.mjs` only with `--swiftshader`, a
private `XDG_RUNTIME_DIR` and temporary XDG roots (set `RYOKU_SHELL_DIR` to the tree's `ryoku/shell` so
studio:// finds the Hub's templates), and `npm test` with no `ryoku-hub` reachable. Nothing runs on the
owner's session, hidden windows included.

**QML references.** `notes/card-studio-electron/qmlref.sh <template|project.json> <plane|card> <seconds>
<out.png>` in the owner's ryoku-dev tree renders through the Hub's QML (`ryoku-hub studio render`) in a
private headless weston with temporary HOME and XDG roots. A plane name renders that plane alone; `card`
is the whole card through CardShare, a signed share. A layerless scene template renders an empty
background plane, so compare scenes as whole cards. QML references and any picture of a classic face
carry this machine's identity (user name, hardware, serial): keep them local, never commit or upload
them. Goldens in this repo are SwiftShader renders of synthetic fixtures at device pixel ratio 1.

The UI font is Lithic's: Geologica for text and Martian Mono for code (`public/fonts`, the same files
as `docs/lithic/library/go/fonts`, checked by `test/fonts.test.ts`).

### Runtime and sandbox (WP0b-B)

The integrator fills this from WP0b-B's report: `scripts/sandbox.mjs`, its flags and its test.

## Main process (`electron/`)

| File | Does |
|---|---|
| `main.mts` | app id `ryoku-card-studio`, one instance, one window, quit handshake, `--job <json>` mode |
| `window.mts` | the window: sandboxed, no navigation, no popups; `trustedFrame()` |
| `protocol.mts`, `paths.mts` | `studio://` (below) and the XDG folders |
| `hub.mts` | the one `ryoku-hub` runner |
| `bus.mts` | the ryoku-shell bus client serving target `studio`, fn `open` |
| `theme.mts` | runs `dist-native/lithic-desktop-json`, watches the desktop's look files |
| `watch.mts` | watches the open design's `project.json` |
| `target.mts` | `--section`, `--project`, the bus argument and the 13 section names |
| `ipc/context.mts` | what an area gets: `handle`, `send`, `window`, and `check` validators |
| `ipc/index.mts` | the list of areas; `ipc/<area>.mts` each export `register(ctx)` |

**Launch.** `ryoku-card-studio --section <name> [--project <12 hex>]`; `<name>` may also be
`section/<12 hex>`. A second launch hands its target to the running window. The ryoku-shell bus
(`$XDG_RUNTIME_DIR/ryoku-shell.sock`) delivers `ryoku-shell studio open <section[/id]>` the same way.
Names: `create current assistant import design resources picture adjust words layout badge submit
share`; anything else is `design`, `""` keeps the current section.

**Runner.** `studio(verb, args, {stdin, timeout, signal})` runs `ryoku-hub studio <verb> ...args`
(`run(argv, ...)` for other commands). It resolves with the parsed JSON (text for `help` and `guide`)
and rejects with `HubError {kind, message, data}`: kind `error` (exit 1 with `{"error"}`, data is the
answer), `conflict` (a save whose base changed, `data.md5` is the disk's), `refusal` (exit 0 with
`ok:false` or `canSubmit:false`, data is the report), `timeout`, `missing`, `canceled`, `output`, or
`input` (stdin over 256 KiB, 4 MiB for `paste`). Timeouts: 20 s, 120 s for `import`,
`export-project`, `import-project` and `cloud`, 300 s for `bake` and `pack`, 310 s for `depth`, 6 min
for `render`. Writes to one project run one at a time.

**studio://** (GET only, `nosniff`, a MIME allowlist, real paths must stay inside their root):

| URL | File |
|---|---|
| `studio://app/<path>` | the built renderer (`dist/`); html js css json svg png webp ttf woff2 |
| `studio://project/<12hex>/asset/<16hex>.(png\|webp\|svg)` | a project's picture |
| `studio://project/<12hex>/thumb.png` | a project's thumbnail |
| `studio://library/manifest.json`, `studio://library/<set>/<name>.svg` | the Hub's library |
| `studio://templates/<id>.(json\|png)` | the Hub's templates |
| `studio://posters/<preset>[-night].webp` | scene posters (`components/about/scenes`) |

The Hub's folders are found as Go's `studioAppDir` finds them. Every host but `app` answers with
`access-control-allow-origin: studio://app` (fetch and WebGL textures work) and a sandbox CSP.

## IPC

The preload exposes only `window.studio = { invoke(channel, payload), on(channel, cb) }`; `on` returns
the function that stops listening. Channels match `^studio:[a-z]+:[a-z0-9-]+$` and are named
`studio:<area>:<name>`. Main answers every `invoke` with `{ok: true, value}` or
`{ok: false, error: {kind, message, data?}}` and only from the app's own top frame. In the renderer,
`call<T>(channel, payload)` in `src/shared/bridge.ts` unwraps it (rejecting with
`StudioError {kind, data}`) and `listen(channel, cb)` subscribes. Typed calls live in
`src/shared/api/<area>.ts`, owned by the area. An area registers in `electron/ipc/<area>.mts`:

```ts
export function register(ctx: Context): void {
  ctx.handle("studio:editor:thing", payload => {
    const { id } = check.object(payload);
    return studio("get", [check.id(id)]);
  });
}
```

Validate every field with `check` (`object`, `id`, `md5`, `text`, `oneOf`) or throw `Refused`.

| Channel | Payload | Answer |
|---|---|---|
| `studio:core:projects` | | `[{id, name, updated, thumb: boolean}]` |
| `studio:core:create` | `{name?, template?, fromWorn?}` | `{id}` |
| `studio:core:load` | `{id}` | `{project, md5}`; md5 of project.json, read before the load; starts watching it |
| `studio:core:save` | `{id, project, base?}` | `{md5, ok}`; `--base` when given (an older ryoku-hub saves without it) |
| `studio:core:rename` / `duplicate` / `delete` | `{id, name?}` | the hub's answer |
| `studio:core:schema` | | `ryoku-hub studio schema` |
| `studio:core:guide` | `{topic?}` | text |
| `studio:core:info` | | `{version, electron, chrome}` |
| `studio:core:read-text` / `write-text` | `{text}` | clipboard text |
| `studio:core:read-png` / `write-png` | `{png: Uint8Array}` | clipboard picture as PNG bytes, or null |
| `studio:core:open-file` / `save-file` | `{kind, name?}` | a path or null; kinds `picture qml project cloud png gif card` |
| `studio:core:open-external` | `{url}` | https links the studio offers only |
| `studio:core:open-classic` | `{section}` | `ryoku-shell studio open picture\|adjust\|words\|layout\|badge` |
| `studio:theme:get` | | the look or null |
| `studio:app:ready` | | the first target `{section, project}` (call once, when listening) |
| `studio:app:quit-ready` | `{quit}` | after `studio:app:quit`: true quits, false keeps the window |

Main sends `studio:app:open {section, project}`, `studio:app:quit`, `studio:theme:changed` (a look or
null) and `studio:project:changed {id, md5}`.

`card-studio --job <json>` starts no window or bus: main calls `runJob(ctx, job)` from
`electron/ipc/bake.mts` and prints its answer as one JSON line (exit 0), or `{"error"}` (exit 1).

## Renderer (`src/`)

- **Look.** `src/shell/look.ts` puts the exporter's variables on `:root` with `data-ryoku-look`,
  `data-ryoku-reduced-motion` and `.dark`. `useLook()` gives code that draws the look
  `{design, dark, reduceMotion, variables}`. Colour roles and corners come from those variables only.
- **Sections.** `src/sections/<name>/index.tsx` default-exports
  `{id, aliases, title, icon, order, Component} satisfies Section`, found by `import.meta.glob`. Order
  below 0 keeps a section off the rail. `navigate(name)` from `src/shell/router.ts` switches;
  `toast(message, {error})` and `ask({title, body, actions})` come from `src/shell`.
- **Primitives.** `src/ui` holds Ryoni's primitives (T3 Code, MIT). Add new ones as new files there.
- **Project types.** `src/shared/project.ts` (from studio.go and studioscene.go). `src/shared/limits.ts`
  holds the schema the app was built for; the shell warns when the installed ryoku-hub differs.
- **Hub JS (design.md R3).** The Hub's QML JavaScript is imported from this tree, never copied or
  ported: `import * as Studio from "@hub/studio/editor/Studio.js"`. A Vite plugin and a Node loader hook
  resolve `@hub/<path>` to `ryoku/hub/quickshell/<path>` and wrap the file (`.pragma` stripped, `.import`
  turned into imports, top-level names exported, `Qt.vector3d` and `Qt.vector4d` shimmed); the types are
  in `src/qmljs/*.d.ts`. Never edit a Hub file for the app's sake. A port of a QML file names the desktop
  commit it was ported from in its header, after a diff against origin/unstable-dev.

### Hub JS bridge (WP0b-D)

The integrator fills this from WP0b-D's report: the import paths, `src/qmljs/`, `src/shared/studio/`.

## Contracts

The areas meet only through these; ask the integrator in your report to change one.

| File | Holds | Built by |
|---|---|---|
| `src/render/core/types.ts` | `RenderContext`; `SceneState`, `SceneInstance`, `SceneModule`; `PassModule`; `PlaneRenderer`; `CardState`, `CardRenderer`, `CardModule`; `CardCanvasProps` | the integrator |
| `src/shared/store.ts` | `ProjectStore`, `StoreConflict`, `FakeProjectStore`, `createFakeStore(project, id)` | WP6 (the real store) |
| `src/render/scenes/view.ts` | `createSceneView(inputs)`: SceneView, whose `state()` is a `SceneState` | WP0b-C |
| `src/shared/api/card.ts` | `CardProfile` and the card's typed calls | WP3 |

**Rendering.** `createRenderContext()` (`src/render/core/context.ts`) makes the window's one WebGL2
renderer on its first call and returns the same context after. Its pixel ratio is 1, so every size is in
device pixels, and `autoClear` is off: clear what you draw into, and a pass draws over what its target
holds. Textures are premultiplied; `blit(renderer, texture, out)` draws one over `out` (the canvas when
null). `ctx.invalidate()` asks for one frame and `onFrame(draw)` runs `draw` on it, so nothing draws at
rest: a view asks for the next frame only while it plays or its scene view animates
(`view.needsFrames()`), and async loads call `invalidate()` when they land. `ctx.style`, `dark`,
`reducedMotion` and `colors` (the Lithic roles `fg fg2 fg3 sel onSel jade jasper amber ground vein edge
scrim`, as CSS colours) follow the look through `applyLook`; `assetUrl`, `libraryUrl` and `appUrl` name
studio:// URLs as `electron/paths.mts` routes them. `src/render/scenes/<preset>/index.ts`
default-exports a `SceneModule` and `src/render/fx/<id>/index.ts` a `PassModule`; the registries find
them by folder. `_demo` is a gradient scene that proves the path; no card can pick it.

**Stubs** the owning packages replace: `core/context.ts`, `core/planes.ts` (every plane null, `ready()`
true) and `core/canvas.tsx` (WP2); `card/index.ts` (WP3): the plate in the palette's colour and, when
the card shows a world (`worldShown(project)`: a sticker, a preset other than print, no face of its
own), the preset's scene drawn at the host's `SceneState`; plane boxes are the whole card for background
and frame, `{35, 112, 560, 390}` for art planes and `{502, 78, 104, 104}` for the emblem. `CardCanvas`
fits the card (or the focus plane's box) or follows `view`, copies the shared renderer's picture onto its
own canvas, sends the pointer to its SceneView and the tilt to the card when `interactive`, and runs no
frame at rest. Its `className` sizes it.

**Store.** Every area codes against `ProjectStore` (design.md R6, R19 to R23); the flows (WP7) and the
AI chat panel (WP8) test against `createFakeStore(project, id)` until WP6 builds the real one on Go. The
fake keeps a disk of designs by id and follows the contract's rules:

- `change(key, edit)` is one undo step; changes with one key within 1000 ms coalesce. Undo keeps 200
  steps and autosave runs 800 ms after the last change.
- `begin(key)` and `commit()`: changes between them show at once and form one undo step; autosave and
  `flush()` wait for the commit.
- Saves compare and swap on the disk's md5, like `studio save --base`. `flush()` resolves once the disk
  holds the revision it was called at; edits made during a save stay dirty. It rejects with the reason
  while a conflict is open, the design is gone or its save fails; every action that reads the disk awaits
  it (R22).
- `outside(project)` is another writer. While clean, its bytes are adopted as one undo step; while dirty
  they raise one conflict that follows the newest write and stops autosave. One landing during a save
  waits for that save's answer, and the store's own bytes coming back are nothing new (R20).
  `outside(null)` is "gone", clean or not (R21). `onOutside` hears both.
- `resolve("theirs")` reloads theirs as one undo step (gone: closes the design); `"mine"` saves over
  theirs; `"copy"` saves the draft as a new design and opens it, gone or not.
- `setPreview(candidate)` shows an AI proposal; any change, gesture, outside edit or `open()` drops it,
  and `applyPreview()` makes it one undo step, or returns false once it was dropped.
- `failNextSave("error" | "conflict")` refuses the next save; `saves()` lists what reached the disk.

`src/store/` is WP0's first store, which WP6 replaces. Its conflict handling merges outside edits field
by field (`src/store/merge.ts`); design.md R20 supersedes that: nothing is merged.

### SceneView (WP0b-C)

The integrator fills this from WP0b-C's report: `createSceneView`'s inputs, the pointer and keys, and
who feeds it the scene instance's `hitGround` and `branchAt`.

## Harness

`#/harness/<kind>/<name>?w=&h=&...` draws one piece through the window's renderer, whose canvas it
shows at `w` x `h` (630 x 880) and device pixel ratio 1, then sets `window.__harnessReady`, or
`__harnessError`, and `__harnessInfo` (`{webgl2, renderer}`). Each kind is a function the owning area
exports, so nobody edits `src/dev/harness.tsx`:

| Route | Function | Owner |
|---|---|---|
| `#/harness/card/<template>?t=&back=1&tilt=x,y&preset=` | `harnessCard`, `src/render/card/harness.ts` | WP3 |
| `#/harness/plane/<template>/<plane>?t=` | `harnessPlane`, `src/render/core/harness.ts` | WP2 |
| `#/harness/fx/<id>?<params>` | `harnessFx`, `src/render/fx/harness.ts` | WP9 |
| `#/harness/scene/<preset>?t=&yaw=&pitch=&zoom=&night=1&wind=&amount=&tap=x,y` | `harnessScene`, `src/render/scenes/harness.ts` | the scene packages |

`card` loads `studio://templates/<template>.json` (`loadTemplate` fills what Go's zero values give a
template) and draws it with no profile at `t` seconds; `preset` swaps its scene, such as `_demo` before
a preset is ported. `plane` draws one plane of a template alone. `fx` draws the pass over a grey checker
with every query value but `w` and `h` as its params: numbers, `a,b,...` as number lists (vector2d,
`rect`), anything else as text (colours); `_demo` is a premultiplied invert that shows `rect`, `opacity`
and `blend`. `scene` draws the preset at the state SceneView gives those settings, `t` being the scene
clock (0 to 6) and `tap` a point in 0..1 of the view with its ripple at full. `settle(draw, ready)` in
`src/render/core/harness.ts` draws until every load has landed.

## Who owns what

Each package works in its own worktree (`/var/tmp/card-studio-wt/<wp>`, branch `cs/<wp>`), edits only
the paths it owns and asks for anything else in its report. Shared files belong to the integrator:
package.json and its lock, `electron/main.mts`, `electron/preload.cts`, `electron/ipc/index.mts`,
`src/render/core/types.ts`, `src/shared/**` (except files a brief names), `src/dev/harness.tsx` and this
README. Notes about an area go in a `README.md` inside its own folder. The briefs are
`notes/card-studio-electron/wave1.md` in the owner's ryoku-dev tree.

| WP | Owns |
|---|---|
| 0b-A Contracts | `src/render/core/types.ts`, `src/shared/store.ts`, `src/shared/api/card.ts`, the stubs in `src/render/core/` and `src/render/card/`, the harness routes, this README |
| 0b-B Runtime | `scripts/sandbox.mjs` and the run-time fixes its brief names |
| 0b-C SceneView | `src/render/scenes/view.ts`, `test/scene-view*` |
| 0b-D Hub JS bridge | `vite.config.ts`, the package.json scripts, `src/qmljs/**`, `src/shared/studio/**`, `test/qmljs*`, `test/pose*` |
| 2 Renderer core | `src/render/core/**` except `types.ts`, `scripts/parity.mjs` |
| 3 Card | `src/render/card/**`, `src/shared/api/card.ts`, `electron/ipc/card.mts` |
| 9 Effects | `src/render/fx/**` |
| 4 Scenes A | `src/render/scenes/{dragon,tidepool,_poster}/**` |
| 5 World rig | `src/render/scenes/{_world,mesh}/**` |
| 5a Presets | `src/render/scenes/{pond,city,aurora}/**` |
| 5b Presets | `src/render/scenes/{garden,cosmos,cloud}/**` |
| 6 Editor | `src/editor/**`, `src/sections/{design,resources}/**`, `electron/ipc/editor.mts`, `src/store/**` |
| 7 Flows | `src/sections/{create,current,import,share,submit}/**`, `electron/ipc/flows.mts`, `src/shared/api/flows.ts` |
| 8 AI chat panel | `src/assistant/**`, `electron/ipc/assistant.mts` |

Integration merges WP0b, WP2, WP9, WP3, WP4, WP6, the WP5 rig with its presets, WP7, WP8, then the rest,
each followed by check, test, build, the parity script and private-weston shots (design.md R18).
