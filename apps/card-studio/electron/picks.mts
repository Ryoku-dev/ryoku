// The paths main hands to ryoku-hub on the window's word: only ones the person chose in a file
// or folder dialog, or Electron wrote for them (a paste). A name the window made up is refused.
import { HubError } from "./hub.mts";

const chosen = new Set<string>();

export function grant<T extends string | null>(path: T): T {
  if (path) {
    chosen.delete(path);
    chosen.add(path);
    if (chosen.size > 64) chosen.delete(chosen.values().next().value!);
  }
  return path;
}

/** Whether the person chose this path, for a caller that has its own words to refuse in. */
export const isGranted = (value: unknown): boolean => typeof value === "string" && chosen.has(value);

export function granted(value: unknown): string {
  if (typeof value === "string" && chosen.has(value)) return value;
  throw new HubError("Choose that file again.", "input");
}
