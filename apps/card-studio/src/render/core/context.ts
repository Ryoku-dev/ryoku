// The window's one WebGL2 renderer and the context every renderer area draws with: the
// desktop's look, studio:// names, one frame scheduler and one clock.
import * as THREE from "three";
import type { Look } from "../../shared/api/core.ts";
import type { RenderContext } from "./types.ts";

// The Lithic roles the card reads, from the variables src/shell/look.ts puts on :root (the
// exporter's names, docs/lithic/library/go/cmd/lithic-desktop-json)
const ROLES: Record<string, string> = {
  fg: "--ink", fg2: "--muted", fg3: "--subtle", sel: "--action", onSel: "--on-action", jade: "--success",
  jasper: "--danger", amber: "--warning", ground: "--rail", vein: "--line", edge: "--edge", scrim: "--scrim",
  gold: "--gold", lapis: "--lapis", stone1: "--stone1", stone4: "--stone4",
};

// Draws run on the next animation frame, and only the ones that asked: invalidate() asks for
// all of them (a load landed, the look changed), redraw() for one view that plays or is
// dragged. Nothing runs at rest.
type Draw = (now: number) => void;
const draws = new Set<Draw>();
const due = new Set<Draw>();
let queued = 0;
let frames = 0;
function schedule(): void {
  queued ||= requestAnimationFrame(now => {
    queued = 0;
    const run = [...due];
    due.clear();
    if (run.length) frames++;
    played = false;
    for (const draw of run) {
      if (!draws.has(draw)) continue;
      // one view's error leaves the others drawn
      try {
        draw(now);
      } catch (error) {
        reportError(error);
      }
    }
    // a frame nobody played in stops the clock, so the next play starts without a jump
    if (!played) last = 0;
  });
}
/** One more frame for every view: a load landed, the look or the screen's scale changed. */
export function invalidate(): void {
  for (const draw of draws) due.add(draw);
  if (due.size) schedule();
}
/** Runs `draw` on the next frame (and whenever invalidate() runs) until the returned stop. */
export function onFrame(draw: Draw): () => void {
  draws.add(draw);
  redraw(draw);
  return () => { draws.delete(draw); due.delete(draw); };
}
/** One more frame for this draw alone. */
export function redraw(draw: Draw): void {
  if (!draws.has(draw)) return;
  due.add(draw);
  schedule();
}
/** Frames that ran a draw since the window opened: the proof that nothing draws at rest. */
export const framesDrawn = (): number => frames;

// One clock for every view: it advances once per frame in which some view plays, so views that
// play together show the same moment. A view reads it with the frame's timestamp.
let seconds = 0;
let last = 0;
let played = false;
export function clock(now: number): number {
  played = true;
  if (now !== last) {
    if (last) seconds += Math.min(0.1, (now - last) / 1000);
    last = now;
  }
  return seconds;
}

// A lost context drops every texture a renderer drew into; areas keep the epoch they drew in
// and rebuild when it changes.
let epoch = 0;
export const contextEpoch = (): number => epoch;

let shared: RenderContext | null = null;

/** The window's render context, made on the first call; later calls return the same one. */
export function createRenderContext(): RenderContext {
  if (shared) return shared;
  const renderer = new THREE.WebGLRenderer({ alpha: true, premultipliedAlpha: true });
  // sizes are device pixels, and passes draw over what a target holds, so nothing clears behind their back
  renderer.setPixelRatio(1);
  renderer.autoClear = false;
  renderer.domElement.addEventListener("webglcontextrestored", () => {
    epoch++;
    invalidate();
  });
  shared = {
    renderer,
    dpr: devicePixelRatio,
    reducedMotion: false,
    motionScale: 1,
    style: "lithic",
    dark: true,
    colors: {},
    // the names electron/paths.mts routes
    assetUrl: (projectId, name) => `studio://project/${projectId}/asset/${name}`,
    libraryUrl: id => `studio://library/${id}.svg`,
    appUrl: path => /^(templates|posters|library)\//.test(path) ? `studio://${path}` : `studio://app/${path}`,
    invalidate,
  };
  applyLook(shared, null);
  watchScale(shared);
  return shared;
}

/** Keeps `ctx.dpr` the window's: another screen's scale or a zoom changes every view's pixels
 *  while their size in CSS px, all a ResizeObserver sees, stays. */
export function watchScale(ctx: RenderContext): void {
  matchMedia(`(resolution: ${devicePixelRatio}dppx)`).addEventListener("change", () => {
    ctx.dpr = devicePixelRatio;
    invalidate();
    watchScale(ctx);
  }, { once: true });
}

/** The look (useLook in src/shell/look.ts) onto the context; null keeps the page's own palette. */
export function applyLook(ctx: RenderContext, look: Look | null): void {
  const css = getComputedStyle(document.documentElement);
  ctx.style = look?.design ?? "lithic";
  ctx.dark = look?.dark ?? true;
  ctx.reducedMotion = look?.reduceMotion ?? false;
  ctx.motionScale = look?.motionScale && look.motionScale > 0 ? look.motionScale : 1;
  ctx.colors = Object.fromEntries(Object.entries(ROLES).map(([role, name]) => [role, css.getPropertyValue(name).trim()]));
  ctx.invalidate();
}

/** A premultiplied target with no depth: what every pass and plane draws into. */
export function target(width: number, height: number): THREE.WebGLRenderTarget {
  return new THREE.WebGLRenderTarget(Math.max(1, width), Math.max(1, height), { depthBuffer: false });
}

const BLIT = new THREE.ShaderMaterial({
  uniforms: { map: { value: null } },
  vertexShader: "varying vec2 at; void main() { at = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
  fragmentShader: "uniform sampler2D map; varying vec2 at; void main() { gl_FragColor = texture2D(map, at); }",
  // textures are premultiplied, and so is the canvas
  blending: THREE.CustomBlending, blendSrc: THREE.OneFactor, blendDst: THREE.OneMinusSrcAlphaFactor,
  transparent: true, depthTest: false, depthWrite: false,
});
const quad = new THREE.Scene().add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), BLIT));
const camera = new THREE.Camera();

/** A premultiplied texture over all of `out` (the canvas when null). */
export function blit(renderer: THREE.WebGLRenderer, texture: THREE.Texture, out: THREE.WebGLRenderTarget | null = null): void {
  BLIT.uniforms.map.value = texture;
  renderer.setRenderTarget(out);
  renderer.render(quad, camera);
}
