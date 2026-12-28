// Parameters name only what the Hub reads, so a full Project or Layer fits and so do partial ones.
import type { Adjust, Asset, PlaneName, Shadow } from "../../../shared/project.ts";
import type { MotionLike } from "./Motion.js";

export interface Size { width: number; height: number }
export interface Rect extends Size { x: number; y: number }
export interface Box { x: number; y: number; w: number; h: number }
export interface PlaneSpec { name: PlaneName; rect: Rect; baked: Size; moving: Size; field: string }
export interface Step { preset: string; amount: number; speed: number; phase: number }
export interface LayerLike {
  id?: string; plane?: string; kind?: string; src?: string; visible?: boolean;
  parentPart?: string; motion?: readonly MotionLike[];
}
export interface ProjectLike {
  loop?: number;
  layers?: readonly LayerLike[];
  assets?: Readonly<Record<string, Partial<Asset>>>;
  face?: string;
  card?: { scene?: { preset?: string }; sticker?: { enabled?: boolean }; effects?: readonly ({ id: string } | null)[] };
}
export interface BakeStep { name: PlaneName; frames: number; width: number; height: number; world?: true }
export interface Budget { pixels: number; limit: number; fraction: number; heaviest: PlaneName | ""; heaviestMoves: boolean }
export type Restack = "front" | "back" | "forward" | "backward";

export function fontName(name: string): boolean;
export function freshName(wanted: string, taken: readonly string[]): string;
export const FPS: number;
export const MAX_FRAMES: number;
export const CARD: Size;
export const LIMITS: {
  layers: number; motions: number; effects: number; undo: number; name: number; loopMin: number; loopMax: number;
  sizeMin: number; sizeMax: number; skew: number; outline: number; speedMin: number; speedMax: number;
  amountMax: number; text: number; stroke: number; spacingMin: number; spacingMax: number; offset: number;
};
export const PARTS: { fill: { kind: "linear"; color: string; angle: number }; shadow: Shadow; adjust: Adjust };
export const WHOLE: Rect;
export const ART: Rect;
export const TABLE: Readonly<Record<PlaneName, PlaneSpec>>;
export const PIXEL_LIMIT: number;
export const EMBLEM_STILL: number;
export const ART_BLANK: number;
export const GLOW: number;
export const GLOW_EFFECTS: Readonly<Record<string, true>>;
export const planes: readonly PlaneName[];

export function plane(name: string): PlaneSpec | null;
export function planeSize(name: string): Size | null;
export function bakedSize(name: string, moving: boolean): Size | null;
export function planeRect(name: string): Rect | null;
// {} when the plane or the source size is unknown
export function framePicture(plane: string, source: Partial<Size> | null | undefined, cover: boolean): Partial<Box>;
export function pixelFit(layer: { x: number; y: number } | null, asset: Size | null, size: Size | null, factor: number): Box | null;
export function clamp(v: unknown, lo: number, hi: number): number;
export function framesFor(loop: unknown): number;
export function snapLoop(seconds: unknown): number;
export function newId(taken?: readonly string[] | null, prefix?: string): string;
export function clampMotion(m: MotionLike): Step;
export function clampLayer<T extends object>(layer: T): T & {
  x: number; y: number; w: number; h: number; rotation: number; skewX: number; opacity: number; name: string;
  outline: { width: number; color: string }; motion: Step[];
};
export function planeLayers<L extends LayerLike>(project: { layers?: readonly L[] } | null | undefined, name: string): L[];
export function assetMoves(project: ProjectLike | null | undefined, src: string): boolean;
export function planeAnimated(project: ProjectLike | null | undefined, name: string): boolean;
export function bakePlan(project: ProjectLike | null | undefined): BakeStep[];
export function budget(project: ProjectLike | null | undefined): Budget;
export function reorder<L extends { id: string }>(layers: readonly L[], ids: readonly string[], how: Restack): L[];
export function rigParents<L extends { id: string; plane?: string; parentPart?: string }>(layers: readonly L[], chosen: L | null | undefined): L[];
export function releaseParts<L extends { id: string; plane?: string; parentPart?: string }>(layers: readonly L[]): L[];
