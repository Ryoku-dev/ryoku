// The open design on Go (design.md R6, R19 to R23): the ProjectStore contract of
// src/shared/store.ts over `ryoku-hub studio`, after editor/Project.qml at cs/base 324f8fda8.
// Every save is `studio save <id> --base <md5>` and adopts the md5 it answers; nothing is merged.
// Plain TypeScript with its calls injected, so node --test runs it against a fake disk.
import * as Studio from "@hub/studio/editor/Studio.js";
import type { ProjectChanged } from "../shared/api/core.ts";
import { tr } from "../shared/i18n.ts";
import type { Project } from "../shared/project.ts";
import type { ProjectStore, StoreConflict } from "../shared/store.ts";

// `studio video get` (R40): media stays out of project.json and undo
export interface Video { revision: string; durationMs: number; width: number; height: number; audio: boolean; bytes: number; posterMs: number; cover?: string | null } // cover: studio://project/<id>/video/poster.png?v=<revision>

export interface StoreDeps {
  load(id: string): Promise<{ project: Project; md5: string }>; // studio:core:load, which also starts the watcher
  // rejects with kind "conflict" and data.md5 when the disk moved, or Go's words
  save(id: string, project: Project, base: string | null): Promise<{ md5: string }>;
  copy(id: string, project: Project): Promise<{ id: string; md5: string; dropped: string[] }>; // studio save <id> --copy
  video(id: string): Promise<Video | null>;
  now?(): number;
}

export interface EditorStore extends ProjectStore {
  readonly canUndo: boolean;
  readonly canRedo: boolean;
  readonly gesturing: boolean;
  /** The design as a drag shows it: set by drag(), null at rest. Nothing that reads the store is told. */
  readonly live: Project | null;
  /** change() for a pointer gesture: the edit shows through `live` and reaches `project` once, at commit. */
  drag(key: string, edit: (project: Project) => Project): void;
  /** Called on every drag() and when a drag ends; for what draws the design itself. */
  subscribeLive(fn: () => void): () => void;
  readonly video: Video | null;
  readonly videoFailed: boolean; // the saved video could not be verified: sharing waits for a new one
  setReadOnly(reason: string | null): void;
  /** studio:project:changed for the open design: buffered while an own write runs (R20). */
  disk(event: ProjectChanged): void;
  /** project.json was touched without new bytes, as `studio video set` does. `video` marks the
   * video folder: a touch that leaves it alone, as every save does, reads nothing again. */
  touched(id: string, video?: string): void;
  /** change() for an answer asked of design `asked`: false, and nothing changes, once another is open. */
  changeFor(asked: string, key: string, edit: (project: Project) => Project): boolean;
  refreshVideo(): Promise<void>;
  /** A new design starts with nothing to undo: what the studio did to make it is not the person's. */
  forgetHistory(): void;
  dismiss(): void; // the person closed the error notice
}

const UNDO_STEPS = Studio.LIMITS.undo;
const COALESCE_MS = 1000;
const AUTOSAVE_MS = 800;
const GONE_WORDS = "this project no longer exists";
const CHANGED = () => tr("This design changed outside Card Studio. Choose which version to keep first.");
const GONE = () => tr("This design was deleted outside Card Studio. Save it as a new design first.");

type Step = { project: Project; selection: readonly string[] };
type Gesture = { stepped: boolean; ended: Promise<void>; end(): void };
const failure = (error: unknown) => error as { kind?: string; message?: string; data?: { md5?: string } };

// Go's own words for a save that failed, as Project.qml's explain() puts them
function explain(error: unknown): string {
  const why = failure(error)?.message ?? String(error);
  if (why === "busy") return tr("This design is already being packed. Wait for it to finish and try again.");
  return `${tr("Your changes could not be saved.")} ${why}`.trim();
}

export function createProjectStore(deps: StoreDeps): EditorStore {
  const now = deps.now ?? Date.now;
  let id: string | null = null;
  let project: Project | null = null;
  let saved: Project | null = null; // the object the disk holds: dirty is project !== saved
  let md5: string | null = null;    // the bytes last read or written: the next save's base
  let revision = 0;
  let onDisk = 0;                   // the newest revision the disk holds
  let selection: readonly string[] = [];
  let undos: Step[] = [];
  let redos: Step[] = [];
  let lastKey = "";
  let lastAt = 0;
  let gesture: Gesture | null = null;
  let conflict: StoreConflict | null = null;
  let error: string | null = null;
  let readOnly: string | null = null;
  let preview: Project | null = null;
  let saving = false;
  let inflight: Promise<void> | null = null;
  let writes = 0;                   // own writes (and loads) queued or running: events wait (R20)
  let held: ProjectChanged[] = [];
  // states the disk has moved past: the bases this window's saves were sent with. An event
  // carrying one is a late read of an older state, not someone else's write
  let stale: string[] = [];
  let video: Video | null = null;
  let videoFailed = false;
  let videoAsked = 0;
  let videoMark: string | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let dragging: { key: string; edit: (project: Project) => Project } | null = null;
  let live: Project | null = null;
  const listeners = new Set<() => void>();
  const liveListeners = new Set<() => void>();
  const outsiders = new Set<(revision: number) => void>();

  const emit = () => { for (const fn of [...listeners]) fn(); };
  const emitLive = () => { for (const fn of [...liveListeners]) fn(); };
  const heard = () => { for (const fn of [...outsiders]) fn(revision); };
  const has = (layer: string) => !!project?.layers.some(item => item.id === layer);
  function touch() {
    revision++;
    preview = null;
    emit();
  }
  // a swap of the open design: a drag in hand or its gesture would otherwise land on the new one
  function drop() {
    dragging = null;
    if (live) {
      live = null;
      emitLive();
    }
    gesture?.end();
    gesture = null;
  }
  function set(next: Project | null) {
    project = next;
    live = null;
    selection = selection.filter(has);
    touch();
  }
  function push() {
    undos.push({ project: project!, selection });
    if (undos.length > UNDO_STEPS) undos.shift();
    redos = [];
    lastKey = "";
  }
  function schedule() {
    clearTimeout(timer);
    if (!conflict && !readOnly) timer = setTimeout(() => void save(), AUTOSAVE_MS);
  }
  function raise(next: StoreConflict) {
    conflict = next;
    clearTimeout(timer);
    touch();
  }
  // Every commit releases parts moved to another plane than their parent (Project.qml commit)
  const released = (next: Project) => next.layers !== project?.layers && next.layers.some(l => l.parentPart)
    ? { ...next, layers: Studio.releaseParts(next.layers) } : next;

  // One disk state of the open design against what this store knows: its own write coming back,
  // nothing new, theirs adopted while clean, or the one conflict moved to the newest write.
  function absorb(event: ProjectChanged) {
    if (event.id !== id) return;
    if ("gone" in event) {
      if (!conflict?.gone) {
        raise({ md5: null, project: null, gone: true });
        heard();
      }
      return;
    }
    if (!conflict && event.md5 === md5) {
      stale = []; // the watcher caught up with this window's newest write
      return;
    }
    if (stale.includes(event.md5) || conflict?.md5 === event.md5 && (conflict.project || !event.project)) return;
    if (!conflict && event.project && project === saved && !dragging) {
      push();
      saved = event.project;
      md5 = event.md5;
      set(saved);
      onDisk = revision;
    } else {
      raise({ md5: event.md5, project: event.project, gone: false });
    }
    heard();
    void refreshVideo();
  }
  function release() {
    if (writes > 0) return;
    const waiting = held;
    held = [];
    for (const event of waiting) absorb(event);
  }

  async function send(): Promise<void> {
    if (!id || !project || project === saved || conflict || gesture || readOnly) return;
    const sentId = id;
    const sending = project;
    const sentRevision = revision;
    saving = true;
    writes++;
    if (md5) stale.push(md5);
    emit();
    try {
      const answer = await deps.save(sentId, sending, md5);
      if (sentId !== id) return;
      md5 = answer.md5;
      saved = sending;
      onDisk = sentRevision;
      error = null;
    } catch (failed) {
      if (sentId !== id) return;
      const { kind, message, data } = failure(failed);
      if (kind === "conflict") raise({ md5: data?.md5 ?? null, project: null, gone: false });
      else if (message === GONE_WORDS) raise({ md5: null, project: null, gone: true });
      else error = explain(failed);
    } finally {
      saving = false;
      writes--;
      release();
      if (!error && project !== saved) schedule();
      emit();
    }
  }
  const save = (): Promise<void> => (inflight ??= send().finally(() => { inflight = null; }));

  async function flush(): Promise<void> {
    clearTimeout(timer);
    const target = revision;
    for (;;) {
      if (conflict) throw new Error(conflict.gone ? GONE() : CHANGED());
      if (!project || project === saved || onDisk >= target) {
        // Undo can make the project the saved object while its newer write is still in flight
        if (inflight) await inflight;
        else return;
        continue;
      }
      if (readOnly) throw new Error(readOnly);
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
    if (!back || !project) return;
    to.push({ project, selection });
    selection = back.selection;
    lastKey = "";
    set(back.project);
    schedule();
  }

  function change(key: string, edit: (current: Project) => Project) {
    if (!project || readOnly) return;
    const next = edit(project);
    if (next === project) return;
    const at = now();
    if (gesture ? !gesture.stepped : !key || key !== lastKey || at - lastAt > COALESCE_MS) push();
    if (gesture) gesture.stepped = true;
    else lastKey = key;
    lastAt = at;
    set(released(next));
    if (!gesture) schedule();
  }

  // the pointer's edit, shown at once through `live` and applied to the project as one change
  function drag(key: string, edit: (current: Project) => Project) {
    if (!gesture) return change(key, edit);
    if (!project || readOnly) return;
    dragging = { key, edit };
    live = released(edit(project));
    emitLive();
  }

  function commit() {
    if (!gesture) return;
    if (dragging) {
      const { key, edit } = dragging;
      dragging = null;
      change(key, edit);
      live = null;
      emitLive();
    }
    gesture.end();
    gesture = null;
    // an autosave that came due during the gesture waited for it
    if (project !== saved) schedule();
    emit();
  }

  // a load of `next`, with watcher events for it held until its answer is in (the watcher starts inside it)
  async function read(next: string) {
    writes++;
    let loaded = false;
    try {
      const answer = await deps.load(next);
      loaded = true;
      return answer;
    } finally {
      writes--;
      if (!loaded) release();
    }
  }
  function adopt(next: string, loaded: { project: Project; md5: string }, history: Step[]) {
    clearTimeout(timer);
    drop();
    id = next;
    saved = loaded.project;
    md5 = loaded.md5;
    stale = [];
    selection = [];
    undos = history;
    redos = [];
    lastKey = "";
    conflict = null;
    error = null;
    video = null;
    videoFailed = false;
    videoMark = undefined;
    set(saved);
    onDisk = revision;
    release();
    void refreshVideo();
  }

  async function refreshVideo(): Promise<void> {
    const asked = id;
    if (!asked) return;
    const request = ++videoAsked;
    let answer: Video | null = null;
    let failed: unknown = null;
    try {
      answer = await deps.video(asked);
    } catch (reason) {
      failed = reason;
    }
    if (asked !== id || request !== videoAsked) return;
    const gone = failure(failed)?.message === GONE_WORDS;
    // a video deleted with its design still blocks sharing; a design without one was only deleted
    videoFailed = !!failed && (!gone || videoFailed || !!video);
    video = answer?.revision ? answer : null;
    if (gone && !conflict?.gone) {
      raise({ md5: null, project: null, gone: true });
      heard();
    }
    emit();
  }

  return {
    get id() { return id; },
    get project() { return project; },
    get revision() { return revision; },
    get md5() { return md5; },
    get dirty() { return project !== saved || !!dragging; },
    get saving() { return saving; },
    get conflict() { return conflict; },
    get error() { return error; },
    get readOnly() { return readOnly; },
    get selection() { return selection; },
    get preview() { return preview; },
    get canUndo() { return undos.length > 0; },
    get canRedo() { return redos.length > 0; },
    get gesturing() { return !!gesture; },
    get live() { return live; },
    get video() { return video; },
    get videoFailed() { return videoFailed; },
    subscribe(fn) {
      listeners.add(fn);
      return () => { listeners.delete(fn); };
    },
    subscribeLive(fn) {
      liveListeners.add(fn);
      return () => { liveListeners.delete(fn); };
    },
    drag,
    onOutside(fn) {
      outsiders.add(fn);
      return () => { outsiders.delete(fn); };
    },
    setReadOnly(reason) {
      readOnly = reason;
      if (reason) clearTimeout(timer);
      emit();
    },
    // the open design is saved first: refused while a conflict is open or its save fails
    async open(next) {
      if (project) {
        commit(); // a drag in hand lands first: nobody is left to release it
        await flush();
      }
      adopt(next, await read(next), []);
    },
    select(ids) {
      selection = ids.filter(has);
      emit();
    },
    change,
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
    undo() { if (!gesture && !readOnly) step(undos, redos); },
    forgetHistory() {
      undos = [];
      redos = [];
      lastKey = "";
      emit();
    },
    redo() { if (!gesture && !readOnly) step(redos, undos); },
    flush,
    setPreview(candidate) {
      preview = gesture ? null : candidate;
      emit();
    },
    applyPreview() {
      if (!preview || !project || readOnly) return false;
      const next = released(preview);
      push();
      set(next);
      schedule();
      return true;
    },
    async resolve(choice) {
      if (!conflict || !project || !id) return;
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
      if (choice === "copy") {
        // studio save <id> --copy: a new design holds the draft, missing source or not, and opens
        const sending = project;
        const made = await deps.copy(id, sending);
        const loaded = await read(made.id);
        const edited = project !== sending ? project : null;
        adopt(made.id, loaded, undos);
        if (edited) {
          push();
          set(edited);
          schedule();
        }
        if (made.dropped.length) error = tr("Some files were missing from the copy: %1", made.dropped.join(", "));
        return emit();
      }
      if (theirs.gone) {
        clearTimeout(timer);
        drop();
        id = md5 = saved = null;
        conflict = null;
        undos = [];
        redos = [];
        video = null;
        set(null);
        return;
      }
      // Reload theirs keeps this draft one Undo away, as an outside edit does
      const loaded = theirs.project && theirs.md5 ? { project: theirs.project, md5: theirs.md5 } : await read(id);
      const history = [...undos, { project, selection }].slice(-UNDO_STEPS);
      adopt(id, loaded, history);
    },
    disk(event) {
      if (writes > 0) held.push(event);
      else absorb(event);
    },
    touched(changed, mark) {
      if (changed !== id || mark !== undefined && mark === videoMark) return;
      videoMark = mark;
      void refreshVideo();
    },
    changeFor(asked, key, edit) {
      if (asked !== id) return false;
      change(key, edit);
      return true;
    },
    refreshVideo,
    dismiss() {
      error = null;
      emit();
    },
  };
}
