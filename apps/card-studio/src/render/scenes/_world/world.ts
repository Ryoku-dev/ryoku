// World.qml in three.js: the rig the Qt Quick 3D presets share. A port of
// ryoku/hub/quickshell/components/about/scenes/World.qml at 1f47947a0 (origin/unstable-dev);
// bare line numbers are World.qml's. The shader snippets and Diorama.js are the Hub's own
// files. A preset adds what World.qml loads for it alone (Koi, Aurora, Grove, the splats, the
// mesh plane) as a Part; README.md is the guide.
import atmosphereFrag from "@hub/components/about/scenes/Atmosphere.frag?raw";
import * as Diorama from "@hub/components/about/scenes/Diorama.js";
import planeVert from "@hub/components/about/scenes/Plane.vert?raw";
import skyFrag from "@hub/components/about/scenes/Sky.frag?raw";
import streetFrag from "@hub/components/about/scenes/Street.frag?raw";
import waterFrag from "@hub/components/about/scenes/Water.frag?raw";
import * as THREE from "three";
import type { CardScene } from "../../../shared/project.ts";
import type { SceneModule, SceneState } from "../../core/types.ts";
import { worlds } from "../view.ts";
import { qtAdditive, qtBatch, qtColor, qtDefault, qtMesh, qtShader, qtSrgb, shared, type Piece } from "./qt.ts";
import { createRig } from "./rig.ts";

export type WorldPreset = "pond" | "city" | "garden" | "aurora" | "cosmos" | "mesh" | "cloud";
export interface Pieces { blocks: Piece[]; lights: Piece[]; drums: Piece[] }

/** What a Part sees of the world it joins. */
export interface World {
  readonly preset: WorldPreset;
  readonly scene: THREE.Scene;            // View3D's scene: add what the preset draws
  readonly lens: THREE.PerspectiveCamera; // the camera: its children ride with it, as World's planes do
  readonly settings: CardScene;           // the card's scene settings at the last update()
  readonly pieces: Pieces;                // Diorama.draw(preset, night, cloud): a new object when they change
  readonly width: number;                 // the view as resize() gave it: the units of hitGround and branchAt
  readonly height: number;
  project(point: THREE.Vector3): { x: number; y: number }; // View3D.mapFrom3DScene, in those units
}
/** What a preset adds to the world: the QML children World.qml loads for it alone. */
export interface Part {
  frame?(state: SceneState): void;        // before each draw: bind the state, as the QML bindings do
  branchAt?(x: number, y: number): number;
  dispose?(): void;                       // what the part made beyond meshes and materials under scene
}

/** A #Rectangle riding the camera at `z` with Qt's scale (World's sky, atmosphere and mesh planes). */
export function lensPlane(material: THREE.Material, z: number, sx: number, sy: number): THREE.Mesh {
  const plane = new THREE.Mesh(qtMesh.rectangle, material);
  plane.position.z = z;
  plane.scale.set(sx, sy, 1);
  return plane;
}

// View3D's clearColor (:36), through Qt's linearization and tonemap as everything it draws
const clear = qtColor("#1e1938");
const CLEAR = new THREE.Color(qtSrgb(clear.x), qtSrgb(clear.y), qtSrgb(clear.z));

/** The SceneModule of a World preset; `part` adds the preset's own pieces to each world made. */
export function worldScene(preset: WorldPreset, part?: (world: World) => Part): SceneModule {
  return {
    preset,
    create(ctx, initial) {
      const id = worlds.indexOf(preset);
      const pond = id === 0, city = id === 1, garden = id === 2, splats = id === 4 || id === 6;
      // the 2x shared print; Pixel Play keeps a coarse grid with hard edges (:30-33, :37-38)
      const target = new THREE.WebGLRenderTarget(garden ? 252 : 1260, garden ? 352 : 1760,
        { samples: pond || city || id === 3 ? 4 : 0 });
      if (garden) target.texture.minFilter = target.texture.magFilter = THREE.NearestFilter;

      const scene = new THREE.Scene();
      const rig = createRig(id);
      scene.add(rig.root);
      let settings = initial;
      let width = 630, height = 880;
      rig.pose({ yaw: settings.yaw || 0, pitch: settings.pitch || 0, zoom: settings.zoom || 1, opening: 0 });

      // the sky (:99-115), but behind the mesh preset's own plane; the atmosphere (:52-71) and
      // the water or street (:125-141) for pond and city
      const sky = qtShader(planeVert, skyFrag, {
        night: ["bool", false], scene: ["int", id], wind: ["float", 0], phase: ["float", 0], yaw: ["float", 0], pitch: ["float", 0],
      });
      const air = qtShader(planeVert, atmosphereFrag, {
        rain: ["bool", city], wind: ["float", 0], clock: ["float", 0], phase: ["float", 0], impact: ["float", 0], amount: ["float", 0],
      }, qtAdditive);
      const floor = qtShader(planeVert, city ? streetFrag : waterFrag, {
        night: ["bool", false], phase: ["float", 0], impact: ["float", 0], target: ["vec2", new THREE.Vector2()],
      });
      if (id !== 5) rig.lens.add(lensPlane(sky, -3600, 17.78, 24.8));
      if (pond || city) {
        rig.lens.add(lensPlane(air, -12, 0.0592, 0.08265));
        const ground = new THREE.Mesh(qtMesh.rectangle, floor);
        ground.position.y = 1;
        ground.rotation.x = -Math.PI / 2;
        ground.scale.set(city ? 2.2 : 4.88, city ? 19 : 4.88, 1);
        scene.add(ground);
      }

      // Batch.qml x3 (:159-161); the splat presets draw their lights themselves
      const batches = new THREE.Group();
      scene.add(batches);
      let pieces: Pieces = { blocks: [], lights: [], drums: [] };
      function build() {
        disposeTree(batches);
        batches.clear();
        pieces = Diorama.draw(preset, !!settings.night, settings.cloud);
        for (const batch of [
          qtBatch(pieces.blocks, qtDefault()),
          qtBatch(pieces.drums, qtDefault(), qtMesh.cylinder),
          splats ? null : qtBatch(pieces.lights, qtDefault("#ffffff", false)),
        ]) if (batch) batches.add(batch);
      }
      build();

      const world: World = {
        preset, scene, lens: rig.lens,
        get settings() { return settings; },
        get pieces() { return pieces; },
        get width() { return width; },
        get height() { return height; },
        project: point => rig.project(point, width, height),
      };
      const extra = part?.(world);

      return {
        ready: Promise.resolve(),
        update(next) {
          const rebuild = !!next.night !== !!settings.night || (next.cloud ?? "") !== (settings.cloud ?? "");
          settings = next;
          if (rebuild) build();
        },
        // the view's size in the units SceneView hands hitGround and branchAt; the picture
        // stays at World's explicit size
        resize(w, h) {
          width = w;
          height = h;
        },
        render(state) {
          rig.pose(state);
          const u = (material: THREE.ShaderMaterial, values: Record<string, unknown>) => {
            for (const [name, value] of Object.entries(values)) material.uniforms[name].value = value;
          };
          u(sky, { night: state.night, wind: state.wind, phase: state.phase, yaw: state.yaw, pitch: state.pitch });
          u(air, { wind: state.wind, clock: state.seconds, phase: state.phase, impact: state.ripple, amount: state.amount });
          u(floor, { night: state.night, phase: state.phase, impact: state.ripple });
          floor.uniforms.target.value.set(state.ground.x / (city ? 110 : 244), state.ground.y / (city ? 950 : 244));
          extra?.frame?.(state);
          // the renderer is shared: hand back its target and clear colour as they were
          const { renderer } = ctx;
          const previous = renderer.getRenderTarget(), color = renderer.getClearColor(new THREE.Color());
          const alpha = renderer.getClearAlpha();
          renderer.setRenderTarget(target);
          renderer.setClearColor(CLEAR, 1);
          renderer.clear();
          renderer.render(scene, rig.lens);
          renderer.setRenderTarget(previous);
          renderer.setClearColor(color, alpha);
          return target.texture;
        },
        hitGround: (x, y) => rig.hitGround(x, y, width, height),
        branchAt: (x, y) => extra?.branchAt?.(x, y) ?? -1,
        dispose() {
          extra?.dispose?.();
          disposeTree(scene);
          for (const material of [sky, air, floor]) material.dispose();
          target.dispose();
        },
      };
    },
  };
}

// Frees every instance buffer, material and own geometry under `root`; Qt's meshes stay.
function disposeTree(root: THREE.Object3D) {
  root.traverse(node => {
    if (!(node instanceof THREE.Mesh)) return;
    if (node instanceof THREE.InstancedMesh) node.dispose();
    if (!shared.has(node.geometry)) node.geometry.dispose();
    for (const material of [node.material].flat()) material.dispose();
  });
}
