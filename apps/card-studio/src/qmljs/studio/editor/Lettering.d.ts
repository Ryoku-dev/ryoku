export interface Glyph { letter: string; x: number; y: number; rotation: number; size: number }

export function clusters(text: unknown): string[];
/** The longest start of whole clusters within n code points, as the Hub counts them. */
export function head(text: unknown, n: number): string;
export function track(samples: readonly { x: number; y: number }[], w: number, h: number,
  size: number): { points: { x: number; y: number; at: number }[]; length: number };
// samples lie in the path's 1000-square box; advance is a cluster's width at a size of 100
export function layout(samples: readonly { x: number; y: number }[], text: string, w: number, h: number,
  spacing: number | undefined, align: string | undefined, advance: (cluster: string) => number): Glyph[];
