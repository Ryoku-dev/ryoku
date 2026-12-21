// DragonWorld.qml at 24b9a5eb3. Use the Hub's shader sources directly,
// supplying the Qt Quick 3D names from Three's vertex and camera inputs.
import * as THREE from "three";
import vertex from "@hub/components/about/scenes/Dragon.vert?raw";
import fragment from "@hub/components/about/scenes/Dragon.frag?raw";
import { blit } from "../../core/context.ts";
import type { SceneModule } from "../../core/types.ts";
import { illustration, textureFor } from "../_poster/canvas.ts";
import { createRig, geometryFor, height, span, width } from "./rig.ts";
import { fragmentNames, vertexNames } from "./shim.ts";
import { atmosphere } from "./sky.ts";

const vertexShader = vertexNames + vertex, fragmentShader = fragmentNames + fragment;

export default {
  preset: "dragon",
  create(ctx) {
    const { renderer } = ctx;
    const rig = createRig(), air = atmosphere();
    const sky = textureFor(air.sky, THREE.NearestFilter);
    const sparks = textureFor(air.sparks, THREE.NearestFilter);
    const target = new THREE.WebGLRenderTarget(width, height, {
      minFilter: THREE.NearestFilter, magFilter: THREE.NearestFilter, samples: 0,
    });
    const half = span / 2, top = half * height / width;
    const camera = new THREE.OrthographicCamera(-half, half, top, -top, 1, 1500);
    const tide = { value: 0 };
    const scene = new THREE.Scene();
    const pieces = rig.parts.map((part, index) => {
      const material = new THREE.ShaderMaterial({
        vertexShader, fragmentShader, vertexColors: true, side: THREE.DoubleSide,
        uniforms: { tide, bank: { value: index === 0 }, luminous: { value: index >= 4 } },
      });
      const piece = new THREE.Mesh(geometryFor(part), material);
      piece.matrixAutoUpdate = false;
      piece.matrix = rig.matrices[index];
      scene.add(piece);
      return piece;
    });

    const view = illustration(ctx, target, state => {
      const { azimuth, elevation } = rig.move(state);
      camera.rotation.set(-THREE.MathUtils.degToRad(elevation), THREE.MathUtils.degToRad(azimuth), 0, "YXZ");
      camera.position.set(0, 0, 500).applyQuaternion(camera.quaternion);
      camera.position.y += 105;
      tide.value = state.phase;
      if (air.paint(state)) sky.needsUpdate = true;
      sparks.needsUpdate = true;
      blit(renderer, sky, target);
      renderer.setRenderTarget(target);
      renderer.clearDepth();
      renderer.render(scene, camera);
      blit(renderer, sparks, target);
    }, () => {
      for (const piece of pieces) {
        piece.geometry.dispose();
        piece.material.dispose();
      }
      sky.dispose();
      sparks.dispose();
    });
    return { ...view, ready: linked(renderer, scene, camera, target) };
  },
} satisfies SceneModule;

// three logs a shader that fails to compile and then draws nothing, so check
// the link before promising a frame: a refused ready hands the card its poster.
async function linked(renderer: THREE.WebGLRenderer, scene: THREE.Scene, camera: THREE.Camera, target: THREE.WebGLRenderTarget) {
  const previous = renderer.getRenderTarget();
  renderer.setRenderTarget(target); // the program variant render() draws with
  const compiled = renderer.compileAsync(scene, camera);
  renderer.setRenderTarget(previous);
  await compiled;
  const gl = renderer.getContext();
  for (const piece of scene.children as THREE.Mesh[]) {
    const { currentProgram } = renderer.properties.get(piece.material) as { currentProgram: THREE.WebGLProgram };
    currentProgram.getUniforms(); // three prints the shader log here
    if (!gl.getProgramParameter(currentProgram.program as WebGLProgram, gl.LINK_STATUS)) throw new Error("Moonfang's shaders did not link.");
  }
}
