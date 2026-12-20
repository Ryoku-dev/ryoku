export interface Tier { id: string; name: string; mark: string; min: number }
export interface Display { name?: string; width: number; height: number; refresh?: number; disabled?: boolean }
export interface Screen { name: string; width: number; height: number; refresh: number; points: number; primary: boolean }
export interface DisplayStats { points: number; count: number; best: Display; extras: number; screens: Screen[] }
// a profile's hardware: gpuClass and igpu when it carries them, else the GPU names
export interface Machine {
  gpuClass?: number; igpu?: boolean; gpus?: readonly string[]; gpu?: string; threads?: number; cpu?: string;
  ramGb?: number; displays?: readonly Display[]; width?: number; height?: number; refresh?: number;
}
export interface Rarity {
  points: number; tier: Tier; level: number; next: Tier | null; toNext: number;
  parts: { id: "cpu" | "ram" | "gpu" | "display"; points: number }[]; displays: DisplayStats;
}

export const baseline: { survey: string; gpu: string; cpu: string; threads: number; ramGb: number; displays: Display[] };
export const tiers: readonly Tier[];
export function integrated(name: unknown): boolean;
export function gpuPerformance(name: unknown): number;
export function gpuClass(name: unknown): number;
export function strongest(names: readonly unknown[]): string;
export function discrete(cls: number, name: unknown): boolean;
export function bothGraphics(names: readonly unknown[]): boolean;
export function cpuPoints(threads: unknown, model: unknown): number;
export function ramPoints(gb: unknown): number;
export function oneDisplay(output: Display | null | undefined): number;
export function displayStats(machine: Machine | null | undefined): DisplayStats;
export function of(m: Machine | null | undefined): Rarity;
export function rarest(a: Machine, b: Machine): number;
export function power(threads: number, ramGb: number, hasDiscrete: boolean): number;
