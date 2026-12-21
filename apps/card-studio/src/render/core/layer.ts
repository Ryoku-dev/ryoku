// One layer of a plane as ryoku/hub/quickshell/studio/editor/LayerItem.qml draws it, ported from
// 0ed936273 (unchanged at origin/unstable-dev 3dd4b8264): the body (the layer's picture, text or
// path) is rasterised once per content and texel step, and each frame draws up to three pieces
// of it through the pose: the shadow, the outline ring and the tone. Blurs are kept with the
// body, so a moving layer costs three quads. All sizes are plane pixels at the bake size.
import * as Motion from "@hub/studio/editor/Motion.js";
import * as Morph from "@hub/studio/editor/Morph.js";
import * as Pen from "@hub/studio/editor/Pen.js";
import * as THREE from "three";
import type { Layer, Project } from "../../shared/project.ts";
import { layerPose, type Pose } from "../../shared/studio/pose.ts";
import { target } from "./context.ts";
import { blur, type Box, mesh, pass, pieceMaterial, type UvBox, uvBox } from "./effect.ts";
import { drawCurved, drawPath, drawText, fontReady, morphMatch, picture, texels, typeface, vector } from "./raster.ts";
import type { RenderContext } from "./types.ts";

interface Raster { key: string; canvas: HTMLCanvasElement; texture: THREE.CanvasTexture; rect: Box }
interface Blurred { key: string; out: THREE.WebGLRenderTarget; rect: Box }
/** What a layer keeps between frames; its mirror copy shares it. */
export interface Kept {
  body?: Raster; mask?: Raster; shadow?: Blurred; tone?: Blurred; flat?: THREE.WebGLRenderTarget;
  pieces: THREE.Mesh[][]; // shadow, outline and tone, for the layer and for its mirror copy
}

/** One plane at one moment. */
export interface Frame {
  ctx: RenderContext; projectId: string; project: Project;
  width: number; height: number; // the plane at its bake size
  sx: number; sy: number;        // target pixels per plane pixel
  seconds: number; loop: number;
  parts: Readonly<Record<string, Layer>>;
  waiting: boolean;              // something this frame needs has not loaded yet
  uses: Set<string>;             // the loads this frame asked for (hold in raster.ts)
}

export function disposeKept(kept: Kept): void {
  kept.body?.texture.dispose();
  kept.mask?.texture.dispose();
  kept.shadow?.out.dispose();
  kept.tone?.out.dispose();
  kept.flat?.dispose();
  for (const set of kept.pieces) for (const m of set) (m.material as THREE.Material).dispose();
}

const rgb = (hex: string | undefined): [number, number, number] => {
  const n = parseInt(/^#([0-9a-fA-F]{6})$/.exec(hex ?? "")?.[1] ?? "000000", 16);
  return [(n >> 16 & 255) / 255, (n >> 8 & 255) / 255, (n & 255) / 255];
};
const clamp01 = (v: number) => Math.max(0, Math.min(1, v));
const grow = (r: Box, by: number): Box => ({ x: r.x - by, y: r.y - by, width: r.width + 2 * by, height: r.height + 2 * by });
const MAX_SIDE = 4096;

/** The canvas of a box (and `pad` around it) at `tw` x `th` texels for the box. It starts at the
 *  silhouette's top left, as Qt's ShaderEffectSource does, so a layer that fills the plane keeps
 *  its edge pixels whole; the pieces read nothing outside it (inside() in effect.ts). */
export function rasterSize(w: number, h: number, pad: number, tw: number, th: number) {
  const kx = tw / w, ky = th / h;
  const width = Math.min(MAX_SIDE, Math.ceil((w + 2 * pad) * kx)), height = Math.min(MAX_SIDE, Math.ceil((h + 2 * pad) * ky));
  return { width, height, kx, ky, rect: { x: -pad, y: -pad, width: width / kx, height: height / ky } };
}

// the box's canvas, redrawn only on a new key
function raster(old: Raster | undefined, key: string, w: number, h: number, pad: number, tw: number, th: number,
  paint: (c: CanvasRenderingContext2D) => void): Raster {
  if (old?.key === key) return old;
  const { width: cw, height: ch, kx, ky, rect } = rasterSize(w, h, pad, tw, th);
  const canvas = old?.canvas ?? document.createElement("canvas");
  let texture = old?.texture;
  if (!texture || canvas.width !== cw || canvas.height !== ch) {
    // WebGL2 textures keep the size they were made with
    texture?.dispose();
    canvas.width = cw;
    canvas.height = ch;
    texture = new THREE.CanvasTexture(canvas);
    texture.premultiplyAlpha = true;
  }
  const c = canvas.getContext("2d")!;
  c.setTransform(1, 0, 0, 1, 0, 0);
  c.clearRect(0, 0, cw, ch);
  c.setTransform(kx, 0, 0, ky, pad * kx, pad * ky);
  paint(c);
  texture.needsUpdate = true;
  return { key, canvas, texture, rect };
}

// Pen.scaled rewrites every number of a path and the key below glues it to the rest: a still path
// at a size does both once, not at every frame (56 path layers were 6 % of a core at 165 Hz)
const scaledPaths = new Map<string, string>();
function scaledPath(path: string, w: number, h: number): string {
  const key = `${w}x${h} ${path}`;
  let data = scaledPaths.get(key);
  if (data === undefined) {
    if (scaledPaths.size >= 512) scaledPaths.clear();
    scaledPaths.set(key, data = Pen.scaled(path, w, h));
  }
  return data;
}
const pathKeys = new WeakMap<Kept, { data: string; lineWidth: number; size: string; key: string }>();

/** The layer's body (LayerItem's `body` Item), or null when it draws nothing. */
function body(f: Frame, layer: Layer, motion: Motion.Offset, pose: Pose, pad: number, lineWidth: number, kept: Kept): Raster | null {
  const { w, h } = pose;
  const tw = texels(w * f.sx), th = texels(h * f.sy);
  const size = `${tw}x${th}`;
  const landed = f.ctx.invalidate;
  const draw = (key: string, paint: (c: CanvasRenderingContext2D) => void) => raster(kept.body, key, w, h, pad, tw, th, paint);
  const picturePaint = (source: CanvasImageSource, smooth: boolean, background: string | null = null) => (c: CanvasRenderingContext2D) => {
    if (background) {
      c.fillStyle = background;
      c.fillRect(0, 0, w, h);
    }
    c.imageSmoothingEnabled = smooth;
    c.imageSmoothingQuality = "high";
    c.drawImage(source, 0, 0, w, h);
  };
  switch (layer.kind) {
    case "shape":
    case "icon":
    case "image": {
      const vectorPicture = layer.kind !== "image" || /\.svg$/.test(layer.src || "");
      if (!layer.src) return null;
      const url = layer.kind === "image" ? f.ctx.assetUrl(f.projectId, layer.src) : f.ctx.libraryUrl(layer.src);
      if (vectorPicture) {
        const svg = vector(url, landed, f.uses);
        if (svg.state === "loading") f.waiting = true;
        if (!svg.value) return null;
        return draw(`vector ${url} ${size}`, picturePaint(svg.value, true));
      }
      const info = f.project.assets?.[layer.src] ?? null;
      const pic = picture(url, !!info && info.frames > 1, landed, f.uses);
      if (pic.state === "loading") f.waiting = true;
      if (!pic.value) return null;
      const index = pic.value.frames > 1 ? (info ? Motion.assetFrame(info, f.seconds) : 0) % pic.value.frames : 0;
      const frame = pic.value.frame(index);
      if (!frame) {
        // the frame decodes, or never will; the last one stays up
        if (!pic.value.broken) f.waiting = true;
        return kept.body ?? null;
      }
      return draw(`picture ${url} ${index} ${size} ${layer.pixelPerfect === true}`, picturePaint(frame, layer.pixelPerfect !== true, pic.value.background));
    }
    case "text": {
      if (!layer.text) return null;
      const face = typeface(layer, f.ctx.style);
      if (!fontReady(face, landed)) {
        f.waiting = true;
        return null;
      }
      const look = JSON.stringify([layer.text, face, layer.color, layer.align, layer.spacing, layer.textPath]);
      return draw(`text ${look} ${w}x${h} ${size}`, c => (layer.textPath ? drawCurved : drawText)(c, layer, face, w, h));
    }
    case "path": {
      // MorphContours: the points matched once per pair of paths, the frame drawn per moment
      const match = layer.pathTo && motion.morph !== undefined ? morphMatch(layer.path ?? "", layer.pathTo) : null;
      const data = match ? Morph.frame(match, motion.morph || 0, w, h) : scaledPath(layer.path ?? "", w, h);
      if (!data) return null;
      // the same string again, so the raster's key check is a pointer compare
      let known = pathKeys.get(kept);
      if (known?.data !== data || known.lineWidth !== lineWidth || known.size !== size)
        pathKeys.set(kept, known = { data, lineWidth, size, key: `path ${data} ${lineWidth} ${size}` });
      return draw(known.key, c => drawPath(c, data, lineWidth));
    }
    default: // qml: the reader's own QML runs on this machine only; the card badges it
      return null;
  }
}

/** The mask picture over the box (LayerItem's maskLoader), or null while it loads. */
function mask(f: Frame, layer: Layer, pose: Pose, kept: Kept): Raster | null {
  const url = f.ctx.libraryUrl(layer.mask!);
  const svg = vector(url, f.ctx.invalidate, f.uses);
  if (svg.state === "loading") f.waiting = true;
  if (!svg.value) return null;
  const tw = texels(pose.w * f.sx), th = texels(pose.h * f.sy);
  const image = svg.value;
  return raster(kept.mask, `mask ${url} ${tw}x${th}`, pose.w, pose.h, 0, tw, th, c => c.drawImage(image, 0, 0, pose.w, pose.h));
}

// the matrix that takes the unit square onto `rect` (box pixels) through the pose, the mirror
// and the plane, to clip space
function place(f: Frame, pose: Pose, mirrored: boolean, rect: Box, into: THREE.Matrix3): void {
  const rx = rect.x - pose.w / 2, ry = rect.y - pose.h / 2;
  const mx = (mirrored ? -2 : 2) / f.width, my = -2 / f.height;
  into.set(
    mx * pose.a11 * rect.width, mx * pose.a12 * rect.height, mx * (pose.cx + pose.a11 * rx + pose.a12 * ry) + (mirrored ? 1 : -1),
    my * pose.a21 * rect.width, my * pose.a22 * rect.height, my * (pose.cy + pose.a21 * rx + pose.a22 * ry) + 1,
    0, 0, 1);
}

interface Look {
  source?: { texture: THREE.Texture; box: UvBox };
  gradient?: { kind: number; box: [number, number, number, number]; from: [number, number]; to: [number, number]; a: string; b: string };
  colorize?: string;
  brightness?: number; contrast?: number; saturation?: number;
  mask?: { texture: THREE.Texture; box: UvBox };
  taps?: Float32Array; // copy offsets in the drawn rect's uv
  opacity: number;
}
function paint(material: THREE.ShaderMaterial, look: Look): void {
  const u = material.uniforms;
  u.source.value = look.source?.texture ?? null;
  (u.sourceBox.value as THREE.Vector4).fromArray(look.source?.box ?? [0, 0, 0, 0]);
  const g = look.gradient;
  u.gradient.value = g?.kind ?? 0;
  if (g) {
    (u.gradientBox.value as THREE.Vector4).fromArray(g.box);
    (u.from.value as THREE.Vector2).fromArray(g.from);
    (u.to.value as THREE.Vector2).fromArray(g.to);
    (u.colorA.value as THREE.Vector4).set(...rgb(g.a), 1);
    (u.colorB.value as THREE.Vector4).set(...rgb(g.b), 1);
  }
  const [r, g2, b] = look.colorize ? rgb(look.colorize) : [0, 0, 0];
  (u.colorization.value as THREE.Vector4).set(r, g2, b, look.colorize ? 1 : 0);
  u.brightness.value = look.brightness ?? 0;
  u.contrast.value = look.contrast ?? 0;
  u.saturation.value = look.saturation ?? 0;
  u.maskMode.value = look.mask ? 1 : 0;
  u.mask.value = look.mask?.texture ?? null;
  (u.maskBox.value as THREE.Vector4).fromArray(look.mask?.box ?? [0, 0, 0, 0]);
  u.taps.value = look.taps ? look.taps.length / 2 : 0;
  if (look.taps) (u.offsets.value as Float32Array).set(look.taps);
  u.opacity.value = look.opacity;
}

/** LayerItem's outline Repeater: `around` copies per ring, up to three rings out to `width`. */
export function outlineOffsets(width: number): { x: number; y: number }[] {
  const around = Math.min(24, Math.max(8, Math.ceil(2 * Math.PI * width / 4)));
  const rings = Math.min(3, Math.max(1, Math.ceil(width / 6)));
  const out = [];
  for (let i = 0; i < around * rings; i++) {
    const ring = Math.floor(i / around) + 1;
    const angle = (i % around) * 2 * Math.PI / around + ring * 0.5;
    out.push({ x: Math.cos(angle) * width * ring / rings, y: Math.sin(angle) * width * ring / rings });
  }
  return out;
}

// a blur of `source` over `rect`, kept until its key changes
function blurred(f: Frame, old: Blurred | undefined, key: string, source: THREE.Texture, box: UvBox, rect: Box,
  multiplier: number, amount: number): Blurred {
  if (old?.key === key) return old;
  const padding = Math.trunc(64 * (1 + multiplier));
  const outer = grow(rect, padding);
  const w = Math.min(MAX_SIDE, Math.ceil(outer.width)), h = Math.min(MAX_SIDE, Math.ceil(outer.height));
  const out = old?.out ?? target(w, h);
  if (out.width !== w || out.height !== h) out.setSize(w, h);
  blur(f.ctx.renderer, source, box, rect, multiplier, amount, out);
  return { key, out, rect: outer };
}

const flatPiece = pieceMaterial();
const NONE: UvBox = [0, 1, 1, -1]; // a texture that covers the drawn rect exactly

/** Adds the layer's pieces for this frame to `out`, bottom first. */
export function drawLayer(f: Frame, layer: Layer, mirrored: boolean, kept: Kept, out: THREE.Mesh[]): void {
  const motion = Motion.at(layer, f.seconds, f.loop);
  const pose = layerPose(layer, f.parts, f.width, f.height, f.seconds, f.loop);
  const lineWidth = layer.kind === "path" && (layer.stroke ?? 0) > 0 ? layer.stroke! * f.width / 1000 : 0;
  const pad = Math.ceil(lineWidth / 2);
  const tinted = layer.kind === "shape" || layer.kind === "icon" || layer.kind === "path" || (layer.kind === "image" && !!layer.color);
  const masked = (layer.kind === "image" || layer.kind === "qml") && !!layer.mask;
  const fill = layer.fill && !masked && (tinted || layer.kind === "text") ? layer.fill : null;
  const outlineWidth = layer.outline ? layer.outline.width * Math.min(pose.w, pose.h) : 0;
  const opacity = clamp01(layer.opacity * motion.opacity);

  const shape = body(f, layer, motion, pose, pad, lineWidth, kept);
  if (shape) kept.body = shape;
  const cover = masked ? mask(f, layer, pose, kept) : null;
  if (cover) kept.mask = cover;
  if (!shape || (masked && !cover) || opacity <= 0) return;

  // the silhouette: the body's rect and the line's reach around it
  const sil: Box = { x: -pad, y: -pad, width: pose.w + 2 * pad, height: pose.h + 2 * pad };
  const silhouette = (rect: Box) => ({ texture: shape.texture, box: uvBox(rect, shape.rect) });
  const masking = (rect: Box) => cover ? { texture: cover.texture, box: uvBox(rect, cover.rect) } : undefined;
  const set = kept.pieces[mirrored ? 1 : 0] ??= [mesh(pieceMaterial()), mesh(pieceMaterial()), mesh(pieceMaterial())];
  const draw = (piece: THREE.Mesh, rect: Box, look: Look) => {
    const material = piece.material as THREE.ShaderMaterial;
    place(f, pose, mirrored, rect, material.uniforms.place.value as THREE.Matrix3);
    paint(material, look);
    out.push(piece);
  };

  const shadow = layer.shadow;
  if (shadow && shadow.strength > 0) {
    const dx = shadow.x * pose.h, dy = shadow.y * pose.h;
    const look = { colorize: shadow.color, brightness: 1, opacity: clamp01(shadow.strength) * opacity };
    if (shadow.blur > 0) {
      kept.shadow = blurred(f, kept.shadow, `${shape.key} ${sil.width}x${sil.height} ${shadow.blur}`,
        shape.texture, uvBox(sil, shape.rect), sil, 1, shadow.blur);
      const r = kept.shadow.rect;
      draw(set[0], { ...r, x: r.x + dx, y: r.y + dy }, { ...look, source: { texture: kept.shadow.out.texture, box: NONE }, mask: masking(r) });
    } else {
      draw(set[0], { ...sil, x: sil.x + dx, y: sil.y + dy }, { ...look, source: silhouette(sil), mask: masking(sil) });
    }
  }

  if (outlineWidth > 0) {
    const ring = grow(sil, outlineWidth);
    const taps = new Float32Array(outlineOffsets(outlineWidth).flatMap(o => [o.x / ring.width, o.y / ring.height]));
    draw(set[1], ring, { colorize: layer.outline.color, source: silhouette(ring), mask: masking(ring), taps, opacity });
  }

  // the tone: the silhouette, or the fill's gradient through it, tinted and adjusted
  const adjust = layer.adjust;
  const tone = (rect: Box, alpha: number): Look => {
    let gradient: Look["gradient"];
    if (fill) {
      const turn = fill.angle * Math.PI / 180;
      const reach = (Math.abs(Math.cos(turn)) * sil.width + Math.abs(Math.sin(turn)) * sil.height) / 2;
      const cx = sil.width / 2, cy = sil.height / 2;
      const radial = fill.kind === "radial";
      gradient = {
        kind: radial ? 2 : 1, box: [rect.x - sil.x, rect.y - sil.y, rect.width, rect.height], a: layer.color, b: fill.color,
        from: radial ? [cx, cy] : [cx - Math.cos(turn) * reach, cy - Math.sin(turn) * reach],
        to: radial ? [Math.max(sil.width, sil.height) / 2, 0] : [cx + Math.cos(turn) * reach, cy + Math.sin(turn) * reach],
      };
    }
    return {
      source: fill ? undefined : silhouette(rect), gradient,
      mask: masked ? masking(rect) : fill ? silhouette(rect) : undefined,
      colorize: tinted && !fill ? layer.color : undefined,
      brightness: adjust?.brightness, contrast: adjust?.contrast, saturation: adjust?.saturation,
      opacity: alpha,
    };
  };
  if (adjust && adjust.blur > 0) {
    // layer.enabled with a blurring MultiEffect: the tone flat, then blurred as a whole
    const key = `${shape.key} ${cover?.key} ${sil.width}x${sil.height} ${JSON.stringify([fill, layer.color, adjust])}`;
    if (kept.tone?.key !== key) {
      const w = Math.min(MAX_SIDE, Math.ceil(sil.width)), h = Math.min(MAX_SIDE, Math.ceil(sil.height));
      kept.flat ??= target(w, h);
      if (kept.flat.width !== w || kept.flat.height !== h) kept.flat.setSize(w, h);
      paint(flatPiece, tone(sil, 1));
      pass(f.ctx.renderer, flatPiece, kept.flat);
    }
    kept.tone = blurred(f, kept.tone, key, kept.flat!.texture, NONE, sil, 0, adjust.blur);
    draw(set[2], kept.tone.rect, { source: { texture: kept.tone.out.texture, box: NONE }, opacity });
  } else {
    draw(set[2], sil, tone(sil, opacity));
  }
}
