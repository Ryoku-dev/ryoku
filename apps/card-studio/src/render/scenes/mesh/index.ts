// The mesh preset: World.qml's mesh plane (:72-98 at 1f47947a0), Mesh.frag over the whole view
// with its four colour stops where SceneView's projectMesh puts them (MeshHandles.qml).
import meshFrag from "@hub/components/about/scenes/Mesh.frag?raw";
import planeVert from "@hub/components/about/scenes/Plane.vert?raw";
import * as THREE from "three";
import { qtColor, qtShader, type QtProperty } from "../_world/qt.ts";
import { lensPlane, worldScene } from "../_world/world.ts";
import { projectMesh } from "../view.ts";

export default worldScene("mesh", world => {
  const stops: Record<string, QtProperty> = {};
  for (let i = 0; i < 4; i++) {
    stops[`p${i}`] = ["vec2", new THREE.Vector2()];
    stops[`c${i}`] = ["vec4", new THREE.Vector4()];
  }
  const plane = qtShader(planeVert, meshFrag, {
    night: ["bool", false], phase: ["float", 0], amplitude: ["float", 0], wind: ["float", 0],
    impact: ["float", 0], target: ["vec2", new THREE.Vector2()], ...stops,
  });
  world.lens.add(lensPlane(plane, -3600, 17.78, 24.8));
  const u = plane.uniforms;
  return {
    frame(state) {
      u.night.value = state.night;
      u.phase.value = state.phase;
      u.amplitude.value = state.amount;
      u.wind.value = state.wind;
      u.impact.value = state.ripple;
      u.target.value.set(state.touch.x, state.touch.y);
      const { points, projected } = projectMesh(world.settings, state);
      projected.forEach((p, i) => u[`p${i}`].value.set(p.x, p.y));
      points.forEach((p, i) => u[`c${i}`].value.copy(qtColor(p.color)));
    },
  };
});
