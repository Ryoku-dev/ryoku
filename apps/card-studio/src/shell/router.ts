// Which section the window shows, by name or alias; the shell resolves it against the registry.
// Kept apart from the registry so a section can navigate without importing its own list.
import { useSyncExternalStore } from "react";

let current = "";
let visits = 0;
const listeners = new Set<() => void>();

// `again` is the rail's click on the place already shown: the place starts over (Your card on its
// Card tab, parity.md G23) without the route changing
export function navigate(name: string, again = false): void {
  if (!name) return;
  if (name === current) {
    if (!again) return;
    visits++;
  } else current = name;
  for (const listener of listeners) listener();
}

/** The name of the place shown, for code outside the page. */
export const here = () => current;
export const visitCount = () => visits;
export function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** Counts the rail's repeat clicks on the place shown. */
export const useVisits = (): number => useSyncExternalStore(subscribe, visitCount);

export const useRoute = (): string => useSyncExternalStore(listener => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}, () => current);
