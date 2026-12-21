import * as THREE from "three";
import { blit } from "../../core/context.ts";
import type { RenderContext, SceneInstance, SceneState } from "../../core/types.ts";

export function canvas(width: number, height: number) {
  const plane = document.createElement("canvas");
  plane.width = width;
  plane.height = height;
  return plane.getContext("2d")!;
}

export function textureFor(c: CanvasRenderingContext2D, filter: THREE.MagnificationTextureFilter) {
  const texture = new THREE.CanvasTexture(c.canvas);
  texture.generateMipmaps = false;
  texture.minFilter = texture.magFilter = filter;
  texture.premultiplyAlpha = true;
  return texture;
}

// The illustrations draw on fixed grids. Keep the original texture at native
// size, and scale only the finished frame to the card's requested pixels.
export function illustration(
  ctx: RenderContext, source: THREE.WebGLRenderTarget | THREE.CanvasTexture,
  draw: (state: SceneState) => void, release?: () => void,
): SceneInstance {
  const { renderer } = ctx;
  const input = source instanceof THREE.CanvasTexture ? source : source.texture;
  const native = source instanceof THREE.CanvasTexture ? source.image : source;
  const filter = input.magFilter;
  let width = native.width, height = native.height;
  let out: THREE.WebGLRenderTarget | undefined;
  return {
    ready: Promise.resolve(),
    update() {},
    resize(w, h) { width = w; height = h; },
    render(state) {
      const previous = renderer.getRenderTarget();
      try {
        draw(state);
        if (source instanceof THREE.CanvasTexture) source.needsUpdate = true;
        if (width === native.width && height === native.height) return input;
        out ??= new THREE.WebGLRenderTarget(width, height, { depthBuffer: false, minFilter: filter, magFilter: filter });
        out.setSize(width, height);
        blit(renderer, input, out);
        return out.texture;
      } finally {
        renderer.setRenderTarget(previous);
      }
    },
    dispose() {
      source.dispose();
      out?.dispose();
      release?.();
    },
  };
}
