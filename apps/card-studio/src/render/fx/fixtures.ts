// What the fx harness draws, shared with its QML check (parity/), which feeds Qt the same pixels
// and values: made-up pictures (no person, profile or hardware) and a query as contact sheet cells.
import * as Shimmer from "@hub/components/about/Shimmer.js";

// Straight RGBA from the top row, as a PNG holds it; smooth says how the item samples it
export interface Picture { width: number; height: number; data: Uint8ClampedArray; smooth: boolean }

type Pixel = (u: number, v: number) => number[];

function paint(width: number, height: number, smooth: boolean, pixel: Pixel): Picture {
  const data = new Uint8ClampedArray(width * height * 4);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) data.set(pixel((x + 0.5) / width, (y + 0.5) / height).map(c => c * 255), (y * width + x) * 4);
  }
  return { width, height, data, smooth };
}

const mix = (a: number[], b: number[], t: number) => a.map((c, i) => c + (b[i] - c) * Math.min(1, Math.max(0, t)));
const edge = (d: number, px: number) => Math.min(1, Math.max(0, 0.5 - d * px)); // coverage of a signed distance

// a dusk: sky, sun, a red sign, a hill with furrows; every hue and level a filter reads
const photo: Pixel = (u, v) => {
  const ground = 0.64 + 0.06 * Math.sin(u * 7.0);
  let c = v < ground ? mix([0.1, 0.16, 0.42], [0.98, 0.62, 0.3], v / ground) : mix([0.08, 0.24, 0.13], [0.02, 0.05, 0.04], (v - ground) * 3);
  if (v > ground) c = c.map(x => x * (0.75 + 0.25 * Math.sin(v * 90)));
  c = mix(c, [1, 0.93, 0.7], edge(Math.hypot(u - 0.68, (v - 0.36) * 1.25) - 0.11, 256));
  if (Math.abs(u - 0.2) < 0.08 && Math.abs(v - 0.5) < 0.06) c = [0.82, 0.12, 0.1];
  return [...c, 1];
};

// a bust on a clear ground, for alpha edges and layers
const figure: Pixel = (u, v) => {
  const head = Math.hypot(u - 0.5, (v - 0.32) * 1.4) - 0.23;
  const body = Math.hypot((u - 0.5) / 0.42, (v - 0.98) / 0.36) - 1;
  return [...mix([0.12, 0.62, 0.7], [0.85, 0.25, 0.55], v), edge(Math.min(head, body * 0.36), 200)];
};

// CardSticker's paper: 37 x 37 cells of 4 px, the data cells a fixed pattern
const paper: Pixel = (u, v) => {
  const x = Math.floor(u * 37), y = Math.floor(v * 37);
  const lit = x >= 4 && x < 33 && y >= 4 && y < 33 ? (x * x + 3 * y + x * y) % 5 < 2 : (x + y) % 2 === 0;
  return lit ? [1, 1, 1, 1] : [0, 0, 0, 1];
};

// SceneOverlay's sheet: the back plane on the left half, the front on the right
const sheet: Pixel = (u, v) => (u < 0.5 ? photo(u * 2, v) : figure(u * 2 - 1, v));

// stand-in lettering: pale blocks across the top, where ArtLayers sets the epithet
const words: Pixel = (u, v) => {
  const on = v > 0.04 && v < 0.16 && u > 0.06 && u < 0.94 && Math.floor(u * 13) % 3 !== 2 && !(Math.floor(v * 40) % 3 === 1 && Math.floor(u * 26) % 2 === 0);
  return on ? [0.93, 0.9, 0.84, 0.45] : [0, 0, 0, 0];
};

// eight by eight squares of two greys
const squares = (light: number, dark: number): Pixel => (u, v) => {
  const grey = ((Math.floor(u * 8) ^ Math.floor(v * 8)) & 1 ? light : dark) / 255;
  return [grey, grey, grey, 1];
};

// the harness's ground: dark as a card's, 16 px squares at one texel a pixel, so no pixel falls
// between two texels
export function ground(width: number, height: number): Picture {
  const pixel = squares(56, 36);
  return paint(width, height, false, (u, v) => pixel(u * width / 128, v * height / 128));
}

export const fixtures: Record<string, () => Picture> = {
  checker: () => paint(64, 64, false, squares(200, 90)),
  photo: () => paint(256, 320, true, photo),
  figure: () => paint(200, 280, true, figure),
  paper: () => paint(148, 148, false, paper),
  sheet: () => paint(512, 320, true, sheet),
  words: () => paint(252, 352, true, words),
};

// A value "a|b|c" gives one cell per choice, side by side over w; a single value holds in every
// cell. Numbers and "x,y,..." become numbers; other text (colours, fixture names) stays text.
// t is the clock: a pass's time, and sweep's pos as a looped card has it (TradingCard.sweepAt).
export interface Cell { rect: number[]; params: Record<string, unknown> }
export function cells(name: string, query: URLSearchParams, width: number, height: number): Cell[] {
  const entries = [...query].filter(([key]) => key !== "w" && key !== "h").map(([key, text]) => [key, text.split("|")] as const);
  const count = Math.max(1, ...entries.map(([, choices]) => choices.length));
  return Array.from({ length: count }, (_, i) => {
    const params: Record<string, unknown> = Object.fromEntries(entries.map(([key, choices]) => [key, value(choices[Math.min(i, choices.length - 1)])]));
    if (typeof params.t === "number") {
      params.time ??= params.t;
      if (name === "sweep") params.pos ??= Shimmer.at(params.t, 0, true);
    }
    const x = Math.round(i * width / count);
    return { rect: [x, 0, Math.round((i + 1) * width / count) - x, height], params };
  });
}

function value(text: string): unknown {
  const numbers = text.split(",").map(Number);
  if (text.trim() === "" || !numbers.every(Number.isFinite)) return text;
  return numbers.length === 1 ? numbers[0] : numbers;
}
