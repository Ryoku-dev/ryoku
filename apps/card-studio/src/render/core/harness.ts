// #/harness/plane/<template>/<plane>?t=<seconds>: one plane of a template alone, at the canvas size.
// Templates named "_..." are synthetic fixtures made here; capture=, drag=, share= and views= are
// described in README.md.
import { createElement } from "react";
import { createRoot } from "react-dom/client";
import type { CardScene, Layer, PlaneName, Project, Sticker } from "../../shared/project.ts";
import { CardCanvas } from "./canvas.tsx";
import { capturePng } from "./capture.ts";
import { blit, framesDrawn, onFrame, redraw } from "./context.ts";
import anim from "./fixtures/anim.webp?no-inline";
import picture from "./fixtures/picture.svg?no-inline";
import still from "./fixtures/still.png?no-inline";
import { createPlaneRenderer } from "./planes.ts";
import type { RenderContext } from "./types.ts";

const PLANES: readonly PlaneName[] = ["background", "art0", "art1", "art2", "art3", "frame", "emblem"];
// what Go's zero values give the parts a template leaves out
const SCENE: CardScene = { preset: "", night: false, yaw: 0, pitch: 0, zoom: 0, wind: 0, amount: 0, finish: "", filter: "", grain: 0, strength: 0, reveal: "" };
const STICKER: Sticker = { enabled: false, x: 0.5, y: 0.5, large: false, details: false };

/** studio://templates/<name>.json as a project the renderers can draw. */
export async function loadTemplate(ctx: RenderContext, name: string): Promise<Project> {
  if (name in FIXTURES) return FIXTURES[name]();
  // a project.json the script that opened this window hands over (scripts/parity.mjs)
  if (name === "_given") {
    for (let i = 0; i < 200 && !window.__harnessProject; i++) await new Promise(done => setTimeout(done, 50));
    if (!window.__harnessProject) throw new Error("No project was given.");
    return window.__harnessProject;
  }
  const response = await fetch(ctx.appUrl(`templates/${name}.json`));
  if (!response.ok) throw new Error(`There is no template ${name}.`);
  const project = await response.json() as Project;
  return { ...project, card: { ...project.card, scene: { ...SCENE, ...project.card.scene }, sticker: { ...STICKER, ...project.card.sticker } } };
}

/** Draws, then draws again each frame until every load the drawing needed has landed. */
export async function settle(draw: () => void, ready: () => boolean): Promise<void> {
  draw();
  while (!ready()) {
    await new Promise(requestAnimationFrame);
    draw();
  }
}

declare global {
  // the project drawn, which a script may also hand over before it loads (_given), and the
  // names its pictures had among the fixtures
  interface Window { __harnessCapture?: string; __harnessProject?: Project; __harnessAssets?: Record<string, string> }
}

export async function harnessPlane(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const [template, plane] = name.split("/") as [string, PlaneName];
  if (!PLANES.includes(plane)) throw new Error(`There is no plane ${plane}.`);
  const project = await loadTemplate(ctx, template);
  window.__harnessProject = project;
  // a fixture's pictures are files of the app, for every view in this window (views= too)
  if (template in FIXTURES || template === "_given") ctx.assetUrl = (_id, file) => ASSETS[window.__harnessAssets?.[file] ?? file] ?? "";
  const planes = createPlaneRenderer(ctx);
  const { width, height } = ctx.renderer.domElement;
  const seconds = Number(query.get("t")) || 0;
  const draw = (at = project) => {
    ctx.renderer.setRenderTarget(null);
    ctx.renderer.setClearColor(0x000000, 0);
    ctx.renderer.clear();
    const texture = planes.plane(at, "", plane, seconds, width, height);
    if (texture) blit(ctx.renderer, texture);
  };
  await settle(draw, () => planes.ready());
  if (query.get("capture")) {
    const png = await capturePng(ctx.renderer, width, height, out => {
      const texture = planes.plane(project, "", plane, seconds, width, height);
      if (texture) blit(ctx.renderer, texture, out);
    });
    window.__harnessCapture = btoa(Array.from(png, b => String.fromCharCode(b)).join(""));
  }
  const frames = Number(query.get("drag")) || 0;
  if (frames) Object.assign(window.__harnessInfo as object, { drag: await drag(ctx, project, frames, draw) });
  if (query.get("views")) Object.assign(window.__harnessInfo as object, { views: await views(project, plane) });
  const rounds = Number(query.get("share")) || 0;
  if (rounds) Object.assign(window.__harnessInfo as object, { share: await share(ctx, project, plane, seconds, rounds) });
}

// ---- the drag: every layer moves a little each frame, through the window's frame scheduler ----

const sorted = (values: number[]) => [...values].sort((a, b) => a - b);
const stats = (values: number[]) => {
  const s = sorted(values);
  const at = (q: number) => +(s[Math.min(s.length - 1, Math.floor(q * s.length))] ?? 0).toFixed(3);
  return { frames: s.length, median: at(0.5), p95: at(0.95), max: at(1) };
};

async function drag(ctx: RenderContext, project: Project, frames: number, draw: (at: Project) => void) {
  const gl = ctx.renderer.getContext() as WebGL2RenderingContext;
  const timer = gl.getExtension("EXT_disjoint_timer_query_webgl2") as { TIME_ELAPSED_EXT: number; GPU_DISJOINT_EXT: number } | null;
  const cpu: number[] = [], gpu: number[] = [], waiting: WebGLQuery[] = [];
  const collect = () => {
    while (timer && waiting.length && gl.getQueryParameter(waiting[0], gl.QUERY_RESULT_AVAILABLE)) {
      const query = waiting.shift()!;
      if (!gl.getParameter(timer.GPU_DISJOINT_EXT)) gpu.push(gl.getQueryParameter(query, gl.QUERY_RESULT) / 1e6);
      gl.deleteQuery(query);
    }
  };
  let frame = 0;
  await new Promise<void>(done => {
    const stop = onFrame(function step() {
      const t = frame / 60;
      const moved = { ...project, layers: project.layers.map(l => l.id === "backdrop" ? l : { ...l, x: l.x + Math.sin(t * 3) * 0.05, y: l.y + Math.cos(t * 2) * 0.03 }) };
      const query = timer ? gl.createQuery() : null;
      if (query) gl.beginQuery(timer!.TIME_ELAPSED_EXT, query);
      const start = performance.now();
      draw(moved);
      cpu.push(performance.now() - start);
      if (query) {
        gl.endQuery(timer!.TIME_ELAPSED_EXT);
        waiting.push(query);
      }
      collect();
      if (++frame < frames) redraw(step);
      else {
        stop();
        done();
      }
    });
  });
  // at rest nothing may draw
  const before = framesDrawn();
  await new Promise(done => setTimeout(done, 2000));
  const rest = framesDrawn() - before;
  for (let i = 0; i < 30 && waiting.length; i++) {
    await new Promise(requestAnimationFrame);
    collect();
  }
  return { layers: project.layers.length - 1, cpuMs: stats(cpu), gpuMs: timer ? stats(gpu) : "no EXT_disjoint_timer_query_webgl2", framesAtRest: rest };
}

// ---- CardCanvas views: frames while they play, none at rest ----

async function views(project: Project, plane: PlaneName) {
  const host = Object.assign(document.createElement("div"), { className: "harness-views" });
  host.append(Object.assign(document.createElement("style"), {
    textContent: ".harness-views{position:fixed;inset:0;display:flex;flex-wrap:wrap;gap:8px;padding:8px;background:#0b0d12;z-index:1}.harness-views .fill{width:100%;height:100%}",
  }));
  document.body.append(host);
  const root = createRoot(host.appendChild(document.createElement("div")));
  const source = { kind: "design" as const, projectId: "", project };
  const sized = (width: number, height: number, focusPlane: PlaneName | null, playing: boolean) =>
    createElement("div", { style: { width, height } }, createElement(CardCanvas, { source, playing, focusPlane, className: "fill" }));
  const show = (playing: boolean) => root.render(createElement("div", { style: { display: "flex", gap: 8, flexWrap: "wrap" } },
    sized(300, 420, plane, playing), sized(300, 420, null, playing), sized(150, 210, plane, playing)));
  const count = async (ms: number) => {
    const before = framesDrawn();
    await new Promise(done => setTimeout(done, ms));
    return framesDrawn() - before;
  };
  show(true);
  await new Promise(done => setTimeout(done, 300));
  const playing = await count(2000);
  show(false);
  await new Promise(done => setTimeout(done, 300));
  return { views: 3, framesPlaying2s: playing, framesAtRest2s: await count(2000) };
}

// ---- how views share the one renderer: three views of the plane, each frame, two ways ----

async function share(ctx: RenderContext, project: Project, plane: PlaneName, seconds: number, rounds: number) {
  const { renderer } = ctx;
  const gl = renderer.getContext();
  // each view's plane is drawn once: only the sharing is timed
  const views = [[630, 880], [315, 440], [158, 220]].map(([width, height]) => {
    const canvas = Object.assign(document.createElement("canvas"), { width, height });
    document.body.append(canvas);
    const planes = createPlaneRenderer(ctx);
    return { width, height, paint: canvas.getContext("2d")!, planes, texture: planes.plane(project, "", plane, seconds, width, height) };
  });
  const plate = () => {
    renderer.setRenderTarget(null);
    renderer.setClearColor(0x14181f, 1);
    renderer.clear();
  };
  const methods: Record<string, (v: typeof views[number]) => void> = {
    // the shared canvas takes each view's size in turn
    resize(v) {
      renderer.setSize(v.width, v.height, false);
      plate();
      if (v.texture) blit(renderer, v.texture);
      v.paint.drawImage(renderer.domElement, 0, 0);
    },
    // the shared canvas keeps the largest size and each view draws in its corner
    corner(v) {
      const { height } = renderer.domElement;
      renderer.setViewport(0, height - v.height, v.width, v.height);
      renderer.setScissor(0, height - v.height, v.width, v.height);
      renderer.setScissorTest(true);
      plate();
      if (v.texture) blit(renderer, v.texture);
      renderer.setScissorTest(false);
      v.paint.drawImage(renderer.domElement, 0, 0, v.width, v.height, 0, 0, v.width, v.height);
    },
  };
  const times: Record<string, number[]> = { resize: [], corner: [] };
  for (let round = 0; round < rounds; round++) {
    // alternate which goes first, so neither always pays for the other's leftovers
    for (const name of round % 2 ? ["corner", "resize"] : ["resize", "corner"]) {
      if (name === "corner") renderer.setSize(630, 880, false);
      gl.finish();
      const start = performance.now();
      for (const v of views) methods[name](v);
      // the copies come out of the WebGL context, so they are done when it is
      gl.finish();
      times[name].push(performance.now() - start);
    }
  }
  renderer.setViewport(0, 0, renderer.domElement.width, renderer.domElement.height);
  for (const v of views) v.planes.dispose();
  return { views: views.map(v => `${v.width}x${v.height}`), resizeMs: stats(times.resize), cornerMs: stats(times.corner) };
}

// ---- synthetic fixtures: a made-up project, never a real profile or design. Their pictures are
// files of the app (no-inline), since the page may fetch only from itself and studio:// ----

const ASSETS: Record<string, string> = {
  "00000000000000a1.png": still, "00000000000000a2.webp": anim, "00000000000000a3.svg": picture,
};

function layer(id: string, part: Partial<Layer>): Layer {
  return {
    id, name: id, plane: "background", kind: "shape", src: "", text: "", font: "", x: 0.5, y: 0.5, w: 0.26, h: 0.15,
    rotation: 0, skewX: 0, flipX: false, flipY: false, opacity: 1, color: "", outline: { width: 0, color: "#000000" },
    mirror: false, visible: true, locked: false, group: "", motion: [], ...part,
  };
}
// a 3 x 5 grid over the background plane, read left to right
const cell = (i: number) => ({ x: (1 + 2 * (i % 3)) / 6, y: (1 + 2 * Math.floor(i / 3)) / 10 });
const backdrop = layer("backdrop", { src: "shape/square", x: 0.5, y: 0.5, w: 1, h: 1, color: "#1b2230" });

function project(name: string, layers: Layer[]): Project {
  return {
    version: 1, name, loop: 2.4,
    card: { scene: SCENE, sticker: STICKER, palette: { ink: "#f2efe8", accent: "#ff6b3d", plate: "#14181f", rim: "#2a3140" }, effects: [], words: { tagline: "", epithet: "" }, badge: { title: "", kanji: "", accent: "#ff6b3d" } },
    planes: { background: {}, frame: {}, emblem: {}, art0: { depth: 0, blend: "normal" }, art1: { depth: 0, blend: "normal" }, art2: { depth: 0, blend: "normal" }, art3: { depth: 0, blend: "normal" } },
    layers,
    assets: {
      "00000000000000a1.png": { width: 64, height: 48, frames: 1, durations: [] },
      "00000000000000a2.webp": { width: 48, height: 48, frames: 4, durations: [250, 250, 250, 250] },
      "00000000000000a3.svg": { width: 100, height: 60, frames: 1, durations: [] },
    },
  };
}

const STAR = "M500 40L610 380L960 380L675 590L785 940L500 725L215 940L325 590L40 380L390 380Z";
const WAVE = "M40 500C200 200 300 200 500 500S800 800 960 500";
const BLOB = "M500 100C800 100 900 300 900 500C900 800 700 900 500 900C200 900 100 700 100 500C100 300 250 100 500 100Z";
const SQUARE = "M150 150L850 150L850 850L150 850Z";
const ARC = "M60 700Q500 0 940 700";

const FIXTURES: Record<string, () => Project> = {
  _kinds: () => project("Kinds", [backdrop, ...[
    { src: "shape/hexagon", color: "#ffb000" },
    { kind: "icon" as const, src: "tabler/rocket", color: "#7df9ff" },
    { kind: "image" as const, src: "00000000000000a1.png" },
    { kind: "image" as const, src: "00000000000000a2.webp" },
    { kind: "image" as const, src: "00000000000000a3.svg" },
    { kind: "image" as const, src: "00000000000000a3.svg", color: "#c58cff" },
    { kind: "text" as const, text: "Studio", font: "display", color: "#f2efe8" },
    { kind: "text" as const, text: "two\nlines", font: "mono", align: "left", color: "#9be564" },
    { kind: "text" as const, text: "Spaced", font: "text", italic: true, weight: 300, spacing: 0.08, align: "right", color: "#ff8fb1" },
    { kind: "text" as const, text: "ON A CURVE", font: "display", textPath: ARC, color: "#ffd36b" },
    { kind: "path" as const, path: STAR, color: "#ff5a2e" },
    { kind: "path" as const, path: WAVE, stroke: 4, color: "#63d4ff" },
    { kind: "path" as const, path: SQUARE, pathTo: BLOB, color: "#b5e48c", motion: [{ preset: "morph" as const, amount: 1, speed: 1, phase: 0 }] },
    { kind: "qml" as const, src: "Own.qml" },
    { kind: "path" as const, path: BLOB, stroke: 2, color: "#ffffff", opacity: 0.6 },
  ].map((part, i) => layer(`k${i}`, { ...cell(i), ...part }))]),
  _styles: () => project("Styles", [backdrop, ...[
    { kind: "icon" as const, src: "tabler/rocket", color: "#ffd36b", outline: { width: 0.06, color: "#d0206f" } },
    { src: "shape/circle", color: "#ff6b3d", fill: { kind: "linear", color: "#3d7bff", angle: 45 } },
    { src: "shape/square", color: "#fff1cf", fill: { kind: "radial", color: "#6b4d14", angle: 90 } },
    { src: "shape/shield", color: "#9be564", shadow: { color: "#000000", x: 0.08, y: 0.1, blur: 0, strength: 0.8 } },
    { kind: "icon" as const, src: "tabler/snowflake", color: "#63d4ff", shadow: { color: "#63d4ff", x: 0, y: 0, blur: 1, strength: 0.9 } },
    { kind: "image" as const, src: "00000000000000a1.png", adjust: { brightness: 0.2, contrast: 0.4, saturation: -0.8, blur: 0 } },
    { kind: "icon" as const, src: "tabler/rocket", color: "#ff8fb1", adjust: { brightness: 0, contrast: 0, saturation: 0, blur: 0.6 } },
    { kind: "image" as const, src: "00000000000000a1.png", mask: "shape/star-4-thin" },
    { src: "shape/hexagon", color: "#ffb000", opacity: 0.45 },
    { kind: "icon" as const, src: "tabler/rocket", color: "#7df9ff", flipX: true, flipY: true },
    { src: "shape/square", color: "#c58cff", skewX: 35, w: 0.12 },
    { src: "shape/bar", color: "#ff5a2e", rotation: 30, pivotX: 0.5, pivotY: 1, motion: [{ preset: "sway" as const, amount: 1, speed: 1, phase: 0 }] },
    { kind: "text" as const, text: "Fill", font: "display", color: "#ffd36b", fill: { kind: "linear", color: "#ff3f8e", angle: 90 } },
    { kind: "icon" as const, src: "tabler/rocket", color: "#f2efe8", rotation: 20, x: 0.42, w: 0.1, mirror: true },
    { src: "shape/circle", color: "#30b860", w: 0.12, h: 0.08, motion: [{ preset: "sway" as const, amount: 1, speed: 1, phase: 0 }] },
  ].map((part, i) => layer(`s${i}`, { ...cell(i), ...part })),
  // a part carried by the swaying circle above it (cell 14)
  layer("s15", { ...cell(14), y: cell(14).y + 0.06, src: "shape/square", color: "#f0c020", w: 0.05, h: 0.035, parentPart: "s14" })]),
  _drag: () => {
    const kinds: Partial<Layer>[] = [
      { kind: "icon", src: "tabler/rocket", color: "#7df9ff", shadow: { color: "#7df9ff", x: 0, y: 0, blur: 1, strength: 0.7 } },
      { src: "shape/hexagon", color: "#ffb000", fill: { kind: "linear", color: "#d0206f", angle: 60 } },
      { kind: "path", path: STAR, color: "#ff5a2e", outline: { width: 0.04, color: "#ffffff" } },
      { kind: "text", text: "64", font: "display", color: "#f2efe8" },
    ];
    return project("Drag", [backdrop, ...Array.from({ length: 64 }, (_, i) => layer(`d${i}`, {
      ...kinds[i % kinds.length], x: (0.5 + (i % 8)) / 8, y: (0.5 + Math.floor(i / 8)) / 8, w: 0.1, h: 0.07, rotation: (i * 37) % 90 - 45,
    }))]);
  },
};
