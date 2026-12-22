// Your card's profile writes, apart from the IPC envelope (WP10a). Go owns profile.json and the
// picture beside it, so this only builds what ryoku-hub runs. Pure Node, so the tests run it
// against a fake ryoku-hub on PATH.
import { run } from "./hub.mts";

// path=value as `profile set` takes it; the editor only ever writes these shapes
export const PATH = /^[a-zA-Z][a-zA-Z0-9]*(\.[a-zA-Z][a-zA-Z0-9]*)?$/;
const LIST = new Set(["text.epithets", "text.verse"]);

// text.* stays words to Go, so a name may read as a number; everything else is JSON
export function argument(path: string, value: unknown): string {
  if (typeof value === "string" && path.startsWith("text.") && !LIST.has(path)) return `${path}=${value}`;
  return `${path}=${JSON.stringify(value ?? null)}`;
}

// Your card, Back to stock and its undo, a received card's picture and the Badge tab all write the
// profile through this one call; Go owns profile.json, so nothing here is sent anywhere.
export async function profileRun(args: string[], options: Parameters<typeof run>[1] = {}) {
  return run(["profile", ...args], options);
}
