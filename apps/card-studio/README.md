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
npm test           # node --test: units, no display, no ryoku-hub needed (it is used when on PATH)
npm run build      # dist-electron/ (main, preload), dist/ (renderer), dist-native/lithic-desktop-json
npm start          # the app, a real window
npm run test:ui    # after a build: the real main process, headless, against the real ryoku-hub
node scripts/shot.mjs '#/harness/scene/_demo?t=1' out.png [--size 630x880] [--swiftshader]
```

`shot.mjs` loads a route of the built app in a hidden window (`show: false`), waits for
`window.__harnessReady` with nothing `aria-busy` or animating, captures the page and exits non-zero on
`window.__harnessError` or after 30 s. `'#/'` shoots the shell. `--swiftshader` draws WebGL on the
CPU on Chromium's headless platform, so it needs no display. It never joins the shell bus. Run shots and
journeys that touch `ryoku-hub` with a temporary `HOME`, `XDG_CONFIG_HOME`, `XDG_DATA_HOME`,
`XDG_STATE_HOME` and `XDG_CACHE_HOME`.

The UI font is Lithic's: Geologica for text and Martian Mono for code (`public/fonts`, the same files
as `docs/lithic/library/go/fonts`, checked by `test/fonts.test.ts`).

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
- **Store.** `src/store/index.ts` exports the window's one `store` and `useStore(select)`:
  `commit(next | fn, key?)` (one undo step per key within 1 s), `gesture()` (`move` shows live values
  through `live()` and `subscribeLive`, `end` commits one step), `undo`, `redo`, `select(ids)`,
  `flush()` (true once on disk; call it before a switch, bake, check, wear, export, depth, cloud or an
  assistant apply), `open(id)`, `outside(md5)`. Autosave runs 800 ms after a commit with the disk md5 as
  the base. A conflict loads the disk, merges (`src/store/merge.ts`: objects by field, layers and effects
  by id, local wins where both changed one thing, with a toast) and saves again. Undo keeps 200 steps.
- **Project types.** `src/shared/project.ts` (from studio.go and studioscene.go). `src/shared/limits.ts`
  holds the schema the app was built for; the shell warns when the installed ryoku-hub differs.
- **Render contracts.** `src/render/core/types.ts`. `src/render/scenes/<preset>/index.ts`
  default-exports a `SceneModule` and `src/render/fx/<id>/index.ts` a `PassModule`; the registries find
  them by folder. `_demo` is a gradient scene that proves the path.
- **Harness.** `#/harness/<scene|fx|card>/<name>?t=<seconds>&w=&h=&night=1&yaw=&pitch=&project=`
  renders once with one shared `THREE.WebGLRenderer` and sets `window.__harnessReady`, or
  `__harnessError`, and `__harnessInfo` (`{webgl2, renderer}`).

## Who owns what

Each package works in its own worktree and branch, owns these paths and asks in its report for changes
to anyone else's. Shared files (package.json and its lock, `electron/main.mts`, `electron/preload.cts`,
`electron/ipc/index.mts`, `src/render/core/types.ts`, `src/shared/**`) belong to the skeleton.

| WP | Owner model | Owns | Delivers |
|---|---|---|---|
| 0 Skeleton | Claude | everything in section 2 not listed below, `docs/lithic/library/go/cmd/lithic-desktop-json` | builds, launches, theme, bus, protocol, runner, store, shell, sections registry, harness, shot script, test setup, stub area files |
| 1 Integration | Codex | `ryoku/shell/**`, `ryoku/hub/backend/studio.go` save CAS and its test, `ryoku/hub/quickshell/studio/classic.qml`, `apps/card-studio/release/**`, `apps/card-studio/bin/**`, `.github/workflows/apps.yml`, `release/**`, desktop entry ownership, `docs/hub.md` launch text | decisions 7, 8, 10 (Go side), 14 |
| 2 Renderer core | Claude | `src/render/core/**`, `src/render/motion/**`, `src/render/bake/**`, `electron/ipc/bake.mts`, `scripts/parity.mjs` | section 3 core, motion, bake (decision 13) |
| 3 Card and effects | Codex | `src/render/card/**`, `src/render/fx/**` | card chrome, sticker, pin, effects, finishes, filters, moods, lens |
| 4 Scenes A | Codex | `src/render/scenes/{dragon,tidepool,cloud,print}/**` | Moonfang (GPU and soft), Tide pool, cloud, print |
| 5 Scenes B | Claude | `src/render/scenes/{pond,city,garden,aurora,cosmos,mesh}/**` | the World presets |
| 6 Editor | Claude | `src/editor/**`, `src/sections/{design,resources}/**`, `electron/ipc/editor.mts` | section 4 editor, panels, clipboard, timeline, budget |
| 7 Flows | Codex | `src/sections/{create,current,import,share,submit}/**`, `electron/ipc/flows.mts`, any new Go verb file | create, your card, import, designs dialog, wear, share, submit, publish |
| 8 Assistant | Claude | `src/assistant/**`, `electron/ipc/assistant.mts`, `ryoku/hub/backend/studioguide/agent.md` | decision 11 |

("Section 2", "section 3" and "decision" refer to design.md.)
