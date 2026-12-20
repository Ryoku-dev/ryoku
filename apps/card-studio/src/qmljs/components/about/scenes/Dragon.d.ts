import type { Builder } from "./DragonMesh.js";

export type Context2D = CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D;
export interface Pose { gaze: number; breath: number; lid: number; yaw: number; nod: number; roll: number; rise: number; gape: number }

// the 252 by 352 sky behind Moonfang
export function sky(c: Context2D, night: boolean): void;
export function pose(phase: number): Pose;
export function skull(g: Builder): void;
export function jaw(g: Builder): void;
export function iris(g: Builder): void;
export function pupil(g: Builder): void;
export function sparks(c: Context2D, t: number, amount: number, wind: number): void;
