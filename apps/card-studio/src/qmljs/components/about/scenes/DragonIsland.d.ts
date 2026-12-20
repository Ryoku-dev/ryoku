import type { Builder } from "./DragonMesh.js";

// where the lamp's flame stands, side -1 or 1
export function wick(side: number): [number, number, number];
export function island(g: Builder): void;
export function flame(g: Builder): void;
