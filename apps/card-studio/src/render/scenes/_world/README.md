# The World rig

`ryoku/hub/quickshell/components/about/scenes/World.qml` in three.js, ported at `1f47947a0`
(origin/unstable-dev). Every World preset (pond, city, garden, aurora, cosmos, mesh, cloud) is this
rig plus a *part*: what World.qml loads for that preset alone (Koi, Aurora, Grove, the splats, the
mesh plane). Line numbers below are World.qml's unless a file is named.

| File | What it holds |
|---|---|
| `world.ts` | `worldScene(preset, part?)`, the `World` and `Part` types, `lensPlane`, `WorldPreset`, `Pieces` |
| `qt.ts` | Qt Quick 3D's look: `qtColor`, `qtSrgb`, `qtDefault`, `qtShader`, `qtAdditive`, `qtBatch`, `qtMesh`, `qtEuler`, `Piece`; `disposeTree` |
| `rig.ts` | the camera rig, `hitGround`, `project`, `groundY`: plain three.js math |
| `index.ts` | `_world`, the debug scene (below) |
| `world.test.ts` | the pure half against Qt's measured numbers, World's shader keywords, `disposeTree` |
| `worldref.sh` | a QML reference of World.qml alone (below) |
| `worldref.test.ts` | `worldref.sh`'s taps against the rig's `hitGround`, its isolation and its failures (skipped without weston and Qt's `qml`) |
| `../mesh/index.ts` | the mesh preset, the smallest part there is |

## A preset is one call

```ts
// src/render/scenes/city/index.ts: World draws the whole city itself
import { worldScene } from "../_world/world.ts";
export default worldScene("city");
```

```ts
// a preset with a part: build its objects once, bind the state each frame
export default worldScene("pond", world => {
  const shoal = new THREE.Group();
  world.scene.add(shoal);
  return {
    frame(state) { /* Koi.qml's bindings, from state */ },
  };
});
```

`part(world)` runs once per scene instance, after the rig has built everything of its own. The rig
then calls, for each `render(state)`: pose the camera, set its own planes' uniforms, `part.frame(state)`,
draw into its target. A part never touches the renderer.

### What the rig already draws

| preset | id | target | MSAA | sky (`scene`) | atmosphere | ground plane | batches it draws |
|---|---|---|---|---|---|---|---|
| pond | 0 | 1260 x 1760 | 4x | 0 | petals (`rain` false) | Water, 488 cm | 618 blocks, 11 drums, 261 lights unlit |
| city | 1 | 1260 x 1760 | 4x | 1 | rain | Street, 220 x 1900 cm | 510 blocks, 775 lights unlit |
| garden | 2 | 252 x 352, nearest | none | 2 | none | none | 592 blocks, 100 lights unlit |
| aurora | 3 | 1260 x 1760 | 4x | 3 | none | none | none (Diorama gives none) |
| cosmos | 4 | 1260 x 1760 | none | 4 | none | none | none: its 2340 lights are the part's splats |
| mesh | 5 | 1260 x 1760 | none | no sky | none | none | none |
| cloud | 6 | 1260 x 1760 | none | 6 | none | none | none: its lights are the part's splats |

Counts are Diorama's, by day and by night alike. The clear colour is `#1e1938`, the DirectionalLight
`eulerRotation (-52, -25, 0)` `#ffdfca` with ambient `#917ba0` (:119-123), as Qt draws them.

### `World`, what a part sees

| member | meaning |
|---|---|
| `preset` | the preset name |
| `scene` | View3D's scene: add what the preset draws, at QML's positions in centimetres |
| `lens` | the PerspectiveCamera: a child of it rides with the camera, as World's sky does |
| `settings` | the card's `CardScene` from the last `update()` |
| `pieces` | `Diorama.draw(preset, night, cloud)`; a new object when night or cloud change, so a part that builds from pieces rebuilds when `world.pieces !== last` |
| `width`, `height` | the view in card units, 630 x 880: the units of `hitGround`, `branchAt` and `project` |
| `project(point)` | View3D.mapFrom3DScene: a world point to card units, from the pose of the last render |

### `Part`, what a part gives back

| member | meaning |
|---|---|
| `frame?(state)` | before each draw: set uniforms, transforms and visibility from `SceneState`, as the QML bindings do |
| `branchAt?(x, y)` | garden: the branch under a point in card units, or -1 (Grove.qml:24-37) |
| `dispose?()` | only for what the rig does not free: it frees the geometry and materials of everything drawn under `world.scene` (meshes and their instance buffers, points, lines, sprites), never `qtMesh`; a texture stays its maker's |

`lensPlane(material, z, sx, sy)` is a `#Rectangle` under the camera at `z` with Qt's scale:
`world.lens.add(lensPlane(material, -3600, 17.78, 24.8))` fills the whole view behind everything,
as World's sky and the mesh plane do (`../mesh/index.ts`); at `-12` with `(0.0592, 0.08265)` it
fills the view in front of everything, as the atmosphere does.

## Matching Qt Quick 3D

Measured against Qt 6.12.1 on this machine and held by `world.test.ts`:

- **Colours.** Qt linearizes every QML `color` with its polynomial
  `c * (c * (c * 0.305306011 + 0.682171111) + 0.012522878)`: DefaultMaterial's `diffuseColor`, an
  `InstanceListEntry` colour, a CustomMaterial `property color`, the clear colour. `qtColor("#rrggbb")`
  gives that as a `Vector4` (alpha 1). Use it for every QML colour, never `THREE.Color`.
- **DefaultMaterial** ends with Qt's approximate linear to sRGB (`qtSrgb`): unlit `#808080` is 128.
  Lit (FragmentLighting) is `qtSrgb(base * (ambient + light * max(N.L, 0)))` with no specular: a
  `#808080` cube's front face is (118, 102, 107). `qtDefault(color, lit)` is that material, for meshes
  and instanced batches alike; `lit` false is `DefaultMaterial.NoLighting`.
- **CustomMaterial** with `shadingMode: Unshaded` writes `FRAGCOLOR` as it is: no tone mapping, no
  sRGB step. `qtShader` does the same.
- **Meshes.** `qtMesh.cube`, `.rectangle`, `.cylinder` (r 49.98, 40 sides), `.sphere` (r 49.476,
  50 x 50) keep the sizes and tessellation of Qt's `#Cube`, `#Rectangle`, `#Cylinder`, `#Sphere`, read
  from Qt's own mesh files. They are shared: use them in `new THREE.Mesh(qtMesh.sphere, material)` with
  QML's `scale`, and never dispose them. `#Rectangle` is XY, facing +Z, UV (0, 0) at the bottom left.
- **Rotations.** QML `eulerRotation: Qt.vector3d(x, y, z)` turns Z first, then X, then Y:
  `object.rotation.copy(qtEuler(x, y, z))` (three.js order "YXZ"). A single-axis rotation can be set
  directly. Positions, scales and handedness are the same as three.js; units are centimetres.

### Shaders: the Hub's own files

Import the snippet as text and hand it to `qtShader`; never copy shader text into the app:

```ts
import fieldVert from "@hub/components/about/scenes/Field.vert?raw";
import fieldFrag from "@hub/components/about/scenes/Field.frag?raw";

const field = qtShader(fieldVert, fieldFrag, {
  phase: ["float", 0], amplitude: ["float", 0], wind: ["float", 0], night: ["bool", false],
  impact: ["float", 0], target: ["vec2", new THREE.Vector2()],
}, { side: THREE.DoubleSide });
// each frame: field.uniforms.phase.value = state.phase; field.uniforms.target.value.set(...)
```

- `properties` are the QML material's properties, each `[GLSL type, value]`, declared as uniforms
  in both stages. QML `bool` is `"bool"`, `int` `"int"`, `real` `"float"`, `vector2d` `"vec2"`
  (a `Vector2`), `color` `"vec4"` (`qtColor(hex)`). No World shader reads a `vector3d`; add `"vec3"`
  to `QtProperty` the day one does.
- The keywords the World shaders use are defined: `VARYING`, `MAIN`, `POSITION`, `VERTEX`, `NORMAL`,
  `UV0`, `MODEL_MATRIX`, `MODELVIEWPROJECTION_MATRIX`, `NORMAL_MATRIX`, `CAMERA_POSITION`,
  `INSTANCE_MODEL_MATRIX`, `INSTANCE_MODELVIEWPROJECTION_MATRIX`, `INSTANCE_INDEX`, `INSTANCE_COLOR`,
  `FRAGCOLOR`. Anything else fails to compile: add it to the preludes in `qt.ts`. three.js only
  logs that and draws nothing for the material, where Qt draws it, so `world.test.ts` fails when a
  shader World.qml or the scene QML it loads names (Aurora's, the splats') uses a missing one.
- `params` carry the QML material's flags: `sourceBlend: One`, `destinationBlend: One`,
  `depthDrawMode: NeverDepthDraw` is `...qtAdditive`; `cullMode: Material.NoCulling` is
  `side: THREE.DoubleSide`. Qt's default culls back faces, as three.js does.
- Node tests cannot load `?raw`: keep the math a test checks in a module without shader imports, as
  `rig.ts` is.

### Batches (Batch.qml)

`qtBatch(pieces, material, geometry = qtMesh.cube)` is one instanced draw: each `Piece`
`[x, y, z, w, h, d, "#rrggbb", rx, ry, rz]` placed, scaled by size / 100, turned and tinted. It
returns `null` for no pieces. Add it where the QML Batch sits (under a node for Grove's crowns).

**The trap:** Qt applies an instanced model's own rotation and scale *before* the instance table,
and its position and parents after (the "local instance transform", quick3d-instancing.html). The
splat Batch's `eulerRotation.y` (:174) therefore turns every splat about its own centre. In three.js
leave the InstancedMesh's own rotation at zero and put that rotation in the material's `qtLocal`
uniform (`material.uniforms.qtLocal.value.makeRotationFromEuler(qtEuler(0, angle, 0))`), which
`INSTANCE_MODEL_MATRIX` applies first. Only `qtShader` materials have `qtLocal`; `qtDefault` batches
must have no own rotation or scale, as all of World's do.

## Picking

- `hitGround(x, y)` is the rig's (:19-26): the ray under a view point meets the plane `groundY(id)`
  (y 1, the aurora's -36), returned as `{ x, y: z }`, or `{ x: 0, y: 0 }` above the horizon.
  SceneView calls it on taps for pond, city and aurora; `state.ground` is the answer.
- `project(point)` is the camera of the last render, or of creation before the first.
- `branchAt(x, y)` is the part's. Grove's `view.mapFrom3DScene(tip.scenePosition)` is
  `world.project(tip.getWorldPosition(v))`, and its reach `view.width * .127` is
  `world.width * .127`. `getWorldPosition` brings the node's matrices up to date itself.
- All three work in card units, 630 x 880, as SceneView does on every host (World's View3D fills
  the card in QML); `resize()` gives the pixels a card draws at and changes none of them.

## Sizes

`render()` returns World's explicit target, 1260 x 1760 (garden 252 x 352 with nearest filtering,
as View3D's `smooth: !garden`), whatever `resize()` said: the texture is scaled where it is drawn, as
QML scales the View3D. It is opaque, so premultiplied as it stands. `resize()` does nothing. The
renderer's render target and clear colour are handed back as they were.

## Seeing it, and checking it against Qt

- `#/harness/scene/_world?world=<preset>` shows the rig alone for one preset (the pond when absent)
  with a grid on the ground plane: a bar every 50 cm, red along x and blue along z through the
  origin, and a yellow square where `tap=x,y` met the plane. Add `&w=1260&h=1760` and
  `--size 1260x1760` to `scripts/shot.mjs` for one picture pixel per target pixel. It is not a
  preset a card can pick; SceneView treats it as the pond, so taps reach `hitGround`.
- `worldref.sh '<state json>' out.png` draws the Hub's World.qml alone at that state, at
  1260 x 1760, from a private headless weston. weston and `qml` get only `PATH` and `LANG` from the
  caller, temporary HOME and XDG folders and a private `XDG_RUNTIME_DIR`: no session bus, display
  or Qt theme of the owner's. Keys: `preset` (one of the seven), `night`, `cloud`, `seconds`, `yaw`,
  `pitch`, `zoom`, `opening`, `ripple`, `wind`, `amount`, `touch` and `ground` as `[x, y]`,
  `grabbed`, `bend`, `releaseBend`, `mesh`, `tap: [x, y]` and `grid: true` (the `_world` bars and
  square). `tap` waits for Qt's first frame, as `mapTo3DScene` answers the origin until the camera
  is drawn, then goes through World's own hitGround, sets the ripple to 1 and logs
  `worldref ground <x> <z>`; `worldref.test.ts` holds that to the rig's `hitGround`. The tool first
  removes `out.png` and exits 0 only once the picture is saved: 2 for a state it cannot draw, 1 when
  World.qml does not load or the picture cannot be written. `SCENES=<folder>` draws another scenes
  folder, such as a copy whose `Koi.qml` is `Node { property var host; property bool present }`,
  for the rig without its part. The template's scene settings at t 0 and 3, by day and by night,
  are the comparison the presets owe. The picture is a QML reference: keep it outside the repo and
  the notes. For example:
  `worldref.sh '{"preset":"city","night":true,"yaw":10,"wind":0.28,"amount":0.84,"seconds":3}' /tmp/city.png`
- Compare one to one, for example in Python: load both as RGB, take the per pixel maximum channel
  difference, report the mean, the 99th percentile and the share over 4.

What the rig measured that way, at each template's scene settings (wind 0.28, amount 0.84 and the
state below). Errors are the per pixel maximum channel difference; GPU rows are the top 1563 lines,
as the sandbox's GPU screen is shorter. The city row, for example, is

```sh
node scripts/shot.mjs '#/harness/scene/_world?world=city&night=1&yaw=10&wind=0.28&amount=0.84&tap=0.5,0.7&w=1260&h=1760' city.png --size 1260x1760 --gpu
src/render/scenes/_world/worldref.sh '{"preset":"city","night":true,"yaw":10,"wind":0.28,"amount":0.84,"tap":[0.5,0.7],"grid":true}' /tmp/city-qt.png
```

| shot | state | renderer | mean error | pixels off by more than 4 |
|---|---|---|---|---|
| mesh | day and night, t 0 and 3 | SwiftShader | 0.09 to 0.10 | none (max 1) |
| `_world` city | night, yaw 10, `tap=0.5,0.7` | GPU | 0.11 | 0.085% |
| `_world` aurora, Aurora.qml off in Qt | night, yaw -15, `tap=0.4,0.8` | GPU | 0.001 | 0.001% |
| `_world` garden, Grove off in Qt | t 3, `tap=0.5,0.7` | GPU | 0.06 | 0.058% |
| `_world` pond, Koi off in Qt | `tap=0.62,0.72` | GPU | 0.18 | 0.234% |
| the same four | the same | SwiftShader | 0.19 to 0.70 | 0.24% to 0.90% |

The tap squares and their ripples agree. What is left are edges under MSAA, the city tower's thin
bars, a few sky stars whose hash lands on the other side of a step, and coplanar Diorama faces that
flicker in Qt too (the pond island's drums overlap from y -6 to -4).

## Open for the aurora part

Aurora.qml builds its field and halos from QtQuick3D.Helpers, which `qtMesh` does not cover.
`PlaneGeometry { meshResolution: Qt.size(176, 176) }` most likely counts vertices (its default
2 x 2 is one quad), which is `new THREE.PlaneGeometry(1500, 1500, 175, 175).rotateX(-Math.PI / 2)`.
The turn goes into the geometry, as `plane: PlaneGeometry.XZ` builds it there: Field.vert reads
the attribute itself (`VERTEX.xz`), so a mesh turned by `rotation.x` instead hands it `(x, 0)` and
the field collapses onto one line. Which axis `TorusGeometry` (rings 112, segments 6) turns around
is not documented. Check both against a `worldref.sh` picture.
