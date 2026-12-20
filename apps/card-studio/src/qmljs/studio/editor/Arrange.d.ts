import type { Rect } from "./Studio.js";

export interface Shift { dx: number; dy: number }
// LayerItem's pose; src/shared/studio/pose.ts makes one
export interface PoseLike { cx: number; cy: number; w: number; h: number; a11: number; a12: number; a21: number; a22: number }

export function bounds(rects: readonly Rect[]): Rect;
export function ofPoints(points: readonly { x: number; y: number }[]): Rect;
export function overlaps(a: Rect, b: Rect): boolean;
export function align(rects: readonly Rect[], how: "left" | "centre" | "right" | "top" | "middle" | "bottom", within: Rect): Shift[];
export function spread(rects: readonly Rect[], way: "across" | "down"): Shift[];
export function nearest(centre: number, lines: readonly { at: number; by: number }[], reach: number): { d: number; at: number } | null;
// sx and sy are the dragged handle's side (-1, 0 or 1), point the pointer on the plane
export function resize(pose: PoseLike, sx: number, sy: number, point: { x: number; y: number }, keep: boolean,
  centred: boolean): { w: number; h: number; dx: number; dy: number } | null;
