// A debug scene, not a preset a card can pick: World's rig alone for one preset (?world=, the
// pond when absent) with a grid on the plane hitGround meets, a bar every 50 cm, red along x and
// blue along z through the origin, and a yellow square where the last tap met that plane.
// #/harness/scene/_world?world=city&tap=0.5,0.7 puts the square under that point of the view.
import * as THREE from "three";
import type { SceneModule } from "../../core/types.ts";
import { worlds } from "../view.ts";
import { qtBatch, qtDefault, qtMesh, type Piece } from "./qt.ts";
import { groundY } from "./rig.ts";
import { worldScene, type WorldPreset } from "./world.ts";

const presets: WorldPreset[] = ["pond", "city", "garden", "aurora", "cosmos", "mesh", "cloud"];

export default {
  preset: "_world",
  create(ctx, settings) {
    const asked = new URLSearchParams(location.hash.split("?")[1]).get("world");
    const preset = presets.find(name => name === asked) ?? "pond";
    const y = groundY(worlds.indexOf(preset));
    return worldScene(preset, world => {
      const bars: Piece[] = [];
      for (let i = -10; i <= 10; i++) {
        bars.push([i * 50, y + 0.8, 0, 1.2, 1.6, 1000, i ? "#8d86c9" : "#4f8cff", 0, 0, 0]);
        bars.push([0, y + 0.6, i * 50, 1000, 1.2, 1.2, i ? "#8d86c9" : "#ff5a4f", 0, 0, 0]);
      }
      world.scene.add(qtBatch(bars, qtDefault("#ffffff", false))!);
      const square = new THREE.Mesh(qtMesh.cube, qtDefault("#ffd34f", false));
      square.scale.set(0.12, 0.02, 0.12);
      world.scene.add(square);
      return {
        frame(state) {
          square.position.set(state.ground.x, y + 2, state.ground.y);
        },
      };
    }).create(ctx, settings);
  },
} satisfies SceneModule;
