// A card or a plane at exact pixels to PNG bytes in memory, for thumbnails and parity: drawn into
// a target of that size, read back, turned top up and out of premultiplied alpha.
import type * as THREE from "three";
import { target } from "./context.ts";
import { clear } from "./effect.ts";

export async function capturePng(renderer: THREE.WebGLRenderer, width: number, height: number,
  draw: (out: THREE.WebGLRenderTarget) => void): Promise<Uint8Array> {
  const out = target(width, height);
  const pixels = new Uint8Array(width * height * 4);
  try {
    clear(renderer, out);
    draw(out);
    renderer.readRenderTargetPixels(out, 0, 0, width, height, pixels);
  } finally {
    out.dispose();
  }
  const image = new ImageData(width, height);
  const row = width * 4;
  for (let y = 0; y < height; y++) {
    // the target's first row is the bottom one
    const from = (height - 1 - y) * row, to = y * row;
    for (let x = 0; x < row; x += 4) {
      const a = pixels[from + x + 3];
      const k = a ? 255 / a : 0;
      for (let c = 0; c < 3; c++) image.data[to + x + c] = Math.min(255, Math.round(pixels[from + x + c] * k));
      image.data[to + x + 3] = a;
    }
  }
  const canvas = new OffscreenCanvas(width, height);
  canvas.getContext("2d")!.putImageData(image, 0, 0);
  return new Uint8Array(await (await canvas.convertToBlob({ type: "image/png" })).arrayBuffer());
}
