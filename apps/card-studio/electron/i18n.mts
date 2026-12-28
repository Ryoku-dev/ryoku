// Card Studio's words, found and looked up as ryoku/ui/Singletons/I18n.qml does it, so the app
// speaks the desktop's language (docs/i18n.md). Main answers them on studio:words:get and sends
// the next ones on studio:words:changed whenever the language or a catalogue changes on disk, so
// the window follows a language change with no restart. Pure Node: the tests import it as it is.
import { readFileSync, statSync, watch, type FSWatcher } from "node:fs";
import { join } from "node:path";
import { xdg } from "./paths.mts";

export interface Words { lang: string; dir: "ltr" | "rtl"; words: Record<string, string> }
interface Language { code: string; name?: string; native?: string; dir?: string; also?: string[] }

let current: Words = { lang: "en", dir: "ltr", words: {} };

/** Main's own words: the English key when the word is missing, %1..%9 for the arguments. */
export function tr(key: string, ...args: unknown[]): string {
  const text = Object.hasOwn(current.words, key) ? current.words[key] : key;
  return text.replace(/%([1-9])/g, (all, n) => (Number(n) <= args.length ? String(args[Number(n) - 1]) : all));
}

// shell.json holds a code, an English or a native name from langs.json, or a regional spelling
// ("es-ES", "zh-CN"): exact, then hyphens as underscores, then the base language. "" means auto.
// I18n.qml reads "Auto" as a language with no catalogue (English); here it is auto, as in Go.
export function fold(value: string, langs: Language[]): string {
  if (!value || value.toLowerCase() === "auto") return "";
  const names = new Map(langs.flatMap(lang => [lang.code, lang.name, lang.native, ...(lang.also ?? [])].map(name => [name, lang.code] as const)));
  return names.get(value) ?? names.get(value.replaceAll("-", "_")) ?? names.get(value.split(/[-_]/)[0]) ?? "";
}

// I18n.qml's catalogDirs: the first of these that holds langs.json is the catalogue
const folders = () => [process.env.RYOKU_I18N_DIR, join(xdg.data(), "ryoku", "i18n"), "/usr/share/ryoku/i18n"]
  .filter((dir): dir is string => !!dir);

// null when langs.json cannot be read, so the next folder is tried; [] when it is not a table
function languages(dir: string): Language[] | null {
  let text: string;
  try { text = readFileSync(join(dir, "langs.json"), "utf8"); } catch { return null; }
  try {
    const list = (JSON.parse(text) as { languages?: unknown } | null)?.languages;
    return Array.isArray(list) ? list.filter((lang): lang is Language => typeof lang?.code === "string") : [];
  } catch {
    return [];
  }
}

// The last good language of each shell.json. While the file cannot be read or is not a JSON
// object (a hand edit caught half way), the settings daemon and the Hub keep their last good
// settings, so the language in force stays here too. With none yet it is auto.
const good = new Map<string, string>();
function setting(): string {
  const path = join(xdg.config(), "ryoku", "shell.json");
  try {
    const settings: unknown = JSON.parse(readFileSync(path, "utf8"));
    if (settings && typeof settings === "object" && !Array.isArray(settings)) {
      const value = (settings as { language?: unknown }).language;
      good.set(path, typeof value === "string" ? value : "");
    }
  } catch { /* keep the last good one */ }
  return good.get(path) ?? "";
}

// LC_ALL, then LC_MESSAGES, then LANG, without ".UTF-8" or "@euro", as docs/i18n.md and the Go
// runtime read them. Qt.locale() reads these three in the same order (Qt 6.12, measured), but a
// LANGUAGE that names another language wins there, which Go and this do not follow.
const systemLocale = () => (process.env.LC_ALL || process.env.LC_MESSAGES || process.env.LANG || "").split(/[.@]/)[0];

// A language's catalogue is over 1 MB, so a file is parsed again only when it changed. A missing
// or broken file is no words, the same NONE each time, so "nothing changed" is a plain compare.
const NONE: Record<string, string> = Object.freeze({}) as Record<string, string>;
const parsed = new Map<string, { stamp: string; words: Record<string, string> }>();
function catalogue(path: string): Record<string, string> {
  let stamp: string;
  try {
    const info = statSync(path);
    stamp = `${info.ino}:${info.size}:${info.mtimeMs}`;
  } catch {
    return NONE;
  }
  const known = parsed.get(path);
  if (known?.stamp === stamp) return known.words;
  let words = NONE;
  try {
    const map: unknown = JSON.parse(readFileSync(path, "utf8"));
    if (map && typeof map === "object" && !Array.isArray(map)) words = usable(map as Record<string, unknown>);
  } catch { /* unreadable or not JSON: no words */ }
  parsed.set(path, { stamp, words });
  return words;
}

// An empty or non-text entry is a missing word. Ryoku's catalogues have none, so the map is
// copied only when one must go: copying 15,000 words takes longer than parsing them.
function usable(map: Record<string, unknown>): Record<string, string> {
  const bad = (text: unknown) => typeof text !== "string" || text === "";
  for (const key in map) {
    if (bad(map[key])) return Object.fromEntries(Object.entries(map).filter(([, text]) => !bad(text))) as Record<string, string>;
  }
  return map as Record<string, string>;
}

interface Found { lang: string; dir: "ltr" | "rtl"; shipped: Record<string, string>; generated: Record<string, string> }
let last: Found | null = null;

// the words in force, as I18n.qml's lang, rtl and tr() resolve them; true when they changed
function refresh(): boolean {
  let root: string | null = null;
  let langs: Language[] = [];
  for (const dir of folders()) {
    const table = languages(dir);
    if (!table) continue;
    [root, langs] = [dir, table];
    break;
  }
  const lang = fold(setting(), langs) || fold(systemLocale(), langs) || "en";
  // English keys are the English words, so en.json is never read (nor is it by I18n.qml)
  const shipped = root && lang !== "en" ? join(root, `${lang}.json`) : "";
  // a language made on this machine (ryoku-i18n llm) or a person's fixes win over Ryoku's
  const generated = join(xdg.config(), "ryoku", "i18n", `${lang}.json`);
  const next: Found = {
    lang,
    dir: langs.some(row => row.code === lang && row.dir === "rtl") ? "rtl" : "ltr",
    shipped: shipped ? catalogue(shipped) : NONE,
    generated: catalogue(generated),
  };
  // only the language in force stays parsed, so switching languages does not pile them up
  for (const path of parsed.keys()) if (path !== shipped && path !== generated) parsed.delete(path);
  const before = last;
  if (before && (["lang", "dir", "shipped", "generated"] as const).every(key => next[key] === before[key])) return false;
  last = next;
  // merged only when both have words: Ryoku's catalogue alone is used as parsed
  const words = next.generated === NONE ? next.shipped : next.shipped === NONE ? next.generated : { ...next.shipped, ...next.generated };
  current = { lang, dir: next.dir, words };
  return true;
}

// The shell writes many files beside shell.json; only it and the generated folder appearing
// matter there. Files are renamed over, so folders are watched, and each look watches them
// again, so a folder made, removed or made again after the start is followed too.
const places = (): [string, (name: string | null) => boolean][] => [
  [join(xdg.config(), "ryoku"), name => !name || name === "shell.json" || name === "i18n"],
  ...[join(xdg.config(), "ryoku", "i18n"), ...folders()].map(dir => [dir, () => true] as [string, () => boolean]),
];

/** Reads the words in force, then calls `changed` with the new ones after every change. */
function followWords(changed: (words: Words) => void): () => void {
  let watchers: FSWatcher[] = [];
  let timer: NodeJS.Timeout | undefined;
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(look, 150);
  };
  function arm(): void {
    for (const watcher of watchers) watcher.close();
    watchers = places().flatMap(([dir, matters]) => {
      try {
        const watcher = watch(dir, (_event, name) => { if (matters(name)) soon(); });
        watcher.on("error", soon);
        return [watcher];
      } catch {
        return []; // not there (yet)
      }
    });
  }
  // watch before reading, so a change that lands during the read brings another look
  function look(): void {
    arm();
    if (refresh()) changed(current);
  }
  arm();
  refresh();
  return () => {
    clearTimeout(timer);
    for (const watcher of watchers) watcher.close();
  };
}

// ipc/context.mts's Context fits this. Its type is not imported: test/sandbox.test.ts reads
// imports as text, and that one leads to the ryoku-hub runner.
interface Channels { handle(channel: string, answer: () => Words): void; send(channel: string, words: Words): void }

/** studio:words:get answers {lang, dir, words}; studio:words:changed carries the next ones. */
export function registerWords(ctx: Channels): () => void {
  ctx.handle("studio:words:get", () => current);
  return followWords(words => ctx.send("studio:words:changed", words));
}
