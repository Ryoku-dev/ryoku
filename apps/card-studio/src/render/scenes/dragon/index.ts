// DragonWorld.qml at 24b9a5eb3. Use the Hub's shader sources directly,
// supplying the Qt Quick 3D names from Three's vertex and camera inputs.
import * as THREE from "three";
import vertex from "@hub/components/about/scenes/Dragon.vert?raw";
import fragment from "@hub/components/about/scenes/Dragon.frag?raw";
import { blit } from "../../core/context.ts";
import type { SceneModule } from "../../core/types.ts";
import { illustration, textureFor } from "../_poster/canvas.ts";
import { createRig, geometryFor, height, span, width } from "./rig.ts";
import { atmosphere } from "./sky.ts";
import { softDragon } from "./soft.ts";

const vertexShader = `
#define VARYING varying
#define MAIN main
#define VERTEX position
#define POSITION gl_Position
#define NORMAL normal
#define COLOR color
#define CAMERA_POSITION cameraPosition
#define MODELVIEWPROJECTION_MATRIX (projectionMatrix * viewMatrix)
#define rigMatrix modelMatrix
${vertex}`;

const fragmentShader = `
#define VARYING varying
#define MAIN main
#define FRAGCOLOR gl_FragColor
uniform bool bank;
uniform bool luminous;
uniform float tide;
${fragment}`;

export default {
  preset: "dragon",
  create(ctx) {
    const { renderer } = ctx;
    if (!renderer?.capabilities.isWebGL2) return softDragon(ctx);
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

    return illustration(ctx, target, state => {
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
  },
} satisfies SceneModule;
