// The window's one project store, wired to main, and its React binding.
import { useSyncExternalStore } from "react";
import * as core from "../shared/api/core.ts";
import { toast } from "../shell/toasts.tsx";
import { createStore, type Snapshot } from "./store.ts";

export const store = createStore({ load: core.load, save: core.save, notify: message => toast(message) });

// select must return the same value for the same snapshot (a field, not a new object)
export const useStore = <T>(select: (snapshot: Snapshot) => T): T =>
  useSyncExternalStore(store.subscribe, () => select(store.snapshot()));
