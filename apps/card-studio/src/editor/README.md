# Design

The Design workspace, the project store it edits and the Resources section (WP6). Ported from
`ryoku/hub/quickshell/studio` at 324f8fda8; each file names what it ports.

| File | What it holds |
|---|---|
| `../store/store.ts` | the `ProjectStore` (R19 to R23): saves through `studio save --base`, undo, conflicts, copies, the video facts |
| `../store/index.ts` | the window's one store on the bridge, and the read-only reason |
| `edits.ts` | project edits with no side effects (layers, groups, planes, the card), from Project.qml |
| `actions.ts` | what buttons and keys do: add, files, the clipboard, order, align |
| `session.ts` | the view: tool, zoom, pan, focus, the back, play, Preview, the side tab |
| `geometry.ts` | the stage's maths on the card's own plane boxes (`src/render/card/geometry.ts`) |
| `canvas.tsx` | the stage: CardCanvas, and the marks and gestures over it |
| `profile.ts` | this machine's card data, one request and one listener per window |
| `workspace.tsx` | the layout: wide, compact below 1050 px, and the video card's pane |
| `topbar.tsx`, `tools.tsx`, `layers.tsx`, `add.tsx`, `inspector.tsx`, `depth.tsx`, `timeline.tsx`, `video.tsx`, `notice.tsx`, `controls.tsx` | the parts |
| `slots.ts` | openers other packages register: Designs, Music, Video, Share (WP7). Each shows a modal dialog (`aria-modal`), which holds Design's Undo, Redo and clipboard keys |
| `api.ts`, `library.ts` | calls to `electron/ipc/editor.mts`, and the shape library |

## Rules it keeps

- Electron writes `project.json` only with `studio save --base`, and a recovered copy with `--copy`.
- `studio video set` and `remove` change only the file's time; `follow` in `editor.mts` sends that
  touch with the video folder's mark, and the store reads the video again only when the mark moved.
- An answer Go gives for one design (a drop, a paste, a picture, depth, cloud, Exact preview) lands
  only while that design is open: `changeFor` drops it and the person is told.
- Exact preview runs `studio render` only when the person asks. The picture is read, then deleted,
  and never shared.
- Nothing `.qml` comes in from a drop, a paste or the clipboard.
- The stage card wears this machine's profile, so a classic face prints its name, parts, serial and
  uptime. Proof pictures use a free canvas card with its sticker on the back.

## Tests

- `npm test`: `test/store.test.ts`, `test/editor-edits.test.ts` (the budget fixtures, the ready
  shapes and hex too), `test/editor-geometry.test.ts`, `test/editor-keys.test.ts` (the hinted keys)
  and `test/editor-api.test.ts` (Exact preview's refusals).
- `npm run test:ui`: `test/editor-ui.test.mjs` drives the built app in a sandbox through the
  DevTools protocol: the journey (switches and chips in four styles, keys under a dialog, the words
  editor, the inspector's curves, motion, fields and colours), the depth lasso and pixel snaps,
  quitting in a conflict, a video set from outside, and Exact preview after an edit in the box's
  own weston (skipped without weston). With `CARD_STUDIO_SHOTS=<folder>` it also saves the
  workspace in the four styles, dark and light, at 960 x 540 and 1440 x 900, the inspector, the
  depth panel, Resources, the guide and a video card. Look at every picture before it goes
  anywhere.

## Not here yet

- Replay entrance, Preview's arrow keys and Space for the scene, and the mesh scene's handles:
  CardCanvas gives its host no way into its SceneView (`replay`, `key`, the scene's state).
- Importing a QML layer.
- Depth's local models stay off with their reason when Python lacks its packages (R16); this PC
  has them, so the tests check that state only against `depth-ready`.
- The AI tab below 1050 px waits for WP8's `src/assistant` on cs/base. After an Apply, reset the
  back and the focus plane, as AssistantSession.qml did.
