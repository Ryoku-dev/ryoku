// Which card the Binder shows, kept apart from the page so an arrival can open one from anywhere.
import { useSyncExternalStore } from "react";
import { navigate } from "../../shell/router.ts";

/** `arrived` counts additions: a card that just came in turns over once. */
interface Shown { id: string | null; note: string; arrived: number }
let shown: Shown = { id: null, note: "", arrived: 0 };
const listeners = new Set<() => void>();

export function pick(id: string | null, note = "", arrived = shown.arrived): void {
  shown = { id, note, arrived };
  for (const listener of listeners) listener();
}
/** A card was just added: open the Binder on it. */
export function showArrived(id: string, note: string): void {
  pick(id, note, shown.arrived + 1);
  navigate("binder");
}
export const useShown = (): Shown => useSyncExternalStore(listener => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}, () => shown);
