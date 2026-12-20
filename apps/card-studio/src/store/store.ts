// The open design (design.md section 4): one immutable project, a snapshot undo stack, edits
// coalesced by key, a selection, autosave with the md5 of the disk as the save's base, and
// outside edits merged in. Plain TypeScript, so node --test runs it with fake load and save.
import type { Project } from "../shared/project.ts";
import { merge } from "./merge.ts";

export interface StoreDeps {
  load(id: string): Promise<{ project: Project; md5: string }>;
  // rejects with {kind: "conflict"} when the disk no longer matches base
  save(id: string, project: Project, base: string | null): Promise<{ md5: string }>;
  notify(message: string): void;
  now?(): number;
}

export interface Snapshot {
  id: string | null;
  project: Project | null;
  selection: readonly string[];
  dirty: boolean;
  saving: boolean;
  error: string | null; // why the last save failed; cleared by the next one that works
  canUndo: boolean;
  canRedo: boolean;
}

// A drag or a slider press: move() shows values live without an undo step or a save, end()
// commits the last one as a single step.
export interface Gesture { move(next: Project): void; end(): void; cancel(): void }

export type Store = ReturnType<typeof createStore>;
type Step = { project: Project; selection: readonly string[] };

const UNDO_STEPS = 200;
const COALESCE_MS = 1000;
const AUTOSAVE_MS = 800;
const SAVE_TRIES = 3;

export function createStore(deps: StoreDeps) {
  const now = deps.now ?? Date.now;
  let id: string | null = null;
  let project: Project | null = null;
  let saved: Project | null = null; // what the disk holds as far as this window knows: the merge base
  let md5: string | null = null; // that disk version's md5: the save's base
  let selection: readonly string[] = [];
  let saving = false;
  let error: string | null = null;
  let undos: Step[] = [];
  let redos: Step[] = [];
  let lastKey: string | null = null;
  let lastAt = 0;
  let gestures = 0;
  let preview: Project | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let queue: Promise<unknown> = Promise.resolve();
  const listeners = new Set<() => void>();
  const liveListeners = new Set<() => void>();
  let snapshot = make();

  function make(): Snapshot {
    return { id, project, selection, dirty: project !== saved, saving, error, canUndo: undos.length > 0, canRedo: redos.length > 0 };
  }
  function emit() {
    snapshot = make();
    for (const listener of [...listeners, ...liveListeners]) listener();
  }
  const exists = (layer: string) => !!project?.layers.some(item => item.id === layer);
  function push() {
    undos.push({ project: project!, selection });
    if (undos.length > UNDO_STEPS) undos.shift();
  }
  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(() => void flush(), AUTOSAVE_MS);
  }
  // saves, loads and merges run one at a time, in order
  function serial<T>(work: () => Promise<T>): Promise<T> {
    const run = queue.then(work);
    queue = run.catch(() => undefined);
    return run;
  }

  // A newer disk version comes in as one undo step: as it is when nothing here is unsaved,
  // else merged with the unsaved edits, which win where both changed the same thing.
  function absorb(disk: { project: Project; md5: string }) {
    if (!project || !saved) return;
    const dirty = project !== saved;
    const next = dirty ? merge(saved, project, disk.project) : { value: disk.project, conflicts: [] };
    push();
    redos = [];
    lastKey = null;
    project = next.value;
    saved = disk.project;
    md5 = disk.md5;
    selection = selection.filter(exists);
    if (next.conflicts.length) deps.notify("This design changed outside Card Studio too. Your edits stay where both changed the same thing.");
    if (dirty) schedule();
    emit();
  }

  async function save(): Promise<boolean> {
    for (let attempt = 0; attempt < SAVE_TRIES; attempt++) {
      if (!id || !project || project === saved) return true;
      const sentId = id;
      const sending = project;
      saving = true;
      emit();
      try {
        const answer = await deps.save(sentId, sending, md5);
        saving = false;
        if (sentId === id) {
          saved = sending;
          md5 = answer.md5;
          error = null;
        }
        emit();
        return project === saved; // edits made during the save wait for the next one
      } catch (failure) {
        saving = false;
        if (sentId !== id) return false;
        try {
          if ((failure as { kind?: string })?.kind !== "conflict") throw failure;
          absorb(await deps.load(sentId)); // someone else saved since our base; try again on top
        } catch (reason) {
          error = (reason as Error)?.message ?? String(reason);
          emit();
          return false;
        }
      }
    }
    error = "Something keeps changing this design, so Card Studio could not save it.";
    emit();
    return false;
  }

  function flush(): Promise<boolean> {
    clearTimeout(timer);
    return serial(save);
  }

  function step(from: Step[], to: Step[]) {
    const back = from.pop();
    if (!back || !project) return;
    to.push({ project, selection });
    project = back.project;
    selection = back.selection.filter(exists);
    lastKey = null;
    schedule();
    emit();
  }

  function commit(next: Project | ((current: Project) => Project), key?: string): void {
    if (!project) return;
    const after = typeof next === "function" ? next(project) : next;
    if (after === project) return;
    const at = now();
    if (!key || key !== lastKey || at - lastAt > COALESCE_MS) push();
    lastKey = key ?? null;
    lastAt = at;
    redos = [];
    project = after;
    selection = selection.filter(exists);
    schedule();
    emit();
  }

  return {
    snapshot: () => snapshot,
    subscribe(listener: () => void) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    // the project as the canvas shows it: a gesture's live values, else the committed one
    live: () => preview ?? project,
    subscribeLive(listener: () => void) {
      liveListeners.add(listener);
      return () => { liveListeners.delete(listener); };
    },
    commit,
    gesture(): Gesture {
      const start = project;
      const key = `gesture-${++gestures}`;
      const notifyLive = () => { for (const listener of liveListeners) listener(); };
      return {
        move(next) {
          preview = next;
          notifyLive();
        },
        end() {
          const next = preview;
          preview = null;
          // an outside edit that landed meanwhile is kept under the gesture's values
          if (next && start && project) commit(project === start ? next : merge(start, next, project).value, key);
          notifyLive();
        },
        cancel() {
          preview = null;
          notifyLive();
        },
      };
    },
    undo: () => step(undos, redos),
    redo: () => step(redos, undos),
    select(ids: readonly string[]) {
      selection = ids.filter(exists);
      emit();
    },
    // resolves true once everything is on disk; call it before a switch, quit, bake, wear and the like
    flush,
    // switch designs; false when the current one could not be saved first
    async open(next: string): Promise<boolean> {
      if (!(await flush())) return false;
      return serial(async () => {
        const disk = await deps.load(next);
        id = next;
        project = saved = disk.project;
        md5 = disk.md5;
        selection = [];
        undos = [];
        redos = [];
        lastKey = null;
        preview = null;
        error = null;
        emit();
        return true;
      });
    },
    // project.json changed on disk; md5 equal to ours is this window's own save coming back
    outside(diskMd5: string): Promise<void> {
      return serial(async () => {
        if (!id || diskMd5 === md5) return;
        const sentId = id;
        const disk = await deps.load(sentId);
        if (sentId === id && disk.md5 !== md5) absorb(disk);
      });
    },
  };
}
