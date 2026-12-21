// The window's one WebGL2 renderer and the context every renderer area draws with: the
// desktop's look, studio:// names and a frame scheduler. Stub until the renderer core (WP2).
import * as THREE from "three";
import type { Look } from "../../shared/api/core.ts";
import type { RenderContext } from "./types.ts";

// The Lithic roles the card reads, from the variables src/shell/look.ts puts on :root (the
// exporter's names, docs/lithic/library/go/cmd/lithic-desktop-json). It exports no gold or lapis.
const ROLES: Record<string, string> = {
  fg: "--ink", fg2: "--muted", fg3: "--subtle", sel: "--action", onSel: "--on-action", jade: "--success",
  jasper: "--danger", amber: "--warning", ground: "--rail", vein: "--line", edge: "--edge", scrim: "--scrim",
};

// Draws run on the next animation frame after any invalidate(); none run at rest.
const draws = new Set<(now: number) => void>();
let queued = 0;
function invalidate(): void {
  queued ||= requestAnimationFrame(now => {
    queued = 0;
    for (const draw of [...draws]) draw(now);
  });
}
export function onFrame(draw: (now: number) => void): () => void {
  draws.add(draw);
  invalidate();
  return () => { draws.delete(draw); };
}

let shared: RenderContext | null = null;

/** The window's render context, made on the first call; later calls return the same one. */
export function createRenderContext(): RenderContext {
  if (shared) return shared;
  const renderer = new THREE.WebGLRenderer({ alpha: true, premultipliedAlpha: true });
  // sizes are device pixels, and passes draw over what a target holds, so nothing clears behind their back
  renderer.setPixelRatio(1);
  renderer.autoClear = false;
  shared = {
    renderer,
    dpr: devicePixelRatio,
    reducedMotion: false,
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
  return shared;
}

/** The look (useLook in src/shell/look.ts) onto the context; null keeps the page's own palette. */
export function applyLook(ctx: RenderContext, look: Look | null): void {
  const css = getComputedStyle(document.documentElement);
  ctx.style = look?.design ?? "lithic";
  ctx.dark = look?.dark ?? true;
  ctx.reducedMotion = look?.reduceMotion ?? false;
  ctx.colors = Object.fromEntries(Object.entries(ROLES).map(([role, name]) => [role, css.getPropertyValue(name).trim()]));
  ctx.invalidate();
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
