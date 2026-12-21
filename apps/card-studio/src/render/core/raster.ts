// What LayerItem.qml draws in a layer's box, on Canvas 2D: library and vector pictures, raster
// pictures (animated ones frame by frame through ImageDecoder), text and drawn paths. Ported
// from ryoku/hub/quickshell/studio/editor/{LayerItem,CurvedLetters,MorphContours}.qml at
// 0ed936273 (unchanged at origin/unstable-dev 3dd4b8264); the layouts run the Hub's own
// Lettering.js, Morph.js and Pen.js. Everything here is in the box's own pixels at the plane's
// bake size, the units Qt lays a layer out in; the canvas transform sets the resolution.
import * as Lettering from "@hub/studio/editor/Lettering.js";
import * as Morph from "@hub/studio/editor/Morph.js";
import type { Layer } from "../../shared/project.ts";
import type { Style } from "./types.ts";

/** LayerItem.texels: a vector is rasterised at twice its drawn size in steps of 64, 64 to 4096. */
export const texels = (px: number): number => Math.min(4096, Math.max(64, Math.ceil(px * 2 / 64) * 64));

// ---- loads, shared by every renderer in the window ----

// A load lives while a plane renderer holds it (the keys its last drawing of a plane added to
// `uses`) and RELEASED ms after, as Qt's pixmap cache keeps unused pictures a while: undo or a
// layer shown again does not load again. Then its pictures close and it is forgotten, so memory
// follows what the views show and a failed load is tried again when next asked for. Fonts stay.
export interface Load<T> { state: "loading" | "ready" | "failed"; value: T | null }
interface Entry extends Load<unknown> { holders: number; close(): void }
export const RELEASED = 5000;
const loads = new Map<string, Entry>();
function load<T>(key: string, make: () => Promise<T>, close: (value: T) => void, landed: () => void, uses?: Set<string>): Load<T> {
  uses?.add(key);
  let entry = loads.get(key);
  if (!entry) {
    const made: Entry = { state: "loading", value: null, holders: 0, close: () => undefined };
    loads.set(key, entry = made);
    make().then(value => {
      // nobody held it by the time it came
      if (loads.get(key) !== made) return close(value);
      made.state = "ready";
      made.value = value;
      made.close = () => close(value);
    }, () => { made.state = "failed"; }).finally(landed);
  }
  return entry as Load<T>;
}

/** Moves a renderer's hold from the loads in `before` to the ones in `now`. */
export function hold(now: ReadonlySet<string>, before: ReadonlySet<string>): void {
  for (const key of now) {
    const entry = loads.get(key);
    if (entry && !before.has(key)) entry.holders++;
  }
  for (const key of before) {
    const entry = loads.get(key);
    if (now.has(key) || !entry || --entry.holders > 0) continue;
    setTimeout(() => {
      if (entry.holders > 0 || loads.get(key) !== entry) return;
      loads.delete(key);
      entry.close();
    }, RELEASED);
  }
}

// Qt fills the size it asks its SVG reader for with the whole view box, aspect or not, so the
// picture is stretched to the box; an <img> keeps the aspect unless told not to.
async function svgImage(url: string): Promise<HTMLImageElement> {
  const response = await fetch(url);
  if (!response.ok) throw new Error(`${url}: ${response.status}`);
  const doc = new DOMParser().parseFromString(await response.text(), "image/svg+xml");
  const svg = doc.documentElement;
  if (svg.localName !== "svg") throw new Error(`${url} is not an SVG`);
  const box = (svg.getAttribute("viewBox") ?? "").split(/[\s,]+/).map(Number);
  const [w, h] = box.length === 4 && box[2] > 0 && box[3] > 0 ? [box[2], box[3]]
    : [parseFloat(svg.getAttribute("width") ?? "") || 100, parseFloat(svg.getAttribute("height") ?? "") || 100];
  if (box.length !== 4) svg.setAttribute("viewBox", `0 0 ${w} ${h}`);
  svg.setAttribute("width", String(w));
  svg.setAttribute("height", String(h));
  svg.setAttribute("preserveAspectRatio", "none");
  const url2 = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(svg)], { type: "image/svg+xml" }));
  try {
    const image = new Image();
    image.src = url2;
    await image.decode();
    return image;
  } finally {
    URL.revokeObjectURL(url2);
  }
}
export const vector = (url: string, landed: () => void, uses: Set<string>) =>
  load(`svg ${url}`, () => svgImage(url), () => undefined, landed, uses);

/** A raster picture: one bitmap, or an animated one's frames decoded on demand. */
export interface Picture {
  frames: number;
  /** The frame, or null while it decodes (then `landed` runs) or when it never will. */
  frame(index: number): ImageBitmap | null;
  /** A frame would not decode: the picture keeps the frames it has and asks for no more. */
  broken: boolean;
  /** What Qt paints under every frame, or null for clear. */
  background: string | null;
  close(): void;
}

// Qt's WebP reader starts an animation on the file's background colour when the file says it has
// no alpha (qwebphandler.cpp, ensureScanned), and img2webp writes white there; browsers start clear
export function webpBackground(bytes: Uint8Array): string | null {
  const tag = (at: number) => String.fromCharCode(...bytes.subarray(at, at + 4));
  if (tag(0) !== "RIFF" || tag(8) !== "WEBP" || tag(12) !== "VP8X" || (bytes[20] & 0x12) !== 0x02) return null;
  for (let at = 12; at + 8 <= bytes.length;) {
    const size = bytes[at + 4] | bytes[at + 5] << 8 | bytes[at + 6] << 16 | bytes[at + 7] << 24;
    if (tag(at) === "ANIM") {
      const [b, g, r, a] = bytes.subarray(at + 8, at + 12);
      return `rgba(${r}, ${g}, ${b}, ${a / 255})`;
    }
    at += 8 + size + (size & 1);
  }
  return null;
}
const KEEP = 24; // decoded frames kept per animated picture
async function openPicture(url: string, animated: boolean, landed: () => void): Promise<Picture> {
  const response = await fetch(url);
  if (!response.ok) throw new Error(`${url}: ${response.status}`);
  const blob = await response.blob();
  if (!animated || typeof ImageDecoder === "undefined") {
    const still = await createImageBitmap(blob);
    return { frames: 1, frame: () => still, broken: false, background: null, close: () => still.close() };
  }
  const bytes = new Uint8Array(await blob.arrayBuffer());
  const decoder = new ImageDecoder({ data: bytes, type: blob.type });
  const kept = new Map<number, ImageBitmap>();
  const asked = new Set<number>();
  const bitmap = async (index: number) => {
    const { image } = await decoder.decode({ frameIndex: index });
    try {
      return await createImageBitmap(image);
    } finally {
      image.close();
    }
  };
  try {
    await decoder.tracks.ready;
    kept.set(0, await bitmap(0));
  } catch (error) {
    decoder.close();
    throw error;
  }
  const frames = Math.max(1, decoder.tracks.selectedTrack?.frameCount ?? 1);
  // Chromium closes the decoder at a frame it cannot decode and every later decode fails, so
  // a picture that broke keeps its frames and asks for no more
  let broken = false, closed = false;
  const decode = (index: number) => {
    if (broken || kept.has(index) || asked.has(index)) return;
    asked.add(index);
    bitmap(index).then(made => {
      if (closed) return made.close();
      kept.set(index, made);
      for (const old of kept.keys()) {
        if (kept.size <= KEEP) break;
        kept.get(old)!.close();
        kept.delete(old);
      }
    }, () => { broken = true; }).finally(() => {
      asked.delete(index);
      landed();
    });
  };
  return {
    frames,
    background: webpBackground(bytes),
    get broken() { return broken; },
    frame(index) {
      const found = kept.get(index);
      decode((index + 1) % frames); // the next one is usually wanted next
      if (!found) {
        decode(index);
        return null;
      }
      // the newest use goes last, so the oldest is dropped first
      kept.delete(index);
      kept.set(index, found);
      return found;
    },
    close() {
      closed = true;
      decoder.close();
      for (const made of kept.values()) made.close();
      kept.clear();
    },
  };
}
export const picture = (url: string, animated: boolean, landed: () => void, uses: Set<string>) =>
  load(`picture ${animated} ${url}`, () => openPicture(url, animated, landed), p => p.close(), landed, uses);

/** document.fonts has `face`, or will call `landed` when it does (or finds it has none). */
export function fontReady(face: Typeface, landed: () => void): boolean {
  const font = cssFont(face, 100);
  return load(`font ${font}`, () => document.fonts.load(font), () => undefined, landed).state !== "loading";
}

// ---- text ----

// Lithic.type's roles for a text layer's font (LayerItem.qml:131, LithicStyles.qml): Geologica
// for name and body, Martian Mono for mono; the name role is 400 under Material, else 700
const ROLE_OF: Record<string, "name" | "body" | "mono"> = { display: "name", text: "body", mono: "mono" };
export interface Typeface { family: string; weight: number; italic: boolean }
export function typeface(layer: Pick<Layer, "font" | "family" | "weight" | "italic">, style: Style): Typeface {
  const role = ROLE_OF[layer.font] ?? "body";
  const weight = role === "name" ? (style === "material" ? 400 : 700) : 400;
  return {
    family: layer.family || (role === "mono" ? "Martian Mono" : "Geologica"),
    weight: layer.weight || weight,
    italic: layer.italic === true,
  };
}
export const cssFont = (face: Typeface, size: number): string =>
  `${face.italic ? "italic " : ""}${face.weight} ${size}px "${face.family.replace(/["\\]/g, "")}"`;

export interface Metrics {
  width(text: string, size: number, spacing: number): number; // advance, letter spacing after every letter
  ascent(size: number): number;
  descent(size: number): number;
}
export interface TextLine { text: string; x: number; baseline: number }

/**
 * Qt Text with fontSizeMode Fit as LayerItem sets it up: the size starts at the box height over
 * the lines (at least 4), the spacing is the layer's share of that, and the largest whole size
 * from 4 up whose lines fit the box's width and height wins (4 when none does). Lines centre
 * vertically and sit left, right or centred.
 */
export function fitText(text: string, align: string | undefined, spacingShare: number | undefined, w: number, h: number,
  metrics: Metrics): { size: number; spacing: number; lines: TextLine[] } {
  const rows = text.split("\n");
  const largest = Math.max(4, Math.round(h / rows.length));
  const spacing = spacingShare ? spacingShare * h / rows.length : 0;
  const widest = (size: number) => Math.max(...rows.map(row => metrics.width(row, size, spacing)));
  const fits = (size: number) => widest(size) <= w && rows.length * (metrics.ascent(size) + metrics.descent(size)) <= h;
  let low = 4, high = largest;
  if (!fits(low)) high = low;
  while (low < high) {
    const mid = Math.ceil((low + high) / 2);
    if (fits(mid)) low = mid;
    else high = mid - 1;
  }
  const size = low;
  const line = metrics.ascent(size) + metrics.descent(size);
  const top = (h - rows.length * line) / 2;
  return {
    size, spacing,
    lines: rows.map((row, i) => {
      const width = metrics.width(row, size, spacing);
      const x = align === "left" ? 0 : align === "right" ? w - width : (w - width) / 2;
      return { text: row, x, baseline: top + i * line + metrics.ascent(size) };
    }),
  };
}

// one canvas measures every face; its font is set per call
let measurer: CanvasRenderingContext2D | null = null;
export function canvasMetrics(face: Typeface): Metrics {
  measurer ??= document.createElement("canvas").getContext("2d")!;
  const m = measurer;
  const set = (size: number, spacing: number) => {
    m.font = cssFont(face, size);
    m.letterSpacing = `${spacing}px`;
  };
  return {
    width(text, size, spacing) {
      set(size, spacing);
      return m.measureText(text).width;
    },
    ascent(size) {
      set(size, 0);
      return m.measureText("").fontBoundingBoxAscent;
    },
    descent(size) {
      set(size, 0);
      return m.measureText("").fontBoundingBoxDescent;
    },
  };
}

/** A text layer's words in its box (LayerItem's Text item). */
export function drawText(c: CanvasRenderingContext2D, layer: Layer, face: Typeface, w: number, h: number): void {
  if (!layer.text) return;
  const metrics = canvasMetrics(face);
  const fit = fitText(layer.text, layer.align, layer.spacing, w, h, metrics);
  c.font = cssFont(face, fit.size);
  c.letterSpacing = `${fit.spacing}px`;
  c.fillStyle = layer.color;
  c.textBaseline = "alphabetic";
  c.textAlign = "left";
  for (const line of fit.lines) c.fillText(line.text, line.x, line.baseline);
}

/** The point at a share of a path's length, as Qt's Path.pointAtPercent gives it. */
export function pathPoints(data: string): { pointAtPercent(t: number): { x: number; y: number } } {
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", data);
  let length = 0;
  try { length = path.getTotalLength(); } catch { /* no geometry */ }
  return {
    pointAtPercent(t) {
      const p = length > 0 ? path.getPointAtLength(t * length) : { x: 0, y: 0 };
      return { x: p.x, y: p.y };
    },
  };
}

/** Text on a path (CurvedLetters.qml): each letter centred on its point, turned along the curve. */
export function drawCurved(c: CanvasRenderingContext2D, layer: Layer, face: Typeface, w: number, h: number): void {
  const samples = Morph.sample(pathPoints(layer.textPath ?? ""), false);
  const metrics = canvasMetrics(face);
  const glyphs = Lettering.layout(samples, layer.text, w, h, layer.spacing, layer.align, letter => metrics.width(letter, 100, 0));
  c.fillStyle = layer.color;
  c.textBaseline = "alphabetic";
  c.textAlign = "left";
  c.letterSpacing = "0px";
  for (const g of glyphs) {
    const ascent = metrics.ascent(g.size), height = ascent + metrics.descent(g.size);
    const width = metrics.width(g.letter, g.size, 0);
    c.save();
    c.translate(g.x, g.y);
    c.rotate(g.rotation * Math.PI / 180);
    c.font = cssFont(face, g.size);
    c.fillText(g.letter, -width / 2, -height / 2 + ascent);
    c.restore();
  }
}

// MorphContours.qml: the matched points change only when either path does
const matches = new Map<string, Morph.Pair | null>();
export function morphMatch(from: string, to: string): Morph.Pair | null {
  const key = `${from}\n${to}`;
  if (!matches.has(key)) {
    if (matches.size > 256) matches.clear();
    matches.set(key, Morph.pair(Morph.sample(pathPoints(from), Morph.closed(from)), Morph.sample(pathPoints(to), Morph.closed(to)), Morph.closed(from)));
  }
  return matches.get(key)!;
}

/** A path layer's Shape: filled even-odd, or stroked with round caps and joins, in white. */
export function drawPath(c: CanvasRenderingContext2D, data: string, lineWidth: number): void {
  const path = new Path2D(data);
  if (lineWidth > 0) {
    c.lineWidth = lineWidth;
    c.lineCap = "round";
    c.lineJoin = "round";
    c.strokeStyle = "#ffffff";
    c.stroke(path);
  } else {
    c.fillStyle = "#ffffff";
    c.fill(path, "evenodd");
  }
}
