// Your card's own undo of profile changes (design.md R33). Go writes; this keeps what was there
// before, merges the steps of one gesture, and hands the newest back to the window. A picture file
// is never undone: the QML could not, since a new picture of the same name overwrote the old bytes.
import { setProfile, unsetProfile } from "../../shared/api/profile.ts";

/** A profile value, as JSON carries it. */
export type Value = string | number | boolean | null | Value[] | { [key: string]: Value };
export interface Patch { set: [string, Value][]; gone: string[] }
export interface Step {
  key: string;            // what moved: one slider, one switch, one word
  label: string;          // the English words of the change, for its notice
  back: Patch;            // what to write to undo it
  forth: Patch;           // what to write to do it again
  at: number;             // when the gesture last moved it
  notice?: number;        // the toast that speaks for this step
}

// Changes.qml merges two changes of one setting under one label within 2500 ms, and keeps 50 steps
export const MERGE = 2500;
export const STEPS = 50;

/** A dotted setting, as `profile get` reads it. Nothing is there until it is written. */
export function pick(from: Value | undefined, path: string): Value | undefined {
  let at: Value | undefined = from;
  for (const name of path.split(".")) {
    if (at === undefined || at === null || typeof at !== "object" || Array.isArray(at) || !Object.hasOwn(at, name)) return undefined;
    at = at[name] as Value;
  }
  return at;
}

const kept = (patch: Patch, paths: string[]) => ({
  set: patch.set.filter(([path]) => !paths.includes(path)),
  gone: patch.gone.filter(path => !paths.includes(path)),
});

// a gesture that moves the same setting again keeps the value from before it started
const before = (older: Patch, newer: Patch, paths: string[]): Patch => {
  const left = kept(older, paths);
  return { set: [...left.set, ...newer.set], gone: [...left.gone, ...newer.gone] };
};

export class Undo {
  private back: Step[] = [];
  private forth: Step[] = [];
  private read: () => Value | undefined;
  private onStep: (step: Step) => void;
  private now: () => number;
  private write: (patch: Patch) => Promise<void>;

  constructor(
    /** The card's profile as the window sees it now, before a write lands. */
    read: () => Value | undefined,
    onStep: (step: Step) => void = () => undefined,
    now: () => number = () => performance.now(),
    /** How a patch reaches Go; the tests keep their own list of what was written.
     *  shortcut: one writer for the whole area; if a second one appears, pass it here.
     */
    send: (patch: Patch) => Promise<void> = apply,
  ) { [this.read, this.onStep, this.now, this.write] = [read, onStep, now, send]; }

  get canUndo() { return this.back.length > 0; }
  get canRedo() { return this.forth.length > 0; }
  get steps() { return this.back; }

  /** Write a setting as one undo step, folding it into the step before it while the same key moves. */
  async set(pairs: [string, Value][], label: string, key = pairs.map(([path]) => path).join("+")): Promise<Step> {
    const paths = pairs.map(([path]) => path);
    const was: Patch = { set: [], gone: [] };
    for (const [path] of pairs) {
      const old = pick(this.read(), path) ?? null;
      if (old === null) was.gone.push(path);
      else was.set.push([path, old]);
    }
    const last = this.back[0];
    const merged = !!last && last.key === key && this.now() - last.at < MERGE;
    const step: Step = merged
      ? { ...last, label, at: this.now(), back: before(last.back, was, paths), forth: { set: pairs, gone: [] } }
      : { key, label, back: was, forth: { set: pairs, gone: [] }, at: this.now() };
    await this.write(step.forth);
    this.back = [step, ...this.back.filter(entry => entry !== last)].slice(0, STEPS);
    this.forth = [];
    this.onStep(step);
    return step;
  }

  /** One step back: the settings return to what they were, never the picture file. */
  async undo(): Promise<Step | null> {
    const [step, ...rest] = this.back;
    if (!step) return null;
    [this.back, this.forth] = [rest, [step, ...this.forth]];
    await this.write(step.back);
    return step;
  }

  async redo(): Promise<Step | null> {
    const [step, ...rest] = this.forth;
    if (!step) return null;
    [this.forth, this.back] = [rest, [step, ...this.back]];
    await this.write(step.forth);
    return step;
  }
}

async function apply(patch: Patch) {
  if (patch.set.length) await setProfile(patch.set);
  for (const path of patch.gone) await unsetProfile(path);
}
