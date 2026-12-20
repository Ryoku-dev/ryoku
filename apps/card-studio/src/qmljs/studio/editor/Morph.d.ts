export interface Point { x: number; y: number }
export interface Pair { points: { x: number; y: number; dx: number; dy: number }[]; closed: boolean }

export const count: number;
// path is anything with Qt Path's pointAtPercent, in the 1000-square box
export function sample(path: { pointAtPercent(t: number): Point }, closed: boolean): Point[];
export function pair(from: readonly Point[], to: readonly Point[], closed: boolean): Pair | null;
export function frame(pair: Pair, progress: number, width: number, height: number): string;
export function closed(data: string): boolean;
export function single(data: string): boolean;
