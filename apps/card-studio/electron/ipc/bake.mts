// The bake area (WP2) registers its channels here and answers `card-studio --job <json>`:
// main starts headless, calls runJob and prints what it returns as one JSON line.
import type { Context } from "./context.mts";

export function register(_ctx: Context): void {}

export async function runJob(_ctx: Context, _job: unknown): Promise<unknown> {
  throw new Error("Bake jobs arrive with the renderer core.");
}
