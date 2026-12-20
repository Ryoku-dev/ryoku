import type { MotionPreset } from "../../../shared/project.ts";

export interface MotionLike { preset?: string; amount?: number; speed?: number; phase?: number }
// a layer's offset from its resting pose: dx and dy in shares of the plane, rotation and skewX in
// degrees, scale and opacity as multipliers; morph only when the layer has the morph preset
export interface Offset { dx: number; dy: number; rotation: number; scale: number; skewX: number; opacity: number; morph?: number }
// what joint() reads of a part and of the parts above it; a Layer fits
export interface Part {
  x: number; y: number; w: number; h: number; rotation: number; skewX: number;
  flipX?: boolean; flipY?: boolean; pivotX?: number; pivotY?: number; parentPart?: string;
  motion?: readonly MotionLike[];
}
export interface Timing { frames?: number; durations?: readonly number[] }

export const FPS: number;
export const presets: readonly { id: MotionPreset; label: string; axis: "rotation" | "scale" | "position" | "skew" | "opacity" | "path" }[];
export function at(layer: { motion?: readonly MotionLike[] } | null | undefined, t: number, loop: number): Offset;
export function animated(layer: { motion?: readonly MotionLike[] } | null | undefined, assetInfo: Timing | null | undefined): boolean;
// info is an asset's {frames, durations} or the durations alone
export function assetFrame(info: Timing | readonly number[] | null | undefined, t: number): number;
// the part's centre in plane pixels and its turn in degrees, carried through its parents
export function joint(layer: Part, motion: Offset, parts: Readonly<Record<string, Part>> | null | undefined,
  w: number, h: number, t: number, loop: number): { x: number; y: number; rotation: number };
