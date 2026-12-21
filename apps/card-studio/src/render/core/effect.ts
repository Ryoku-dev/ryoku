// What LayerItem.qml asks of Qt Quick Effects' MultiEffect, on WebGL2: the colour steps of
// multieffect.frag (contrast, brightness, colorization, saturation, in that order), its
// smoothstep mask and its blur, a chain of half-size four-tap passes (bluritems.vert/frag)
// mixed by tent weights over a level of detail. The numbers follow qtdeclarative 6.12
// (src/effects/qquickmultieffect.cpp and data/shaders); the code is written here.
import * as THREE from "three";
import { target } from "./context.ts";

/** A rect in pixels, y down. */
export interface Box { x: number; y: number; width: number; height: number }
/** [x, y, sx, sy]: texture uv = (x + u * sx, y + v * sy) for u, v over a drawn rect, y down. */
export type UvBox = [number, number, number, number];

/** Where rect `drawn` falls in a texture that covers rect `texture` (both y down), for a
 *  texture whose first row is its top, as canvases upload and targets render here. */
export function uvBox(drawn: Box, texture: Box): UvBox {
  return [
    (drawn.x - texture.x) / texture.width, 1 - (drawn.y - texture.y) / texture.height,
    drawn.width / texture.width, -drawn.height / texture.height,
  ];
}

/** MultiEffect's smoothstep edges for its mask thresholds and spreads (updateMaskThresholdSpread). */
export function maskEdges(thresholdMin: number, spreadAtMin: number, thresholdMax = 1, spreadAtMax = 0): [number, number, number, number] {
  const c0 = 0.0001, c1 = 1 - c0;
  const t1 = thresholdMin + c0, s1 = spreadAtMin + 1, t2 = c1 - thresholdMax, s2 = spreadAtMax + 1;
  return [t1 * s1 - (s1 - c1), t1 * s1, t2 * s2 - (s2 - c1), t2 * s2];
}
// LayerItem masks with maskThresholdMin 0.5 and maskSpreadAtMin 1
export const LAYER_MASK = maskEdges(0.5, 1);

// LayerItem's blurs all use blurMax 64: padding 64 * (1 + multiplier) and five levels
const BLUR_MAX = 64;
const LEVELS = 5;

/** The weights of the source and the five levels for a blur of `amount` (calculateLod,
 *  blurWeight, getBlurWeights). */
export function blurWeights(amount: number): number[] {
  const lod = Math.sqrt(amount * BLUR_MAX / 64) * 1.2 - 0.2;
  const weights = [0.1, 0.3, 0.5, 0.7, 0.9, 1.1].map(at => Math.max(0, Math.min(1, 1 - Math.abs(lod - at) * 2)));
  const sum = weights.reduce((a, b) => a + b, 0);
  return weights.map(w => w / sum);
}

/** The padding a blurred item of `width` x `height` gains and its levels' sizes
 *  (updateSourcePadding, updateBlurItemSizes): the first half of the padded size rounded up to
 *  16, each next one half again. Offsets are the four taps' reach in uv. */
export function blurPlan(width: number, height: number, multiplier: number) {
  const padding = Math.trunc(BLUR_MAX * (1 + multiplier));
  const outer = { width: width + 2 * padding, height: height + 2 * padding };
  const levels: { width: number; height: number; offset: [number, number] }[] = [];
  let w = Math.ceil(outer.width / 16) * 8, h = Math.ceil(outer.height / 16) * 8;
  for (let i = 0; i < LEVELS; i++) {
    levels.push({ width: w, height: h, offset: [(1 + multiplier) / w, (1 + multiplier) / h] });
    w *= 0.5;
    h *= 0.5;
  }
  return { padding, outer, levels };
}

// ---- drawing ----

// a unit square, u and v from 0 to 1 with v down; `place` takes it to clip space
const UNIT = new THREE.BufferGeometry();
UNIT.setAttribute("position", new THREE.Float32BufferAttribute([0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 1, 0], 3));
UNIT.setIndex([0, 1, 2, 2, 1, 3]);
const VERTEX = `
uniform mat3 place;
varying vec2 vUv;
void main() {
  vUv = position.xy;
  gl_Position = vec4((place * vec3(position.xy, 1.0)).xy, 0.0, 1.0);
}`;
// the whole target, its top at the top
export const FILL = new THREE.Matrix3().set(2, 0, -1, 0, -2, 1, 0, 0, 1);

// mirrors, flips and the y-down fill turn quads over, so both faces draw
const premultipliedOver = {
  blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneMinusSrcAlphaFactor,
  transparent: true, depthTest: false, depthWrite: false, side: THREE.DoubleSide,
} as const;

export function material(fragmentShader: string, uniforms: Record<string, THREE.IUniform>, replace = false): THREE.ShaderMaterial {
  return new THREE.ShaderMaterial({
    vertexShader: VERTEX, fragmentShader,
    uniforms: { place: { value: new THREE.Matrix3() }, ...uniforms },
    ...premultipliedOver,
    ...(replace ? { blending: THREE.NoBlending } : {}),
  });
}
export function mesh(shader: THREE.ShaderMaterial): THREE.Mesh {
  const m = new THREE.Mesh(UNIT, shader);
  m.frustumCulled = false;
  return m;
}

const camera = new THREE.Camera();
const stage = new THREE.Scene();
const kept = new THREE.Color();
/** Makes `out` transparent, leaving the renderer's clear colour as it was. */
export function clear(renderer: THREE.WebGLRenderer, out: THREE.WebGLRenderTarget): void {
  renderer.getClearColor(kept);
  const alpha = renderer.getClearAlpha();
  renderer.setRenderTarget(out);
  renderer.setClearColor(0x000000, 0);
  renderer.clear();
  renderer.setClearColor(kept, alpha);
}
const one = mesh(new THREE.ShaderMaterial());
/** Draws one material over the whole of `out`. */
export function pass(renderer: THREE.WebGLRenderer, shader: THREE.ShaderMaterial, out: THREE.WebGLRenderTarget, fresh = true): void {
  (shader.uniforms.place.value as THREE.Matrix3).copy(FILL);
  one.material = shader;
  if (fresh) clear(renderer, out);
  drawAll(renderer, [one], out);
}
/** Draws a list of meshes in order onto `out`, as one render. */
export function drawAll(renderer: THREE.WebGLRenderer, meshes: THREE.Mesh[], out: THREE.WebGLRenderTarget | null): void {
  meshes.forEach((m, i) => { m.renderOrder = i; });
  // three.js logs an error for an add of nothing, as while a plane's pictures load
  if (meshes.length) stage.add(...meshes);
  renderer.setRenderTarget(out);
  renderer.render(stage, camera);
  if (meshes.length) stage.remove(...meshes);
}

// ---- the blur ----

// Outside a texture is nothing, as outside an item is in Qt. It samples first, so a mipmapped
// texture keeps its level of detail at the edge
const INSIDE = `
vec4 inside(sampler2D map, vec2 t) { return texture2D(map, t) * float(t == clamp(t, 0.0, 1.0)); }`;
// one level: four taps around each texel, the dither pattern of bluritems.vert
const LEVEL = material(`
uniform sampler2D source;
uniform vec4 box;
uniform vec2 offset;
varying vec2 vUv;${INSIDE}
vec4 at(vec2 uv) { return inside(source, box.xy + uv * box.zw); }
void main() {
  float d = 0.33;
  gl_FragColor = (at(vUv + vec2(offset.x, offset.y * d)) + at(vUv + vec2(offset.x * d, -offset.y))
    + at(vUv + vec2(-offset.x * d, offset.y)) + at(vUv + vec2(-offset.x, -offset.y * d))) / 4.0;
}`, { source: { value: null }, box: { value: new THREE.Vector4() }, offset: { value: new THREE.Vector2() } }, true);

// the source and the five levels by their weights, as multieffect.frag mixes them
const MIX = material(`
uniform sampler2D source;
uniform vec4 box;
uniform sampler2D level1, level2, level3, level4, level5;
uniform float weights[6];
varying vec2 vUv;${INSIDE}
void main() {
  vec2 t = vec2(vUv.x, 1.0 - vUv.y);
  gl_FragColor = inside(source, box.xy + vUv * box.zw) * weights[0]
    + texture2D(level1, t) * weights[1] + texture2D(level2, t) * weights[2] + texture2D(level3, t) * weights[3]
    + texture2D(level4, t) * weights[4] + texture2D(level5, t) * weights[5];
}`, {
  source: { value: null }, box: { value: new THREE.Vector4() },
  level1: { value: null }, level2: { value: null }, level3: { value: null }, level4: { value: null }, level5: { value: null },
  weights: { value: new Float32Array(6) },
}, true);

// the levels are scratch, reused by every blur
const scratch: THREE.WebGLRenderTarget[] = [];

/**
 * MultiEffect's blur of an item `size` big (in the item's own pixels), `amount` 0..1, with
 * `multiplier` its blurMultiplier. `source` covers the item through `box` (uv of the item's
 * rect), and is transparent outside it. Writes the padded result into `out` (any size; it
 * covers the item grown by the padding on every side) and answers the padding.
 */
export function blur(renderer: THREE.WebGLRenderer, source: THREE.Texture, box: UvBox, size: { width: number; height: number },
  multiplier: number, amount: number, out: THREE.WebGLRenderTarget): number {
  const plan = blurPlan(size.width, size.height, multiplier);
  // the source as seen over the padded rect
  const p = plan.padding;
  const padded: UvBox = [
    box[0] - p / size.width * box[2], box[1] - p / size.height * box[3],
    box[2] * plan.outer.width / size.width, box[3] * plan.outer.height / size.height,
  ];
  let from: THREE.Texture = source;
  let fromBox: UvBox = padded;
  plan.levels.forEach((level, i) => {
    const w = Math.max(1, Math.ceil(level.width)), h = Math.max(1, Math.ceil(level.height));
    scratch[i] ??= target(w, h);
    if (scratch[i].width !== w || scratch[i].height !== h) scratch[i].setSize(w, h);
    LEVEL.uniforms.source.value = from;
    (LEVEL.uniforms.box.value as THREE.Vector4).fromArray(fromBox);
    (LEVEL.uniforms.offset.value as THREE.Vector2).fromArray(level.offset);
    pass(renderer, LEVEL, scratch[i]);
    from = scratch[i].texture;
    fromBox = [0, 1, 1, -1];
  });
  MIX.uniforms.source.value = source;
  (MIX.uniforms.box.value as THREE.Vector4).fromArray(padded);
  for (let i = 0; i < LEVELS; i++) MIX.uniforms[`level${i + 1}`].value = scratch[i].texture;
  (MIX.uniforms.weights.value as Float32Array).set(blurWeights(amount));
  pass(renderer, MIX, out);
  return p;
}

// ---- the colour steps, the mask and the outline's ring, drawn through a layer's pose ----

/** MultiEffect's colour steps and mask for one drawn piece of a layer, with LayerItem's own
 *  extras: a gradient source (its fill Shape) and a ring of copies (its outline Repeater). */
export const PIECE = `
uniform sampler2D source;
uniform vec4 sourceBox;
uniform int gradient;      // 0 the source, 1 linear, 2 radial
uniform vec4 gradientBox;  // piece uv to the gradient's pixels
uniform vec2 from, to;     // linear: the ends; radial: the centre and (radius, 0)
uniform vec4 colorA, colorB;
uniform float contrast, brightness, saturation;
uniform vec4 colorization; // rgb, and alpha times the amount
uniform int maskMode;      // 0 none, 1 the mask's alpha
uniform sampler2D mask;
uniform vec4 maskBox;
uniform vec4 maskEdges;
uniform int taps;          // 0 one piece; else that many copies at offsets, each over the last
uniform vec2 offsets[72];
uniform float opacity;
varying vec2 vUv;${INSIDE}

vec4 shade(vec2 uv) {
  vec4 color;
  if (gradient == 0) {
    color = inside(source, sourceBox.xy + uv * sourceBox.zw);
  } else {
    vec2 p = gradientBox.xy + uv * gradientBox.zw;
    float t = gradient == 1
      ? clamp(dot(p - from, to - from) / max(1e-6, dot(to - from, to - from)), 0.0, 1.0)
      : clamp(length(p - from) / max(1e-6, to.x), 0.0, 1.0);
    color = mix(colorA, colorB, t);
  }
  color.rgb = (color.rgb - 0.5 * color.a) * (1.0 + contrast) + 0.5 * color.a;
  color.rgb += brightness * color.a;
  float gray = dot(color.rgb, vec3(0.299, 0.587, 0.114));
  color.rgb = gray * colorization.rgb * colorization.a + color.rgb * (1.0 - colorization.a);
  color.rgb = mix(vec3(gray), color.rgb, 1.0 + saturation);
  if (maskMode == 1) {
    float a = inside(mask, maskBox.xy + uv * maskBox.zw).a;
    color *= smoothstep(maskEdges.x, maskEdges.y, a) * smoothstep(maskEdges.z, maskEdges.w, 1.0 - a);
  }
  // a framebuffer keeps 0..1 of what each copy writes
  return clamp(color * opacity, 0.0, 1.0);
}

void main() {
  if (taps == 0) {
    gl_FragColor = shade(vUv);
    return;
  }
  vec4 sum = vec4(0.0);
  for (int i = 0; i < 72; i++) {
    if (i >= taps) break;
    vec4 c = shade(vUv - offsets[i]);
    sum = c + sum * (1.0 - c.a);
  }
  gl_FragColor = sum;
}`;

export function pieceMaterial(): THREE.ShaderMaterial {
  return material(PIECE, {
    source: { value: null }, sourceBox: { value: new THREE.Vector4() },
    gradient: { value: 0 }, gradientBox: { value: new THREE.Vector4() },
    from: { value: new THREE.Vector2() }, to: { value: new THREE.Vector2() },
    colorA: { value: new THREE.Vector4() }, colorB: { value: new THREE.Vector4() },
    contrast: { value: 0 }, brightness: { value: 0 }, saturation: { value: 0 },
    colorization: { value: new THREE.Vector4() },
    maskMode: { value: 0 }, mask: { value: null }, maskBox: { value: new THREE.Vector4() },
    maskEdges: { value: new THREE.Vector4(...LAYER_MASK) },
    taps: { value: 0 }, offsets: { value: new Float32Array(144) },
    opacity: { value: 1 },
  });
}
