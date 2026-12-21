// The shell's store today (src/store) seen as the ProjectStore the AI chat panel codes against,
// until WP6's store replaces it: the shell then passes that store, which this returns as it is,
// and this file goes. Revision counts the projects the store has shown; a preview is dropped by
// the next one and by a drag's first live value, as the ProjectStore contract says.
import { tr } from "../shared/i18n.ts";
import type { Project } from "../shared/project.ts";
import type { ProjectStore } from "../shared/store.ts";

interface Legacy {
  snapshot(): { id: string | null; project: Project | null; selection: readonly string[]; dirty: boolean; saving: boolean; error: string | null };
  subscribe(fn: () => void): () => void;
  subscribeLive?(fn: () => void): () => void;
  live?(): Project | null;
  commit(next: Project): void;
  select(ids: readonly string[]): void;
  undo(): void;
  redo(): void;
  flush(): Promise<boolean>;
  open(id: string): Promise<boolean>;
}

const made = new WeakMap<object, ProjectStore>();

export function asProjectStore(store: Legacy | ProjectStore): ProjectStore {
  if ("revision" in store) return store;
  let adapter = made.get(store);
  if (!adapter) made.set(store, adapter = adapt(store));
  return adapter;
}

// ponytail: the panel never begins a gesture, changes by key or resolves a conflict, so those
// stay thin here; WP6's store has them for real.
function adapt(legacy: Legacy): ProjectStore {
  const listeners = new Set<() => void>();
  let seen = legacy.snapshot().project;
  let revision = 0;
  let preview: Project | null = null;
  const emit = () => { for (const fn of [...listeners]) fn(); };
  const unsaved = () => new Error(legacy.snapshot().error || tr("Studio could not save the changes. Use Undo or retry saving."));
  legacy.subscribe(() => {
    const now = legacy.snapshot().project;
    if (now !== seen) {
      seen = now;
      revision++;
      preview = null;
    }
    emit();
  });
  // today's store calls this on every change too (a save, an error, a selection): only a drag's
  // live value takes the preview off
  legacy.subscribeLive?.(() => {
    if (!preview || legacy.live?.() === legacy.snapshot().project) return;
    preview = null;
    emit();
  });
  return {
    get id() { return legacy.snapshot().id; },
    get project() { return legacy.snapshot().project; },
    get revision() { return revision; },
    md5: null,
    get dirty() { return legacy.snapshot().dirty; },
    get saving() { return legacy.snapshot().saving; },
    conflict: null,
    get error() { return legacy.snapshot().error; },
    readOnly: null,
    get selection() { return legacy.snapshot().selection; },
    get preview() { return preview; },
    subscribe(fn) {
      listeners.add(fn);
      return () => { listeners.delete(fn); };
    },
    async open(id) { if (!(await legacy.open(id))) throw unsaved(); },
    select: ids => legacy.select(ids),
    change(_key, edit) {
      const project = legacy.snapshot().project;
      if (project) legacy.commit(edit(project));
    },
    begin() {},
    commit() {},
    undo: () => legacy.undo(),
    redo: () => legacy.redo(),
    async flush() { if (!(await legacy.flush())) throw unsaved(); },
    setPreview(candidate) {
      preview = candidate;
      emit();
    },
    applyPreview() {
      const next = preview;
      if (!next || !legacy.snapshot().project) return false;
      preview = null;
      legacy.commit(next);
      return true;
    },
    async resolve() {},
    onOutside: () => () => undefined,
  };
}
