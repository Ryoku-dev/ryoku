// Your card's writes and its own undo (design.md R33), with the notice each change gets (parity.md
// G20): "%1 changed" with Undo, one drag updating its own notice instead of stacking new ones, and
// undoing closing it. Go is the only writer, so a step records what the profile held before it.
import { useCallback, useSyncExternalStore } from "react";
import { tr } from "../../shared/i18n.ts";
import { dismiss, toast } from "../../shell/toasts.tsx";
import { current } from "./card.ts";
import { heroOf } from "./hero.ts";
import { Undo, type Value } from "./undo.ts";
import type { Hero } from "../../shared/api/card.ts";

let changed = 0;
const listeners = new Set<() => void>();
const tell = () => { changed++; for (const listener of listeners) listener(); };

const steps = new Undo(
  () => (current()?.profile ?? {}) as Value,
  step => {
    // one notice per setting: a drag of the same setting takes the place of the last one
    if (step.notice) dismiss(step.notice);
    step.notice = toast(tr("%1 changed", tr(step.label)), { action: { label: tr("Undo"), run: () => void back() } });
    tell();
  },
);

/** One change, named by the words that describe it. */
async function put(pairs: [string, Value][], label: string, key = label) {
  try { await steps.set(pairs, label, key); } catch (error) { toast((error as Error).message, { error: true }); }
}

/** Back one step, and the notice goes with it (parity.md G20). */
async function back() {
  const step = await steps.undo().catch(() => null);
  if (step) {
    if (step.notice) dismiss(step.notice);
    tell();
  }
  return step;
}

async function again() {
  if (await steps.redo().catch(() => null)) tell();
}

// the whole hero object, as CardEditor.qml's setHero writes it: one setting, one step
function heroPairs(patch: Partial<Hero>): [string, Value][] {
  const fields: [string, Value][] = [];
  for (const [name, value] of Object.entries({ ...heroOf(current()?.profile.hero), ...patch })) {
    if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") fields.push([name, value]);
  }
  return [["hero", Object.fromEntries(fields)]];
}

export function useEdits() {
  useSyncExternalStore(listener => {
    listeners.add(listener);
    return () => { listeners.delete(listener); };
  }, () => changed);
  return {
    card: current(),
    set: useCallback((path: string, value: Value, label: string) => put([[path, value]], label), []),
    setHero: useCallback((patch: Partial<Hero>, label: string) => put(heroPairs(patch), label), []),
    undo: back, redo: again,
    canUndo: steps.canUndo, canRedo: steps.canRedo,
  };
}

/** For the places that write without a view of their own. */
export const edits = { put, back, again, heroPairs, steps };
