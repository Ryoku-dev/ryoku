// Every word a person reads goes through tr("English"): the English is the key of Ryoku's one
// catalogue (docs/i18n.md), %1..%9 take the arguments. WP12 loads the catalogue and follows the
// language live; until then every word is the English key.
import { useSyncExternalStore } from "react";

let words: Record<string, string> = {};
let dir: "ltr" | "rtl" = "ltr";
let version = 0;
const listeners = new Set<() => void>();

export function tr(key: string, ...args: unknown[]): string {
  const text = words[key] || key;
  return text.replace(/%([1-9])/g, (all, n) => (Number(n) <= args.length ? String(args[Number(n) - 1]) : all));
}

/** The text direction of the current language, for the root's dir attribute. */
export const wordsDir = () => dir;

/** Replace the catalogue (main's studio:words); every component using useWords redraws. */
export function setWords(next: { words: Record<string, string>; dir: "ltr" | "rtl" }): void {
  [words, dir, version] = [next.words, next.dir, version + 1];
  for (const listener of listeners) listener();
}

/** Redraw on a language change; call it once near the root. */
export function useWords(): number {
  return useSyncExternalStore(listener => (listeners.add(listener), () => listeners.delete(listener)), () => version);
}
