// The window's one project store, wired to main, and its React binding.
import { useSyncExternalStore } from "react";
import * as api from "../editor/api.ts";
import * as core from "../shared/api/core.ts";
import { listen } from "../shared/bridge.ts";
import { tr } from "../shared/i18n.ts";
import { createProjectStore, type EditorStore } from "./store.ts";

export const store: EditorStore = createProjectStore({
  // every load follows the design's folder for the touch a video change makes
  async load(id) {
    const loaded = await core.load(id);
    void api.follow(id).catch(() => undefined);
    return loaded;
  },
  save: core.save,
  copy: api.copy,
  video: api.video,
});

// An older ryoku-hub cannot save safely, so the app opens read only and says why (R23)
core.capabilities().then(({ readOnly }) => store.setReadOnly(readOnly && tr(readOnly)), () => undefined);
listen<{ id: string; video: string }>("studio:editor:touched", ({ id, video }) => store.touched(id, video));

// select must return the same value for the same state (a field, not a new object)
export const useStore = <T>(select: (store: EditorStore) => T): T =>
  useSyncExternalStore(store.subscribe, () => select(store));
