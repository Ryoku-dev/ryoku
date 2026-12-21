// One Qt ShaderEffect as a WebGL2 pass (PassModule in core/types.ts). The fragment shader is a hand
// port of the Hub's .frag that keeps its uniform names, so a param reaches the uniform of its name:
// a CSS colour premultiplied (Qt premultiplies a color it hands a shader), [x, y] and [x, y, z, w] as
// vectors, a texture as a sampler. Unset uniforms are zero, as an unset QML property is; a value of
// another shape fails the draw, where a zero would quietly drop a tilt or a colour from the card.
import * as THREE from "three";
import type { PassModule } from "../core/types.ts";

interface Options {
  input?: string; // the sampler `input` binds (default source)
}

// qt_TexCoord0 runs from the item's top left, as Qt's default vertex shader gives it
const VERTEX = `precision highp float;
in vec3 position;
in vec2 uv;
uniform vec4 qt_Rect;
uniform vec2 qt_Target;
out vec2 qt_TexCoord0;
void main() {
  qt_TexCoord0 = vec2(uv.x, 1.0 - uv.y);
  vec2 p = (qt_Rect.xy + qt_TexCoord0 * qt_Rect.zw) / qt_Target;
  gl_Position = vec4(p.x * 2.0 - 1.0, 1.0 - p.y * 2.0, 0.0, 1.0);
}`;

// Qt's own quad for a ShaderEffect (QQuickGridMesh at 1 x 1): its two triangles, split from top
// left to bottom right, so a value that lands exactly on a boundary, such as floor() of a pixel's
// position, rounds as it does in the Hub
const quad = new THREE.BufferGeometry()
  .setAttribute("position", new THREE.Float32BufferAttribute([-1, 1, 0, 1, 1, 0, -1, -1, 0, 1, -1, 0], 3))
  .setAttribute("uv", new THREE.Float32BufferAttribute([0, 1, 1, 1, 0, 0, 1, 0], 2))
  .setIndex([0, 2, 3, 0, 3, 1]);
const camera = new THREE.Camera();
const pixels = new THREE.Vector2();

// Any CSS colour the page can paint, read back once from a 1 x 1 canvas; null for anything else
let probe: OffscreenCanvasRenderingContext2D | null = null;
const colours = new Map<string, number[]>();
function premultiplied(css: string): number[] | null {
  let rgba = colours.get(css);
  if (!rgba) {
    if (!CSS.supports("color", css)) return null;
    probe ??= new OffscreenCanvas(1, 1).getContext("2d", { willReadFrequently: true })!;
    probe.clearRect(0, 0, 1, 1);
    probe.fillStyle = "#0000";
    probe.fillStyle = css;
    probe.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = probe.getImageData(0, 0, 1, 1).data;
    rgba = [r * a / 65025, g * a / 65025, b * a / 65025, a / 255];
    colours.set(css, rgba);
  }
  return rgba;
}

function zero(type: string): unknown {
  return type === "vec2" ? new THREE.Vector2() : type === "vec4" ? new THREE.Vector4() : type === "sampler2D" ? null : 0;
}

const SHAPES: Record<string, string> = { float: "a number", vec2: "[x, y]", vec4: "[x, y, z, w] or a CSS colour", sampler2D: "a texture" };

// undefined and null are unset: zero
function assign(id: string, name: string, uniform: THREE.IUniform, type: string, value: unknown): void {
  const wrong = () => new Error(`${id}: ${name} must be ${SHAPES[type]}`);
  if (type === "sampler2D") {
    if (value != null && !(value instanceof THREE.Texture)) throw wrong();
    uniform.value = value ?? null;
  } else if (type === "float") {
    if (value != null && !Number.isFinite(value)) throw wrong();
    uniform.value = value ?? 0;
  } else {
    const numbers = value == null ? [0, 0, 0, 0]
      : typeof value === "string" ? (type === "vec4" ? premultiplied(value) : null)
      : Array.isArray(value) && value.length === (type === "vec2" ? 2 : 4) && value.every(Number.isFinite) ? value : null;
    if (!numbers) throw wrong();
    (uniform.value as THREE.Vector2 | THREE.Vector4).fromArray(numbers);
  }
}

export function shaderPass(id: string, fragment: string, { input = "source" }: Options = {}): PassModule {
  const declared = [...fragment.matchAll(/^uniform\s+(\w+)\s+(\w+)\s*;/gm)].map(([, type, name]) => [name, type] as const);
  return {
    id,
    create(ctx) {
      const uniforms: Record<string, THREE.IUniform> = { qt_Rect: { value: new THREE.Vector4() }, qt_Target: { value: new THREE.Vector2() } };
      for (const [name, type] of declared) uniforms[name] = { value: zero(type) };
      const material = new THREE.RawShaderMaterial({
        name: id, glslVersion: THREE.GLSL3, vertexShader: VERTEX, fragmentShader: fragment, uniforms,
        // the output is premultiplied, as a ShaderEffect's is, and a mirrored rect still draws:
        // a ShaderEffect culls nothing unless told to
        blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneMinusSrcAlphaFactor,
        side: THREE.DoubleSide, depthTest: false, depthWrite: false,
      });
      const scene = new THREE.Scene().add(new THREE.Mesh(quad, material));
      return {
        render(texture, params, out) {
          const { width, height } = out ?? ctx.renderer.getDrawingBufferSize(pixels);
          const [x, y, w, h] = (params.rect as number[] | undefined) ?? [0, 0, width, height];
          const values: Record<string, unknown> = { ...params, qt_Opacity: params.opacity ?? 1, [input]: texture };
          for (const [name, type] of declared) assign(id, name, uniforms[name], type, values[name]);
          uniforms.qt_Rect.value.set(x, y, w, h);
          uniforms.qt_Target.value.set(width, height);
          material.blending = params.blend === "replace" ? THREE.NoBlending : THREE.CustomBlending;
          ctx.renderer.setRenderTarget(out);
          ctx.renderer.render(scene, camera);
        },
        dispose() { material.dispose(); },
      };
    },
  };
}
