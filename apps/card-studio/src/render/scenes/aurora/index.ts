// The aurora preset: Aurora.qml (1f47947a0) on the rig. A 176 x 176 vertex field under Field.vert
// and Field.frag (the shader takes its normals from dFdx and its grid from fwidth), and above it
// the opal sphere with three torus halos, turning once every six seconds.
import fieldFrag from "@hub/components/about/scenes/Field.frag?raw";
import fieldVert from "@hub/components/about/scenes/Field.vert?raw";
import opalFrag from "@hub/components/about/scenes/Opal.frag?raw";
import opalVert from "@hub/components/about/scenes/Opal.vert?raw";
import * as THREE from "three";
import { qtDefault, qtEuler, qtMesh, qtShader } from "../_world/qt.ts";
import { worldScene } from "../_world/world.ts";

export default worldScene("aurora", world => {
  // 176 x 176 quads in the XZ plane, built into the geometry: Field.vert reads VERTEX.xz itself
  const grid = new THREE.PlaneGeometry(1500, 1500, 176, 176).rotateX(-Math.PI / 2);
  const index = grid.index!.array;
  for (let i = 0; i < index.length; i += 6) { // Qt cuts each quad along the other diagonal, which the grid lines show
    const [a, b, c, d] = [index[i], index[i + 1], index[i + 4], index[i + 2]];
    index.set([a, b, c, a, c, d], i);
  }
  const field = new THREE.Mesh(
    grid,
    qtShader(fieldVert, fieldFrag, {
      phase: ["float", 0], amplitude: ["float", 0], wind: ["float", 0], night: ["bool", false],
      impact: ["float", 0], target: ["vec2", new THREE.Vector2()],
    }, { side: THREE.DoubleSide }));
  field.frustumCulled = false;
  const opal = qtShader(opalVert, opalFrag, { phase: ["float", 0], night: ["bool", false] });
  const hover = new THREE.Group();
  const sphere = new THREE.Mesh(qtMesh.sphere, opal);
  sphere.scale.setScalar(1.58);
  hover.add(sphere);
  const halos = [0, 1, 2].map(index => {
    // Qt's TorusGeometry lies flat in XZ (measured against Aurora.qml), three's in XY
    const halo = new THREE.Mesh(new THREE.TorusGeometry(96 + 13 * index, index === 1 ? 1.4 : 0.65, 6, 112).rotateX(Math.PI / 2),
      qtDefault(index === 1 ? "#adffef" : "#f5c6fa", false));
    hover.add(halo);
    return halo;
  });
  world.scene.add(field, hover);
  const f = field.material as THREE.ShaderMaterial;
  return {
    frame(state) {
      const u = f.uniforms;
      u.phase.value = state.phase;
      u.amplitude.value = state.amount;
      u.wind.value = state.wind;
      u.night.value = state.night;
      u.impact.value = state.ripple;
      u.target.value.set(state.ground.x, state.ground.y);
      opal.uniforms.phase.value = state.phase;
      opal.uniforms.night.value = state.night;
      hover.position.y = 155 + 11 * Math.sin(state.phase) + state.ripple * 36;
      hover.rotation.copy(qtEuler(0, 360 * state.seconds / 6, 0));
      halos.forEach((halo, i) => halo.rotation.copy(qtEuler(-11 + 23 * Math.sin(state.phase + i), 32 * i, i * 32)));
    },
  };
});
