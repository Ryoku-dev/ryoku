// Premultiplied card surfaces. The same quad places pictures, clipped
// plane textures, atlas tiles and the final turn about the paper's centre.
import * as THREE from "three";
import type { PassModule, Rect, RenderContext } from "../core/types.ts";
import { passes } from "../fx/registry.ts";
import { card, rect } from "./geometry.ts";
import type { Pen } from "./drawing.ts";

type Surface = THREE.WebGLRenderTarget;
type Layer = { pen: Pen; texture: THREE.CanvasTexture; key: string };
const whole = rect(0, 0, 1, 1);

export function painter(ctx: RenderContext) {
  const { renderer } = ctx;
  const used = new Map<string, ReturnType<PassModule["create"]>>();
  const targets = new Map<string, Surface>();
  const layers = new Map<string, Layer>();
  const pixels = new THREE.Vector2();
  const camera = new THREE.Camera();
  const shader = new THREE.ShaderMaterial({
    uniforms: {
      image: { value: null as THREE.Texture | null }, box: { value: new THREE.Vector4() }, crop: { value: new THREE.Vector4() },
      extent: { value: new THREE.Vector2() }, angle: { value: new THREE.Vector2() }, adjust: { value: new THREE.Vector3() },
      tint: { value: new THREE.Vector4() }, turn: { value: 0 }, opacity: { value: 1 },
    },
    vertexShader: `
      uniform vec4 box, crop;
      uniform vec2 extent, angle;
      uniform float turn;
      varying vec2 tex;
      void main() {
        vec2 xy = vec2(uv.x, 1. - uv.y);
        tex = crop.xy + xy * crop.zw;
        tex.y = 1. - tex.y;
        vec2 local = mat2(cos(turn), sin(turn), -sin(turn), cos(turn)) * (box.zw * (xy - .5));
        vec2 at = (box.xy + box.zw * .5 + local) / extent - .5;
        vec2 p = at * extent;
        float z = -sin(angle.x) * p.x;
        p.x *= cos(angle.x);
        float y = cos(angle.y) * p.y - sin(angle.y) * z;
        z = sin(angle.y) * p.y + cos(angle.y) * z;
        gl_Position = vec4(2. * vec2(p.x,-y) / extent, 0., 1. - z / 1024.);
      }`,
    fragmentShader: `
      uniform sampler2D image;
      uniform vec3 adjust;
      uniform vec4 tint;
      uniform float opacity;
      varying vec2 tex;
      void main() {
        vec4 col = texture2D(image, tex);
        if (tint.w > 0.) col.rgb = tint.rgb * col.a;
        vec3 mid = vec3(.5 * col.a);
        vec3 rgb = (col.rgb - mid) * (1. + adjust.y) + mid + adjust.x * col.a;
        float grey = dot(rgb, vec3(.299,.587,.114));
        gl_FragColor = vec4(clamp(mix(vec3(grey), rgb, 1. + adjust.z), 0., col.a), col.a) * opacity;
      }`,
    blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneMinusSrcAlphaFactor,
    transparent: true, depthTest: false, depthWrite: false, side: THREE.DoubleSide,
  });
  const mesh = new THREE.Mesh(new THREE.PlaneGeometry(2, 2), shader);
  const scene = new THREE.Scene().add(mesh);
  let fonts = false, disposed = false;
  void Promise.allSettled(['400 13px Geologica', '700 42px Geologica', '400 12px "Martian Mono"', '700 12px "Martian Mono"']
    .map(font => document.fonts.load(font))).then(() => {
      if (!disposed) { fonts = true; ctx.invalidate(); }
    });

  function begin(out: Surface | null) {
    if (out) pixels.set(out.width, out.height);
    else renderer.getDrawingBufferSize(pixels);
  }
  function clear(out: Surface | null) {
    renderer.setRenderTarget(out);
    renderer.setClearColor(0, 0);
    renderer.clear();
  }
  function target(id: string, width = pixels.x, height = pixels.y) {
    let out = targets.get(id);
    if (!out) {
      out = new THREE.WebGLRenderTarget(width, height, { depthBuffer: false });
      targets.set(id, out);
    }
    out.setSize(width, height);
    clear(out);
    return out;
  }
  function draw(texture: THREE.Texture, out: Surface | null, box = card, crop = whole,
    options: { angle?: [number, number]; adjust?: [number, number, number]; ink?: string; extent?: Rect; opacity?: number; turn?: number } = {}) {
    const u = shader.uniforms, extent = options.extent ?? card;
    u.image.value = texture;
    u.extent.value.set(extent.width, extent.height);
    u.box.value.set(box.x, box.y, box.width, box.height);
    u.crop.value.set(crop.x, crop.y, crop.width, crop.height);
    u.angle.value.set(...(options.angle ?? [0, 0] as const));
    u.adjust.value.set(...(options.adjust ?? [0, 0, 0] as const));
    u.opacity.value = options.opacity ?? 1;
    u.turn.value = options.turn ?? 0;
    if (options.ink) {
      // three reads no alpha digits, and a colour it cannot read turns white
      const c = new THREE.Color(/^#[0-9a-f]{8}$/i.test(options.ink) ? options.ink.slice(0, 7) : options.ink).convertLinearToSRGB();
      u.tint.value.set(c.r, c.g, c.b, 1);
    } else u.tint.value.set(0, 0, 0, 0);
    renderer.setRenderTarget(out);
    renderer.render(scene, camera);
  }
  function canvas(id: string, key: string, box: Rect, paint: (p: Pen) => void, fixedScale?: number) {
    // drawn at the size shown, so nothing is shrunk without mipmaps
    const scale = fixedScale ?? Math.min(2, pixels.x / card.width);
    const w = Math.max(1, Math.round(box.width * scale)), h = Math.max(1, Math.round(box.height * scale));
    let entry = layers.get(id);
    if (!entry) {
      const pen = document.createElement("canvas").getContext("2d")!;
      const texture = new THREE.CanvasTexture(pen.canvas);
      texture.premultiplyAlpha = true;
      texture.generateMipmaps = false;
      texture.minFilter = THREE.LinearFilter;
      entry = { pen, texture, key: "" };
      layers.set(id, entry);
    }
    const cache = [w, h, fonts, document.documentElement.lang, document.documentElement.dir, ctx.style, key].join("|");
    if (cache !== entry.key) {
      const p = entry.pen;
      // three keeps a texture's first size, so a canvas of a new size needs new storage
      if (p.canvas.width !== w || p.canvas.height !== h) {
        entry.texture.dispose();
        p.canvas.width = w; p.canvas.height = h;
      } else p.reset();
      p.scale(w / box.width, h / box.height);
      p.translate(-box.x, -box.y);
      paint(p);
      entry.texture.needsUpdate = true;
      entry.key = cache;
    }
    return entry.texture;
  }
  function pass(id: string, out: Surface, box: Rect, params: Record<string, unknown>, input: THREE.Texture | null = null) {
    if (!passes[id]) return false;
    const effect = used.get(id) ?? passes[id].create(ctx);
    used.set(id, effect);
    const x = out.width / card.width, y = out.height / card.height;
    effect.render(input, { size: [box.width, box.height], rect: [box.x * x, box.y * y, box.width * x, box.height * y], ...params }, out);
    return true;
  }
  return {
    begin, pixels, clear, target, draw, canvas, pass, ready: () => fonts,
    dispose() {
      disposed = true;
      mesh.geometry.dispose(); shader.dispose();
      for (const layer of layers.values()) layer.texture.dispose();
      for (const target of targets.values()) target.dispose();
      for (const effect of used.values()) effect.dispose();
    },
  };
}
export type Painter = ReturnType<typeof painter>;
