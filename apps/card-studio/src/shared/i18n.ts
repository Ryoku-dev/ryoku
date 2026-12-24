// Every word a person reads goes through tr: the English is the key of Ryoku's one catalogue
// (docs/i18n.md) and %1..%9 take the arguments. Main looks the words up as I18n.qml does
// (electron/i18n.mts), answers them on studio:words:get and sends the next ones on
// studio:words:changed, so the window follows the desktop's language with no restart.
import { useSyncExternalStore } from "react";
import { call, listen } from "./bridge.ts";

export interface Words { lang: string; dir: "ltr" | "rtl"; words: Record<string, string> }

let words: Record<string, string> = {};
let dir: Words["dir"] = "ltr";
let version = 0;
const listeners = new Set<() => void>();

/** The current language's text for an English key, or the key itself when it is missing.
 *  "Home\u0004page" is Home in one sense of the word, as in Ryoku's other apps; a language
 *  that has no word for that sense uses its plain one. */
export function tr(key: string, ...args: unknown[]): string {
  const plain = key.split("\u0004")[0];
  const found = [key, plain].find(k => Object.hasOwn(words, k) && words[k] !== key);
  const text = found === undefined ? plain : words[found];
  return text.replace(/%([1-9])/g, (all, n) => (Number(n) <= args.length ? String(args[Number(n) - 1]) : all));
}

/** The text direction of the current language, for the root's dir attribute. */
export const wordsDir = () => dir;

/** Redraw on a language change; call it once near the root. */
export function useWords(): number {
  return useSyncExternalStore(listener => (listeners.add(listener), () => listeners.delete(listener)), () => version);
}

// The page's own lang and dir follow too, so popups outside the shell's root mirror as well.
// Pages with no main behind them (the card's proof page) set their words here too.
export function setWords(next: Words): void {
  [words, dir, version] = [next.words, next.dir, version + 1];
  document.documentElement.lang = next.lang.replace("_", "-");
  document.documentElement.dir = next.dir;
  for (const listener of listeners) listener();
}

// Listen first, then ask, so no change can fall between the answer and the listening. Every
// page loads this, so a channel the preload refuses leaves English instead of a blank window.
// Node's tests have no window: their words stay the English keys.
if (typeof window !== "undefined" && window.studio) {
  try {
    listen<Words>("studio:words:changed", setWords);
    call<Words>("studio:words:get").then(setWords, () => undefined);
  } catch { /* English */ }
}
