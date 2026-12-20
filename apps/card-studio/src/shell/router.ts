// Which section the window shows, by name or alias; the shell resolves it against the registry.
// Kept apart from the registry so a section can navigate without importing its own list.
import { useSyncExternalStore } from "react";

let current = "";
const listeners = new Set<() => void>();

export function navigate(name: string): void {
  if (!name || name === current) return;
  current = name;
  for (const listener of listeners) listener();
}

export const useRoute = (): string => useSyncExternalStore(listener => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}, () => current);
