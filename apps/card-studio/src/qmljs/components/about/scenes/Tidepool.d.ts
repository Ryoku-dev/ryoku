import type { Context2D } from "./Dragon.js";

// both paint a 630 by 880 canvas: the water once, the shoal every frame
export function water(c: Context2D, dark: boolean): void;
export function shoal(c: Context2D, t: number, yaw: number, pitch: number, zoom: number, wind: number, amount: number,
  wave: number, touch: { x: number; y: number }): void;
