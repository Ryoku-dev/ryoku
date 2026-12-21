// The project store contract (design.md R6, R19 to R23) and an in-memory fake. WP6 builds the
// real store on Go; the flows (WP7) and the AI chat panel (WP8) code against the fake meanwhile.
import { tr } from "./i18n.ts";
import type { Project } from "./project.ts";

export interface StoreConflict {
  md5: string | null;               // the newest md5 on disk ("theirs"); follows later writes, never stacks
  project: Project | null;          // their bytes, parsed; null when gone
  gone: boolean;                    // the folder or project.json disappeared
}
export interface ProjectStore {
  readonly id: string | null;
  readonly project: Project | null; // what the canvas shows, live gesture values included
  readonly revision: number;        // bumps on every change, local or outside
  readonly md5: string | null;      // the save base: md5 of exactly the bytes last read or written
  readonly dirty: boolean;
  readonly saving: boolean;
  readonly conflict: StoreConflict | null;
  readonly error: string | null;    // the last failed save, null after a good one
  readonly readOnly: string | null; // why editing is off (a missing capability, R23), else null
  readonly selection: readonly string[];  // layer ids
  readonly preview: Project | null; // an AI proposal shown over `project`; never saved, worn or shared
  subscribe(fn: () => void): () => void;
  open(id: string): Promise<void>;
  select(ids: readonly string[]): void;
  /** One undoable change. Changes with the same key within 1000 ms coalesce into one step. */
  change(key: string, edit: (p: Project) => Project): void;
  /** A gesture: changes between begin and commit show at once, form one undo step, and autosave waits. */
  begin(key: string): void;
  commit(): void;
  undo(): void;
  redo(): void;
  /** Resolves once the disk holds this revision; rejects with the reason while a conflict is open,
   *  the project is gone or the last save failed. Every action that reads the disk awaits it (R22). */
  flush(): Promise<void>;
  setPreview(candidate: Project | null): void; // dropped by any change, a gesture, an outside edit or open()
  applyPreview(): boolean;                     // the proposal as one undo step; false when it went stale
  resolve(choice: "theirs" | "mine" | "copy"): Promise<void>; // the conflict banner; "copy" opens the copy
  onOutside(fn: (revision: number) => void): () => void;      // an outside edit was adopted or raised a conflict
}
/** In-memory fake for tests: no Go, no disk. `outside` simulates another writer; `failNextSave` a refusal. */
export interface FakeProjectStore extends ProjectStore {
  outside(project: Project | null): void;  // null: the project was deleted
  failNextSave(reason: "conflict" | "error"): void;
  saves(): Project[];                       // what reached "disk", in order
}

const UNDO_STEPS = 200;
const COALESCE_MS = 1000;
const AUTOSAVE_MS = 800;
const CHANGED = () => tr("This design changed outside Card Studio. Choose which version to keep first.");
const GONE = () => tr("This design was deleted outside Card Studio. Save it as a new design first.");

// The fake's md5: FNV-1a of the JSON as 32 hex digits, the same for the same bytes
function hash(project: Project): string {
  const text = JSON.stringify(project);
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 0x01000193);
  return (h >>> 0).toString(16).padStart(32, "0");
}

type Step = { project: Project; selection: readonly string[] };
type Gesture = { stepped: boolean; ended: Promise<void>; end(): void };

/**
 * The store with one design open, over a fake disk of designs by id. Saves compare and swap on
 * the disk's md5 like `studio save --base`, and `outside` is another writer whose event waits
 * while a save of ours runs (R20). A gesture is always its own undo step.
 */
export function createFakeStore(start: Project, startId: string): FakeProjectStore {
  const disk = new Map<string, { project: Project; md5: string }>();
  const log: Project[] = [];
  function write(to: string, project: Project): string {
    const md5 = hash(project);
    disk.set(to, { project: structuredClone(project), md5 });
    return md5;
  }
  let id: string | null = startId;
  let project: Project | null = structuredClone(start);
  let md5: string | null = write(startId, project);
  let saved: Project | null = project; // the object the disk holds: dirty is project !== saved
  let revision = 0;
  let onDisk = 0; // the newest revision the disk holds
  let selection: readonly string[] = [];
  let undos: Step[] = [];
  let redos: Step[] = [];
  let lastKey: string | null = null;
  let lastAt = 0;
  let gesture: Gesture | null = null;
  let conflict: StoreConflict | null = null;
  let error: string | null = null;
  let preview: Project | null = null;
  let saving = false;
  let inflight: Promise<void> | null = null;
  let held = false; // an outside write landed while our save ran
  let failNext = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const listeners = new Set<() => void>();
  const outsiders = new Set<(revision: number) => void>();

  const emit = () => { for (const fn of [...listeners]) fn(); };
  const has = (layer: string) => !!project?.layers.some(item => item.id === layer);
  function touch() {
    revision++;
    preview = null;
    emit();
  }
  function set(next: Project | null) {
    project = next;
    selection = selection.filter(has);
    touch();
  }
  function push() {
    undos.push({ project: project!, selection });
    if (undos.length > UNDO_STEPS) undos.shift();
    redos = [];
    lastKey = null;
  }
  function schedule() {
    clearTimeout(timer);
    if (!conflict) timer = setTimeout(() => void save(), AUTOSAVE_MS);
  }

  // What the disk holds now against what this store knows: nothing new, theirs adopted while
  // clean, or the one conflict moved to the newest write.
  function absorb() {
    const theirs = disk.get(id!);
    const newest = theirs?.md5 ?? null;
    if (conflict ? conflict.md5 === newest : newest === md5) return;
    if (theirs && !conflict && project === saved) {
      push();
      saved = structuredClone(theirs.project);
      md5 = newest;
      set(saved);
      onDisk = revision;
    } else {
      conflict = theirs ? { md5: newest, project: structuredClone(theirs.project), gone: false } : { md5: null, project: null, gone: true };
      clearTimeout(timer);
      touch();
    }
    for (const fn of [...outsiders]) fn(revision);
  }

  async function send(): Promise<void> {
    if (!id || !project || project === saved || conflict || gesture) return;
    const sentId = id;
    const sending = project;
    const sentRevision = revision;
    const base = md5;
    saving = true;
    emit();
    await Promise.resolve(); // the disk answers later; edits made meanwhile stay dirty
    saving = false;
    if (sentId !== id) return emit();
    if (failNext) {
      failNext = false;
      error = "The fake disk refused the save.";
    } else if (disk.get(sentId)?.md5 !== base) {
      absorb();
    } else {
      md5 = write(sentId, sending);
      log.push(structuredClone(sending));
      saved = sending;
      onDisk = sentRevision;
      error = null;
    }
    if (held) {
      held = false;
      absorb();
    }
    if (!error && project !== saved) schedule();
    emit();
  }
  const save = (): Promise<void> => (inflight ??= send().finally(() => { inflight = null; }));

  async function flush(): Promise<void> {
    clearTimeout(timer);
    const target = revision;
    for (;;) {
      if (conflict) throw new Error(conflict.gone ? GONE() : CHANGED());
      if (!project || project === saved || onDisk >= target) return;
      if (gesture) {
        await gesture.ended;
        continue;
      }
      await save();
      if (error) throw new Error(error);
    }
  }

  function step(from: Step[], to: Step[]) {
    const back = from.pop();
    if (!back) return;
    to.push({ project: project!, selection });
    selection = back.selection;
    lastKey = null;
    set(back.project);
    schedule();
  }

  function commit() {
    if (!gesture) return;
    const { stepped, end } = gesture;
    gesture = null;
    end();
    if (stepped) schedule();
  }

  return {
    get id() { return id; },
    get project() { return project; },
    get revision() { return revision; },
    get md5() { return md5; },
    get dirty() { return project !== saved; },
    get saving() { return saving; },
    get conflict() { return conflict; },
    get error() { return error; },
    readOnly: null,
    get selection() { return selection; },
    get preview() { return preview; },
    subscribe(fn) {
      listeners.add(fn);
      return () => { listeners.delete(fn); };
    },
    onOutside(fn) {
      outsiders.add(fn);
      return () => { outsiders.delete(fn); };
    },
    // the open design is saved first: refused while a conflict is open or its save fails
    async open(next) {
      if (project) await flush();
      const found = disk.get(next);
      if (!found) throw new Error(tr("There is no design %1.", next));
      id = next;
      saved = structuredClone(found.project);
      md5 = found.md5;
      selection = [];
      undos = [];
      redos = [];
      lastKey = null;
      conflict = null;
      error = null;
      set(saved);
      onDisk = revision;
    },
    select(ids) {
      selection = ids.filter(has);
      emit();
    },
    change(key, edit) {
      if (!project) return;
      const next = edit(project);
      if (next === project) return;
      const at = Date.now();
      if (gesture ? !gesture.stepped : key !== lastKey || at - lastAt > COALESCE_MS) push();
      if (gesture) gesture.stepped = true;
      else lastKey = key;
      lastAt = at;
      set(next);
      if (!gesture) schedule();
    },
    begin() {
      commit();
      let end = () => {};
      const ended = new Promise<void>(resolve => { end = resolve; });
      gesture = { stepped: false, ended, end };
      if (preview) {
        preview = null;
        emit();
      }
    },
    commit,
    undo() { if (!gesture) step(undos, redos); },
    redo() { if (!gesture) step(redos, undos); },
    flush,
    setPreview(candidate) {
      preview = gesture ? null : candidate;
      emit();
    },
    applyPreview() {
      if (!preview || !project) return false;
      push();
      set(preview);
      schedule();
      return true;
    },
    async resolve(choice) {
      if (!conflict || !project) return;
      const theirs = conflict;
      if (choice === "mine") {
        if (theirs.gone) throw new Error(GONE());
        // saved over theirs by the person's choice: their md5 becomes the base
        saved = theirs.project;
        md5 = theirs.md5;
        conflict = null;
        error = null;
        emit();
        return flush();
      }
      conflict = null;
      error = null;
      if (choice === "copy") {
        // studio save <id> --copy: a new design holds the draft, missing source or not, and opens
        id = crypto.randomUUID().replace(/-/g, "").slice(0, 12);
        md5 = write(id, project);
        log.push(structuredClone(project));
        saved = project;
        touch();
        onDisk = revision;
      } else if (theirs.gone) {
        id = md5 = saved = null;
        undos = [];
        redos = [];
        set(null);
      } else {
        push();
        saved = theirs.project;
        md5 = theirs.md5;
        set(saved);
        onDisk = revision;
      }
    },
    outside(next) {
      if (!id) return;
      if (next) write(id, next);
      else disk.delete(id);
      if (saving) held = true; // R20: compared once our own write has answered
      else absorb();
    },
    // "conflict": another writer touched the file and the watcher has not said so yet
    failNextSave(reason) {
      const entry = id ? disk.get(id) : undefined;
      if (reason === "error") failNext = true;
      else if (entry) entry.md5 = `${entry.md5.slice(1)}f`;
    },
    saves: () => log.map(item => structuredClone(item)),
  };
}
