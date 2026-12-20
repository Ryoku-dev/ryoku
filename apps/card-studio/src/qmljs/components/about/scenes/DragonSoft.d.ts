import type { Context2D } from "./Dragon.js";
import type { Joint } from "./DragonMesh.js";

// Qt's matrix4x4 fields: translation is m14, m24 and m34 (DOMMatrix keeps it in m41, m42, m43)
export interface Matrix {
  m11: number; m12: number; m13: number; m14: number;
  m21: number; m22: number; m23: number; m24: number;
  m31: number; m32: number; m33: number; m34: number;
}
// a card's own buffers from prepare(), reused by every paint()
export interface Frame {
  width: number; height: number;
  parts: { vertices: Float32Array; faces: Uint32Array; projected: Float32Array }[];
  depth: Float32Array; colors: Uint32Array; previous: Uint32Array; image: ImageData;
}

export function prepare(ctx: Context2D, width: number, height: number, parts: readonly Joint[]): Frame;
// one matrix per part, in prepare()'s order
export function paint(ctx: Context2D, frame: Frame, matrices: readonly Matrix[], azimuth: number, elevation: number, span: number): void;
