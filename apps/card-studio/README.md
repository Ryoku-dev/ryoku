# Card Studio

Card Studio designs the system card: an Electron window with a React renderer. Go
(`ryoku-hub studio ...`) owns every lasting change and every share, so the app is a client of
`ryoku-hub`, never a second writer. The isolation rules below (R1) and the QML fallback (R5) are the rules
the rest follows (an R number in a comment or README labels one of the design rules).

## Build, run, test, shoot

Node 24 or newer, npm and Go. From `apps/card-studio`:

```sh
npm ci
node node_modules/electron/install.js   # only when npm skipped install scripts (an allow-scripts list)
npm run check      # tsc for the renderer and for electron/
npm test           # node --test: units; worldref.test.ts draws World.qml in boxed westons (R1 below)
npm run build      # dist-electron/ (main, preload), dist/ (renderer), dist-native/lithic-desktop-json
npm start          # the app, a real window
npm run test:ui    # after a build: the real main process, headless, against the real ryoku-hub (a Ryoku desktop only: see below)
node scripts/shot.mjs '#/harness/scene/_demo?t=1' out.png [--size 630x880] [--gpu]
```

`shot.mjs` runs inside the sandbox (below): it loads a route of the built app in a hidden window with
background throttling off, waits for `window.__harnessReady` with nothing `aria-busy` or animating,
captures the page (`stayHidden`) and exits non-zero on `window.__harnessError` or after 30 s. `'#/'`
shoots the shell. By default WebGL runs on SwiftShader on Chromium's headless platform (no display);
`--gpu` uses the real GPU in the sandbox's private headless weston and fails loudly on a software
renderer. It prints `{out, size, webgl, renderer, info}` and never joins the shell bus.

**Shared machines.** The built `ryoku-hub`, the run slots and the parity output live in
`$XDG_CACHE_HOME/ryoku-card-studio-dev` (default `~/.cache`), made 0700 and refused if another user owns it.
A run waits for a free display only when `CARD_STUDIO_GATE` names an absolute path to a program that
exits 0 when it may go, such as the gate script a shared machine keeps for its agents. Unset, nothing waits.

**Journeys.** `npm run test:ui` needs weston, Quickshell (`qs`) and the installed Hub QML and Lithic, so it
runs on a Ryoku desktop and not in CI, which runs `check`, `test`, `build` and the launch and deployment tests.

**Isolation (R1).** Every Electron or `ryoku-hub` run, in a test, a journey, a shot or by hand,
goes through `scripts/sandbox.mjs`: a private `XDG_RUNTIME_DIR` with no `ryoku-shell.sock` (a test window
on the owner's bus would take their `studio open` clicks), a fresh Electron `--user-data-dir`, temporary
`HOME` and XDG roots, the worktree's own `ryoku-hub` first on PATH, and mapped windows only inside its
private headless weston. Nothing runs on the owner's session, hidden windows included.

**QML references.** `ryoku-hub studio render` draws a template or project through the Hub's QML, in a
private headless weston, with only PATH, LANG and the QML import path from the caller, temporary HOME and
XDG roots and a private runtime dir. A plane name renders that plane alone; `card` is the whole card
through CardShare, a signed share.
A layerless scene template renders an empty background plane, so compare scenes as whole cards. QML
references and any picture of a classic face carry this machine's identity (user name, hardware, serial):
keep them local, never commit or upload them. Goldens in this repo are SwiftShader renders of synthetic
fixtures at device pixel ratio 1.

The UI font is Lithic's: Geologica for text and Martian Mono for code (`public/fonts`, the same files
as `docs/lithic/library/go/fonts`, checked by `test/fonts.test.ts`).

**Words.** Every string a person reads goes through `tr("English")` from `src/shared/i18n.ts`: the English
is the key of Ryoku's one catalogue (`docs/i18n.md`), `%1`..`%9` take arguments, a sentence is never built
from pieces, and brand kana (力) are never wrapped. The shell redraws on a language change (`useWords`) and
sets `dir` from `wordsDir()`, and Base UI's DirectionProvider too. Main finds the catalogue and the language
as I18n.qml does (`electron/i18n.mts`, whose own `tr` names main's texts) and follows shell.json live. A
section's title is `get title() { return tr("Create"); }`: `sync.py extract` finds only literal calls.

### Runtime and sandbox (WP0b-B)

- **Sandbox:** `node scripts/sandbox.mjs [--gpu] -- <command...>`, or in code
  `const box = await sandbox({gpu}); box.spawn(cmd, args, opts)` / `await box.run(cmd, args, {input})`, then
  `await box.close()`. The child environment is an allowlist (PATH, LANG, LC_*, TERM, TZ) plus temp HOME,
  XDG roots and TMPDIR, a private 0700 `XDG_RUNTIME_DIR` with no `ryoku-shell.sock`, `quickshell/hub`
  linked read-only, `QML_IMPORT_PATH`/`QML2_IMPORT_PATH` and `RYOKU_STUDIO_SURFACE=window` (so `studio
  render` works in the private weston). The worktree's `ryoku-hub` comes first on PATH, built once into
  `$XDG_CACHE_HOME/ryoku-card-studio-dev/.hub-cache/<tree id of ryoku/hub/backend>/` (mode 0700, owner checked) (uncommitted Go included). A command
  named `electron` gets the mode switches and `--user-data-dir=<box>/electron`. Every child leads its own
  process group; `close()`, exit, Ctrl-C, SIGTERM and SIGHUP kill the group and delete the box. At most 4
  boxes run at once (flock on `.slots/0..3`). `test/sandbox.test.ts` fails when a script or test imports
  `node:child_process` or loads `electron/hub.mts` without a fake `ryoku-hub` first on PATH.
- **Start-up order:** window, then ready-to-show plus the preload's `studio:app:webgl {webgl2}` report, then
  `hasWebGL2`, then `show()`, then the shell bus. No WebGL2, or nothing within 20 s, exits 78 before the bus
  is joined; the launcher (`bin/ryoku-card-studio`) then opens the QML Studio (R5). `--user-data-dir`
  replaces `$XDG_STATE_HOME/ryoku/card-studio`.
- **ryoku-hub runner** (`electron/hub.mts`): each child leads its own process group; a timeout or cancel sends
  SIGTERM to the group, then SIGKILL after 2 s. Timeouts: render 390 s, pack 690 s, bake and depth 315 s,
  paste 40 s, import and import-project 195 s, the rest 20 s. `run(argv, ...)` refuses the removed upload, sync, review and owner commands (`refused()`; `account` allows only `status`). `run(argv,
  {output})` counts a written file with empty stdout as success.
- **Watcher** (`electron/watch.mts`): `watchProject(dir, base, cb)` sends `{md5, bytes}` from one read, or
  `{gone: true}` once; reads are serialized and debounced at 100 ms.
- **Writes:** Electron writes nothing under `$XDG_DATA_HOME/ryoku/card-studio`: only Chromium state in
  userData and the paste files (0600, under `$XDG_RUNTIME_DIR/card-studio-paste-*`, deleted at quit).
- **Look:** `src/styles/ryoku-native.css` is Ryoni's file byte for byte (Ryoni d37fa5e); update it only by
  copying again.

## Main process (`electron/`)

| File | Does |
|---|---|
| `main.mts` | app id `ryoku-card-studio`, one instance, one window, the WebGL2 gate (exit 78), quit handshake |
| `window.mts` | the window: sandboxed, no navigation, no popups; `trustedFrame()` |
| `protocol.mts`, `paths.mts` | `studio://` (below) and the XDG folders |
| `hub.mts` | the one `ryoku-hub` runner |
| `bus.mts` | the ryoku-shell bus client serving target `studio`, fn `open` |
| `theme.mts` | runs `dist-native/lithic-desktop-json`, watches the desktop's look files |
| `watch.mts` | watches the open design's `project.json` |
| `target.mts` | `--section`, `--project`, the bus argument and the 13 section names |
| `ipc/context.mts` | what an area gets: `handle`, `send`, `window`, and `check` validators |
| `ipc/index.mts` | the list of areas; `ipc/<area>.mts` each export `register(ctx)` |

**Launch.** `ryoku-card-studio --section <name> [--project <12 hex>] [files]`; `<name>` may also be
`section/<12 hex>`. Files are absolute paths of `.ryocard`, `.ryokucard` or `.ryokuproject`, up to eight,
and arrive like a drop (`ipc/files.mts`). A second launch hands its target to the running window. The ryoku-shell bus
(`$XDG_RUNTIME_DIR/ryoku-shell.sock`) delivers `ryoku-shell studio open <section[/id]>` the same way.
Names: `create current assistant binder import design resources picture adjust words layout badge
share`; anything else is `design`, `""` keeps the current section.

**Runner.** `studio(verb, args, {stdin, timeout, signal})` runs `ryoku-hub studio <verb> ...args`
(`run(argv, ...)` for other commands). It resolves with the parsed JSON (text for `help` and `guide`)
and rejects with `HubError {kind, message, data}`: kind `error` (exit 1 with `{"error"}`, data is the
answer), `conflict` (a save whose base changed, `data.md5` is the disk's), `refusal` (exit 0 with
`ok:false` or `canPack:false`, data is the report), `timeout`, `missing`, `canceled`, `output`, or
`input` (stdin over 256 KiB, 4 MiB for `paste`). Timeouts sit above Go's own deadlines (R4): render
390 s, pack 690 s, bake and depth 315 s, import and import-project 195 s, paste 40 s, the rest 20 s; a
timeout or cancel stops the whole process group. Writes to one project run one at a time.

**studio://** (GET only, `nosniff`, a MIME allowlist, real paths must stay inside their root):

| URL | File |
|---|---|
| `studio://app/<path>` | the built renderer (`dist/`); html js css json svg png webp ttf woff2 |
| `studio://project/<12hex>/asset/<16hex>.(png\|webp\|svg)` | a project's picture; with a 16hex id, one of the design a friend's card carries |
| `studio://share/<token>.(png\|gif)` | the picture the Share dialog is about to send |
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
| `studio:core:load` | `{id}` | `{project, md5}` from one read of project.json (validated by `studio validate`); starts watching it |
| `studio:core:save` | `{id, project, base}` | `{md5, ok}`; always `studio save --base` (R19) |
| `studio:core:rename` / `duplicate` / `delete` | `{id, name?}` | the hub's answer |
| `studio:core:schema` | | `ryoku-hub studio schema` |
| `studio:core:guide` | `{topic?}` | text |
| `studio:core:info` | | `{version, electron, chrome}` |
| `studio:core:read-text` / `write-text` | `{text}` | clipboard text |
| `studio:core:capabilities` | | `{capabilities, readOnly}`; readOnly is the reason, in the language in force when asked, unless save-base, save-copy, import-file-only, render-base, render-copy and pack-lease are all listed (R23) |
| `studio:core:open-file` / `save-file` | `{kind, name?}` | a path or null; kinds `picture qml project cloud png gif card song video` (`electron/files.mts`; songs start in Music, videos in Videos) |
| `studio:core:open-external` | `{url}` | https links the studio offers only |
| `studio:theme:get` | | the look or null |
| `studio:words:get` | | `{lang, dir, words}`: the language in force, its direction and its words |
| `studio:app:ready` | | the first target `{section, project}` (call once, when listening) |
| `studio:app:quit-ready` | `{quit}` | after `studio:app:quit`: true quits, false keeps the window |
| `studio:assistant:rpc` | `{op, refresh?}` | Ryoni's answer to `harnesses`, `providers` or `omp-model-picker` (main rebuilds the request), or null when `ryoku-ryoni-engine` is missing or fails |
| `studio:assistant:send` | `{turn, request}` | nothing, once `ryoku-ryoni-engine oni-helper` started; one reply at a time, its lines come as events |
| `studio:assistant:stop` | | ends the running reply and what its engine started |
| `studio:assistant:validate` | `{id, project}` | the candidate through `ryoku-hub studio validate` on stdin; nothing is written |

Main sends `studio:app:open {section, project}`, `studio:app:quit`, `studio:theme:changed` (a look or
null), `studio:words:changed {lang, dir, words}` after a language or catalogue change and
`studio:project:changed` (`core.ProjectChanged`): `{id, md5, project}`, `{id, md5, project: null,
error}` when the bytes do not validate, or `{id, md5: null, gone: true}` (R20, R21). For the AI chat panel
it sends `studio:assistant:line {turn, line}` for every whole line of a reply, then
`studio:assistant:exit {turn, code, timedOut}` (0 is the only clean exit); events keep their order, so
every line arrives before the exit.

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
- **Hub JS (R3).** The Hub's QML JavaScript is imported from this tree, never copied or
  ported: `import * as Studio from "@hub/studio/editor/Studio.js"`. A Vite plugin and a Node loader hook
  resolve `@hub/<path>` to `ryoku/hub/quickshell/<path>` and wrap the file (`.pragma` stripped, `.import`
  turned into imports, top-level names exported, `Qt.vector3d` and `Qt.vector4d` shimmed); the types are
  in `src/qmljs/*.d.ts`. Never edit a Hub file for the app's sake. A port of a QML file names the desktop
  commit it was ported from in its header, after a diff against origin/unstable-dev.

### Hub JS bridge (WP0b-D)

`@hub/<path>` is `ryoku/hub/quickshell/<path>`, run from the tree (never copied or edited) through the Vite
plugin `ryoku-hub-js` and, for `node --test`, the hook `src/qmljs/hook.mjs` (tests load it with `--import`).
The transform blanks `.pragma library`, turns `.import "X.js" as Y` into an import, shims `Qt.vector3d` and
`vector4d`, exports every top-level name and keeps line numbers; it refuses anything else loudly. Types are
in `src/qmljs/<path>.d.ts`. The modules: `@hub/studio/editor/{Studio,Motion,Arrange,Lettering,Morph,Pen}.js`,
`@hub/studio/panels/{Palettes,PlaneNames,AssistantTools,GuideContent,Resources}.js`,
`@hub/components/about/{PinLayout,Shimmer}.js`, `@hub/registry/rarity.js` and
`@hub/components/about/scenes/{Diorama,Pond,City,Garden,Cosmos,Dragon,DragonMesh,DragonBody,DragonIsland,DragonSoft,Tidepool}.js`.
`src/shared/studio/index.ts` is the barrel (the QML aliases, plus `layerPose`, LayerItem's pose); code that
`node --test` loads imports it by relative path. `electron/` cannot import `@hub/` (tsc builds it without
the plugin). Vite's cache is `.vite/`, gitignored.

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
scrim gold lapis stone1 stone4`, as CSS colours) follow the look through `applyLook`; `assetUrl`,
`libraryUrl` and `appUrl` name studio:// URLs as `electron/paths.mts` routes them.
`src/render/scenes/<preset>/index.ts` default-exports a `SceneModule` and `src/render/fx/<id>/index.ts`
a `PassModule`; the registries find them by folder. `_demo` is a gradient scene that proves the path;
no card can pick it.

**Stubs** the owning packages replace: `core/context.ts`, `core/planes.ts` (every plane null, `ready()`
true) and `core/canvas.tsx` (WP2); `card/index.ts` (WP3): the plate in the palette's colour and, when
the card shows a world (`worldShown(project)`: a sticker, a preset other than print, no face of its
own), the preset's scene drawn at the host's `SceneState`; plane boxes are the whole card for background
and frame, `{35, 112, 560, 390}` for art planes and `{502, 78, 104, 104}` for the emblem. `CardCanvas`
fits the card (or the focus plane's box) or follows `view`, copies the shared renderer's picture onto its
own canvas, sends the pointer to its SceneView and the tilt to the card when `interactive`, and runs no
frame at rest. Its `className` sizes it.

**Store.** Every area codes against `ProjectStore` (R6, R19 to R23); the flows (WP7) and the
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
by field (`src/store/merge.ts`); R20 supersedes that: nothing is merged.

### SceneView (WP0b-C)

`src/render/scenes/view.ts` ports `scenes/SceneView.qml`, one per shown world:
`createSceneView({settings, playing, interactive, time, reducedMotion, width, height, webgl2, failed, scene})`,
then `update(changes)` on any change. A new preset resets pan, lift and pinch and stops the reveal and
ripple; reduced motion stops them. Each frame: `advance(dtSeconds)`, then `instance.render(view.state())`.
`needsFrames()` is true only while its own clock, the reveal or the ripple moves. `time` is the scene clock
in 0..6 from the host (TradingCard's `sceneClock`), or -1 for the view's own. Pointer positions are in the
units of `width` and `height`, card units (630 x 880) on every host: `press`, `move`, `release`, `cancel`,
`wheel(angleDeltaY)` in Qt units (120 a notch; false lets the page scroll, as for the dragon),
`doubleClick()`, `cursor()` for CSS, and `key(event.key)` after the card's own refusal (back shown or
paused). `scene` is the running instance from `CardRenderer.world()`, which CardCanvas passes on every
frame: `hitGround` for pond, city and aurora taps, `branchAt` for garden presses, both in card units
whatever size the scene draws at (`resize()` gives only its pixels).
`fallback` and `poster()` give `<preset>[-night].webp` under studio://posters, `"CloudPoster"`, or null.
`worlds`, `defaultMesh` and `projectMesh(settings, state)` (the mesh preset's four points) are exported.

## Harness

`#/harness/<kind>/<name>?w=&h=&...` draws one piece through the window's renderer, whose canvas it
shows at `w` x `h` (630 x 880) and device pixel ratio 1, then sets `window.__harnessReady`, or
`__harnessError`, and `__harnessInfo` (`{webgl2, renderer}`). Each kind is a function the owning area
exports, so nobody edits `src/dev/harness.tsx`:

| Route | Function | Owner |
|---|---|---|
| `#/harness/card/<template>?t=&back=1&tilt=x,y&preset=&video=WxH` | `harnessCard`, `src/render/card/harness.ts` | WP3 |
| `#/harness/plane/<template>/<plane>?t=` | `harnessPlane`, `src/render/core/harness.ts` | WP2 |
| `#/harness/fx/<id>?<params>` | `harnessFx`, `src/render/fx/harness.ts` | WP9 |
| `#/harness/scene/<preset>?t=&yaw=&pitch=&zoom=&night=1&wind=&amount=&tap=x,y` | `harnessScene`, `src/render/scenes/harness.ts` | the scene packages |

`card` loads `studio://templates/<template>.json` (`loadTemplate` fills what Go's zero values give a
template) and draws it with no profile at `t` seconds; `preset` swaps its scene, such as `_demo` before
a preset is ported. `plane` draws one plane of a template alone. `fx` draws the pass over dark squares
with every query value but `w` and `h` as its params: numbers, `a,b,...` as number lists (vector2d,
vector4d), a fixture's name (`photo`, `figure`, `paper`, `sheet`, `words`, `checker`) as that made-up
picture and `input=<name>` as the input, anything else as text (colours). A value `a|b|c` draws one cell
per choice, the harness setting each cell's `rect`; `target=1` draws through a render target. An unknown
picture or a param of the wrong shape fails the route; `src/render/fx/README.md` has the rest. `scene`
draws the preset at the state SceneView gives those settings, `t` being the scene clock (0 to 6) and
`tap` a point in 0..1 of the view with its ripple at full. `settle(draw, ready)` in
`src/render/core/harness.ts` draws until every load has landed.

## Who owns what

Each package works in its own worktree and branch, edits only
the paths it owns and asks for anything else in its report. Shared files belong to the integrator:
package.json and its lock, `electron/main.mts`, `electron/preload.cts`, `electron/ipc/index.mts`,
`src/render/core/types.ts`, `src/shared/**` (except files a brief names), `src/dev/harness.tsx` and this
README. Notes about an area go in a `README.md` inside its own folder. The briefs are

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
| 7 Flows | `src/sections/{create,current,import,share}/**`, `electron/ipc/flows.mts`, `src/shared/api/flows.ts` |
| 8 AI chat panel | `src/assistant/**`, `electron/ipc/assistant.mts` |

Integration merges WP0b, WP2, WP9, WP3, WP4, WP6, the WP5 rig with its presets, WP7, WP8, then the rest,
each followed by check, test, build, the parity script and private-weston shots (R18).
