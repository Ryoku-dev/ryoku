// The shapes and icons that ship with Card Studio, ported from ryoku/hub/quickshell/studio/editor/
// Library.qml at 324f8fda8: studio://library/manifest.json read once, a search and a credit line.
import { useSyncExternalStore } from "react";
import { tr } from "../shared/i18n.ts";
import type { Motion } from "../shared/project.ts";

export interface Piece { id: string; kind: "shape" | "icon"; name: string; category: string; set: string; author: string; license: string; haystack: string }
export interface Moving { id: string; name: string; item: string; kind: "shape" | "icon"; motion: Motion[] }
interface Manifest {
  sets?: { id: string; author?: string; license?: string }[];
  categories?: { id: string; name?: string }[];
  items?: { id: string; set?: string; name?: string; category?: string; tags?: string[]; author?: string; file?: string }[];
  animated?: { id: string; name?: string; item: string; motion?: Motion[] }[];
}
export interface Library { ready: boolean; error: string; items: Piece[]; categories: { id: string; name: string }[]; animated: Moving[]; byId: Map<string, Piece> }

let library: Library = { ready: false, error: "", items: [], categories: [], animated: [], byId: new Map() };
const listeners = new Set<() => void>();
let asked = false;

function take(m: Manifest): Library {
  const sets = new Map((m.sets ?? []).map(set => [set.id, set]));
  const items: Piece[] = (m.items ?? []).map(it => {
    const set = sets.get(it.set ?? "") ?? { author: "", license: "" };
    return {
      id: it.id, kind: it.set === "shape" ? "shape" : "icon", name: it.name || it.id, category: it.category ?? "", set: it.set ?? "",
      author: it.author || set.author || "", license: set.license || "",
      haystack: [it.name ?? "", it.id, ...(it.tags ?? [])].join(" ").toLowerCase(),
    };
  });
  const byId = new Map(items.map(it => [it.id, it]));
  return {
    ready: true, error: "", items, byId,
    categories: (m.categories ?? []).map(c => ({ id: c.id, name: c.name || c.id })),
    animated: (m.animated ?? []).filter(a => byId.has(a.item)).map(a => ({
      id: a.id, name: a.name || byId.get(a.item)!.name, item: a.item, kind: byId.get(a.item)!.kind, motion: a.motion ?? [],
    })),
  };
}

function load() {
  if (asked) return;
  asked = true;
  fetch("studio://library/manifest.json").then(r => r.ok ? r.json() : Promise.reject(new Error(String(r.status)))).then(
    (m: Manifest) => { library = take(m); },
    () => { library = { ...library, ready: true, error: tr("The shapes and icons could not be loaded. Reinstall Ryoku, then open Card Studio again.") }; },
  ).finally(() => { for (const fn of [...listeners]) fn(); });
}

export const useLibrary = (): Library => useSyncExternalStore(fn => {
  listeners.add(fn);
  load();
  return () => { listeners.delete(fn); };
}, () => library);
export const pieceOf = (id: string): Piece | null => library.byId.get(id) ?? null;

// every word must appear in the name, id or tags; names that start with the first word come first
export function search(items: readonly Piece[], text: string, category: string): Piece[] {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  const hits = items.filter(it => (!category || it.category === category) && words.every(w => it.haystack.includes(w)));
  if (!words.length) return hits;
  const lead = hits.filter(it => it.name.toLowerCase().startsWith(words[0]));
  return [...lead, ...hits.filter(it => !it.name.toLowerCase().startsWith(words[0]))];
}

export function credit(id: string): string {
  const it = library.byId.get(id);
  if (!it) return "";
  return it.author ? tr("%1 by %2, %3", it.name, it.author, it.license) : tr("%1, %2", it.name, it.license);
}
