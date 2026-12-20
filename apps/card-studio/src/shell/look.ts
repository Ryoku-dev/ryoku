// The desktop's look on the page, the way Ryoni wears it (ryoni desktop/src/use-ryoku-native.ts,
// adapted): the exporter's variables on :root, the style in data-ryoku-look, .dark, and
// data-ryoku-reduced-motion. Without a look the page keeps its own dark palette.
import { useSyncExternalStore } from "react";
import type { Look } from "../shared/api/core.ts";
import { call, listen } from "../shared/bridge.ts";

const KEY = /^--[a-z0-9-]+$/;
const VALUE = /^(#[0-9a-f]{8}|-?[0-9.]+(px|%|ms)|cubic-bezier\((-?[0-9.]+, ){3}-?[0-9.]+\))$/;
let current: Look | null = null;
let applied: string[] = [];
const listeners = new Set<() => void>();

function apply(look: Look | null): void {
  const root = document.documentElement;
  for (const key of applied) root.style.removeProperty(key);
  applied = [];
  root.classList.toggle("dark", look?.dark ?? true);
  if (look) root.dataset.ryokuLook = look.design;
  else delete root.dataset.ryokuLook;
  if (look?.reduceMotion) root.dataset.ryokuReducedMotion = "true";
  else delete root.dataset.ryokuReducedMotion;
  for (const [key, value] of Object.entries(look?.variables ?? {})) {
    if (!KEY.test(key) || !VALUE.test(value)) continue;
    root.style.setProperty(key, value);
    applied.push(key);
  }
  current = look;
  for (const listener of listeners) listener();
}

// the first look on the page, then every change main pushes
export async function followLook(): Promise<() => void> {
  const stop = listen<Look | null>("studio:theme:changed", apply);
  apply(await call<Look | null>("studio:theme:get").catch(() => null));
  return stop;
}

// the look for code that draws (card corners, colours, reduced motion); null before the first
export const useLook = (): Look | null => useSyncExternalStore(listener => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}, () => current);
