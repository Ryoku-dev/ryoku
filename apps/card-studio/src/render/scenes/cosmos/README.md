# garden, cosmos and cloud

World presets on `_world` (read `../_world/README.md`). Each `index.ts` is `worldScene(preset, part)`.

- `garden/index.ts`: Grove.qml at `1f47947a0`. Two trees, four jointed branches each, a crown batch
  (`Garden.crown`) on every tip, 45 ambient flakes and an 11 flake release burst. `branchAt` projects
  the tips through `world.project`. Crowns rebuild when `state.night` changes.
- `cosmos/splats.ts`: World.qml :166-198, shared by cosmos and cloud. One Batch of `#Rectangle`
  with Splat.vert and Splat.frag, additive, no depth write, rebuilt when `world.pieces` changes.
  The Batch's own turn is `qtLocal`, as the rig README explains.
- `cloud/index.ts`: the same part upright, `imported` true.

Proof against World.qml at 1260 x 1760 (SwiftShader against Qt in weston): mean error 0.3 to 0.9,
0.4% to 2.4% of pixels over 4. `tests` run with `node --import ./src/qmljs/hook.mjs --test`.
