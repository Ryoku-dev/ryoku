// #/harness/fx/<id>?<params>&w=&h=: a pass over grey squares, a contact sheet when a value holds
// choices ("a|b|c", see cells in fixtures.ts). Values reach the pass under their uniform names; a
// fixture's name (photo, figure, paper, sheet, words, checker) becomes that picture, and
// input=<fixture> binds the pass's input (default the checker). A shader that fails to compile
// fails the route, so a shot proves it compiles.
import * as THREE from "three";
import { blit } from "../core/context.ts";
import type { RenderContext } from "../core/types.ts";
import { cells, fixtures, ground, type Picture } from "./fixtures.ts";
import { passes } from "./registry.ts";

// premultiplied and bottom row first, as the app's textures are
function texture({ width, height, data, smooth }: Picture): THREE.Texture {
  const pixels = new Uint8Array(data.length);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const from = (y * width + x) * 4, to = ((height - 1 - y) * width + x) * 4, alpha = data[from + 3];
      for (let c = 0; c < 3; c++) pixels[to + c] = Math.round(data[from + c] * alpha / 255);
      pixels[to + 3] = alpha;
    }
  }
  const made = new THREE.DataTexture(pixels, width, height);
  made.magFilter = made.minFilter = smooth ? THREE.LinearFilter : THREE.NearestFilter;
  made.needsUpdate = true;
  return made;
}

export async function harnessFx(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const pass = passes[name];
  if (!pass) throw new Error(`There is no pass ${name}.`);
  let failed = "";
  ctx.renderer.debug.onShaderError = (gl, program, vertex, fragment) => {
    failed ||= `${name} does not compile: ${gl.getShaderInfoLog(fragment) || gl.getShaderInfoLog(vertex) || gl.getProgramInfoLog(program)}`;
  };
  const made = new Map<string, THREE.Texture>();
  const picture = (key: string) => made.get(key) ?? made.set(key, texture(fixtures[key]())).get(key)!;
  const { width, height } = ctx.renderer.getDrawingBufferSize(new THREE.Vector2());
  ctx.renderer.setRenderTarget(null);
  ctx.renderer.setClearColor(0x000000, 0);
  ctx.renderer.clear();
  blit(ctx.renderer, texture(ground(width, height)));
  // target=1 draws into a render target first, as a card does, and lays it over the ground
  const target = query.get("target") === "1" ? new THREE.WebGLRenderTarget(width, height) : null;
  if (target) {
    ctx.renderer.setRenderTarget(target);
    ctx.renderer.clear();
  }
  const instance = pass.create(ctx);
  for (const { rect, params } of cells(name, query, width, height)) {
    for (const [key, value] of Object.entries(params)) if (typeof value === "string" && Object.hasOwn(fixtures, value)) params[key] = picture(value);
    const input = params.input ?? picture("checker");
    if (!(input instanceof THREE.Texture)) throw new Error(`There is no picture ${input}.`);
    instance.render(input, { ...params, rect }, target);
  }
  if (target) blit(ctx.renderer, target.texture);
  if (failed) throw new Error(failed);
}
