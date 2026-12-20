# The Hub's JavaScript in Card Studio

The app runs the Hub's own QML JavaScript from this desktop tree and never copies it (design.md R3):

```ts
import * as Studio from "@hub/studio/editor/Studio.js";
```

`@hub/<path>` is `ryoku/hub/quickshell/<path>`, found from the app folder (`../../`), so the build and
the tests read nothing outside the desktop tree. Never edit a Hub file for the app's sake.

| File | Does |
|---|---|
| `transform.mjs` | `hubFile(specifier)` and `toModule(source, file)`, shared by the Vite plugin (`ryoku-hub-js` in `vite.config.ts`) and `hook.mjs` |
| `hook.mjs` | the Node hook `npm test` loads with `--import`, for `@hub/` and the imports between Hub files |
| `<path>.d.ts` | what the app calls in each Hub file; `tsconfig.json` maps `@hub/*` here |

`toModule` drops `.pragma library`, turns `.import "X.js" as Y` into `import * as Y from "./X.js"`,
defines `Qt` with `vector3d` and `vector4d` (plain `{x, y, z}` and `{x, y, z, w}`) in a file that calls
them, and exports every top-level function, class, `var`, `let` and `const`. Lines keep their numbers,
so errors point at the Hub file. Any other `Qt.` call, a destructured top-level name or a syntax error
stops the build and the tests with the file named.

`src/shared/studio/index.ts` gathers the studio modules under the names the Hub's QML gives them
(`Studio`, `Motion`, `Arrange`, `Lettering`, `Morph`, `Pen`, `Palettes`, `PlaneNames`, `Tools` for
AssistantTools, `GuideContent`, `Resources`, `PinLayout`, `Shimmer`, `Rarity`) with `layerPose`,
LayerItem's pose (`pose.ts`). Scenes import their generators directly:
`@hub/components/about/scenes/Dragon.js` and its neighbours. Node tests cannot resolve `~/`, so import
the barrel by its relative path (`../shared/studio/index.ts`).

The Hub files behave as in QML with three differences: ES modules are strict (today's files assign no
undeclared name; one that did would throw here and still run in QML), each file is one instance for
the whole app (those without `.pragma library` keep no state, so nothing changes), and Qt vectors are
plain objects. `electron/` code cannot import `@hub/`: tsc builds it without the plugin or the hook.

**Another Hub file.** Check it is plain JS (no QML items or context), add its `.d.ts` here and its path
to the list in `test/qmljs.test.ts`, which imports every listed file through the hook and checks each
export its `.d.ts` declares. The card-studio job in `.github/workflows/apps.yml` runs when
`ryoku/hub/quickshell/{studio,components/about,shaders}/**` or `registry/rarity.js` change; widen it
for a file elsewhere.
