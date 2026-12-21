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
import { fieldGeometry, haloGeometry } from "./geometry.ts";

export default worldScene("aurora", world => {
  const field = new THREE.Mesh(
    fieldGeometry(),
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
    const halo = new THREE.Mesh(haloGeometry(index),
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
