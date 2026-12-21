// A gradient that proves the scene contract, the shared renderer and the harness end to end
// (#/harness/scene/_demo?t=&night=1). Not a preset a card can pick.
import * as THREE from "three";
import type { SceneModule } from "../../core/types.ts";

export default {
  preset: "_demo",
  create(ctx) {
    const target = new THREE.WebGLRenderTarget(1, 1);
    const material = new THREE.ShaderMaterial({
      uniforms: { seconds: { value: 0 }, night: { value: 0 } },
      vertexShader: "varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
      fragmentShader: `uniform float seconds; uniform float night; varying vec2 at;
        void main() {
          vec3 sky = mix(vec3(1.0, 0.48, 0.1), vec3(0.16, 0.2, 0.55), night);
          float wave = 0.5 + 0.5 * sin(seconds * 1.0472 + at.x * 6.2832);
          gl_FragColor = vec4(mix(vec3(0.06, 0.05, 0.08), sky, at.y * (0.7 + 0.3 * wave)), 1.0);
        }`,
    });
    const scene = new THREE.Scene();
    scene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), material));
    const camera = new THREE.Camera();
    return {
      ready: Promise.resolve(),
      update() {},
      resize(width, height) { target.setSize(width, height); },
      render(state) {
        material.uniforms.seconds.value = state.seconds;
        material.uniforms.night.value = state.night ? 1 : 0;
        ctx.renderer.setRenderTarget(target);
        ctx.renderer.render(scene, camera);
        ctx.renderer.setRenderTarget(null);
        return target.texture;
      },
      dispose() {
        target.dispose();
        material.dispose();
      },
    };
  },
} satisfies SceneModule;
