# The AI chat panel

The Studio's chat with Ryoni (design.md R29, R30, R38), ported from `AssistantSession.qml` and
`StudioAssistant.qml` at desktop 1f47947a0. It proposes and the person applies: a reply ends with a
`studio` block, the Studio builds the candidate with the Hub's `AssistantTools.js` (through `@hub/`),
Go validates it, and the store previews it until Apply (one undo step) or Discard.

| File | Does |
|---|---|
| `session.ts` | the conversation: model discovery, the request, the reply's frames, the proposal and its binding |
| `editing.ts` | `Project.qml`'s `makeLayer` and `patched`, which `propose()` needs |
| `index.tsx` | `AssistantPanel`, the docked `AssistantSidebar`, the rail's `AssistantToggle`, the open state |
| `legacy-store.ts` | today's `src/store` seen as a `ProjectStore`; goes when WP6's store lands |
| `assistant.css` | colour roles, and the style's own corners and paints in the desktop's look |

Main's side is `electron/ipc/assistant.mts`: `studio:assistant:rpc` (harnesses, providers, OMP's
models), `studio:assistant:send` `{turn, request}` (answers once the engine started), then the events
`studio:assistant:line` `{turn, line}` for every reply line and `studio:assistant:exit`
`{turn, code, timedOut}`, `studio:assistant:stop`, and `studio:assistant:validate` `{id, project}`.

## Rules it keeps

- A prompt is at most 4,000 characters, with the last 12 messages before it; a reply at most 65,536
  characters and 64 operations; one reply at a time; one `{"done":true}` and exit 0 end it.
- The model sees `Tools.skill`'s projection only: no project text, names, file names, paths, QML or
  point clouds. `tools: {kind:"card-studio", project, scope, selected}` goes along only when the
  harnesses answer's `oniHelper.tools` holds `card-studio`; such a turn saves the design first (R22),
  and only then are `{"tool","ok"}` frames read, one quiet line each. When Ryoni cannot start them
  (code `tools`: the `ryoku-hub` on its PATH has no `studio mcp`), the turn goes once more without
  them after that engine exits.
- An error frame's `code` picks the Studio's words; without a code, Ryoni's own text shows. R38's
  "Update Ryoni to use this model" has no case: the list holds only runtimes `oniHelper` names, a
  runtime it stops naming leaves the list at the next refresh, and an older Ryoni sends no code.
- Card and Selection need an editable design (no `readOnly`, no open conflict). Ask needs one open,
  and no open conflict when Ryoni's tools go along, since they read the saved design (R22).
- A reply is bound to the design and its revision, and in Selection to the layers picked at send.
  A proposal is bound to those, the selection it arrives to and the turn: any change, a drag, an
  outside edit, another selection or another design makes it stale and takes the preview off. The
  canvas previews it only while a panel is on screen; a closed sidebar puts it away.
- A design or model switch, New conversation and Stop end the running reply; lines of an ended turn
  are dropped, and the next reply waits for the engine to exit.

## For WP6

- Below 1050 px (`COMPACT`) the sidebar steps aside. Show `<AssistantPanel store={store} />` as the
  AI tab of the side pane while `useAssistantOpen()` is true; the rail button and Ctrl+Alt+B open
  Design there. `setAssistantOpen(false)` when the person leaves the tab.
- Draw `store.preview ?? store.project` on the canvas. If the canvas has its own view state (back
  face, focus plane), reset it after an Apply, as `AssistantSession.qml` did.
- A proposal never changes qml layers or the face (`propose()` refuses them), and the caption says
  custom QML is hidden in the preview, as the QML Studio's was. If the canvas draws them (a saved
  still), drop `hidesCode` and that caption in `index.tsx`.
- Pass the new store to the shell's `AssistantSidebar` directly and delete `legacy-store.ts` with
  the `asProjectStore` call: `asProjectStore` already hands a `ProjectStore` back as it is.

## Tests

`test/assistant-engine.test.mts` runs main's side against a fake `ryoku-ryoni-engine`;
`test/assistant-session.test.ts` the conversation on the fake store with a fake engine;
`test/assistant-ui.test.mjs` the whole window with a mock engine on PATH (`npm run build` first).
`CARD_STUDIO_SHOTS=<dir> npm run test:ui` also writes `wp8-*.png` there: synthetic designs only.
