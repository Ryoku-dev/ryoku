// #/harness/fx/<id>?<params>: one pass over a grey checker. Every query value but w and h reaches
// the pass under its name: numbers, "a,b,..." as number lists (vector2d, rect), else text (colours).
// Stub until the effects (WP9) fill it. _demo, a premultiplied invert, shows the reserved keys.
import * as THREE from "three";
import { blit } from "../core/context.ts";
import type { PassModule, RenderContext } from "../core/types.ts";
import { passes } from "./registry.ts";

// 8 by 8 cells of two greys
function pattern(): THREE.Texture {
  const size = 64;
  const data = new Uint8Array(size * size * 4);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const grey = ((x >> 3) ^ (y >> 3)) & 1 ? 200 : 90;
      data.set([grey, grey, grey, 255], (y * size + x) * 4);
    }
  }
  const texture = new THREE.DataTexture(data, size, size);
  texture.needsUpdate = true;
  return texture;
}

function value(text: string): unknown {
  const numbers = text.split(",").map(Number);
  if (text.trim() === "" || !numbers.every(Number.isFinite)) return text;
  return numbers.length === 1 ? numbers[0] : numbers;
}

const demo: PassModule = {
  id: "_demo",
  create(ctx) {
    const material = new THREE.ShaderMaterial({
      uniforms: { source: { value: null }, qt_Opacity: { value: 1 }, rect: { value: new THREE.Vector4() }, target: { value: new THREE.Vector2() } },
      // rect is in target pixels from the top left
      vertexShader: `uniform vec4 rect; uniform vec2 target; varying vec2 at;
        void main() {
          at = uv;
          vec2 p = (rect.xy + vec2(uv.x, 1.0 - uv.y) * rect.zw) / target;
          gl_Position = vec4(p.x * 2.0 - 1.0, 1.0 - p.y * 2.0, 0.0, 1.0);
        }`,
      fragmentShader: `uniform sampler2D source; uniform float qt_Opacity; varying vec2 at;
        void main() { vec4 c = texture2D(source, at); gl_FragColor = vec4(c.a - c.rgb, c.a) * qt_Opacity; }`,
      blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneMinusSrcAlphaFactor,
      transparent: true, depthTest: false, depthWrite: false,
    });
    const scene = new THREE.Scene().add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), material));
    const camera = new THREE.Camera();
    const pixels = new THREE.Vector2();
    return {
      render(input, params, out) {
        const { width, height } = out ?? ctx.renderer.getDrawingBufferSize(pixels);
        const [x, y, w, h] = (params.rect as number[] | undefined) ?? [0, 0, width, height];
        material.uniforms.source.value = input;
        material.uniforms.qt_Opacity.value = params.opacity ?? 1;
        material.uniforms.rect.value.set(x, y, w, h);
        material.uniforms.target.value.set(width, height);
        material.blending = params.blend === "replace" ? THREE.NoBlending : THREE.CustomBlending;
        ctx.renderer.setRenderTarget(out);
        ctx.renderer.render(scene, camera);
      },
      dispose() { material.dispose(); },
    };
  },
};

export async function harnessFx(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const pass = passes[name] ?? (name === demo.id ? demo : null);
  if (!pass) throw new Error(`There is no pass ${name}.`);
  const params = Object.fromEntries([...query].filter(([key]) => key !== "w" && key !== "h").map(([key, text]) => [key, value(text)]));
  const input = pattern();
  ctx.renderer.setRenderTarget(null);
  ctx.renderer.setClearColor(0x000000, 0);
  ctx.renderer.clear();
  blit(ctx.renderer, input);
  pass.create(ctx).render(input, params, null);
}
