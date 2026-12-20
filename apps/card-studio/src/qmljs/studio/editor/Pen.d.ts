export const BOX: number;
export function scaled(data: string | null | undefined, w: number, h: number): string;
export function simplify<P extends { x: number; y: number }>(points: readonly P[], tolerance: number): P[];
export function layerFrom(points: readonly { x: number; y: number }[], size: { width: number; height: number },
  closed: boolean, smooth: boolean): { x: number; y: number; w: number; h: number; path: string };
