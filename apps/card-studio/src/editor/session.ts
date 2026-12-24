// What the Design workspace shows apart from the design itself: the tool, the clock, the view,
// the panes and Preview mode (Canvas.qml and StudioWindow.qml keep these on their items).
// Never saved: a new design starts from DEFAULTS.
import { useSyncExternalStore } from "react";
import type { PlaneName } from "../shared/project.ts";

export type Tool = "select" | "hand" | "text" | "shape" | "line" | "draw" | "pen";
export type Tab = "add" | "layers" | "edit" | "ai";
export interface Session {
  tool: Tool;
  shape: string;          // the library piece the shape tool draws
  playing: boolean;
  replays: number;        // Replay entrance presses; Preview starts from 0
  seconds: number;        // the timeline in 0..loop
  zoom: number;           // 0.25..12 times the fitted size
  pan: { x: number; y: number };
  focus: PlaneName | "";  // one plane alone on the stage
  back: boolean;          // the card turned over (StickerControls' "Show the back")
  previewPin: boolean;
  previewing: boolean;    // Preview mode (G2)
  kept: { selection: readonly string[]; playing: boolean } | null; // what Preview restores
  tab: Tab;
  exact: { url: string; revision: string } | null; // the QML picture beside the canvas
  fold: string;           // a part of the inspector to open and show, once
}

// the stage's one-letter keys (Canvas.qml, and StudioWindow.qml's I); the tool plates hint the same
export const STAGE_KEYS: Record<string, { tool: Tool; shape?: string } | "picture"> = {
  v: { tool: "select" }, h: { tool: "hand" }, r: { tool: "shape", shape: "shape/square" }, o: { tool: "shape", shape: "shape/circle" },
  l: { tool: "line" }, p: { tool: "pen" }, b: { tool: "draw" }, t: { tool: "text" }, i: "picture",
};

export const DEFAULTS: Session = {
  tool: "select", shape: "shape/square", playing: false, replays: 0, seconds: 0, zoom: 1, pan: { x: 0, y: 0 }, focus: "",
  back: false, previewPin: false, previewing: false, kept: null, tab: "add", exact: null, fold: "",
};
let state = DEFAULTS;
const listeners = new Set<() => void>();

// while it plays the scrub thumb and the playhead move TICKS times a second: a frame of the card is
// no reason to lay out, paint and raster the bar again (a third of a core at 165 Hz)
export const TICKS = 20;

export const session = (): Session => state;
export function update(patch: Partial<Session>): void {
  state = { ...state, ...patch };
  for (const fn of [...listeners]) fn();
}
/** The session but its clock: a component that reads this renders when anything else changes. */
type Rest = Omit<Session, "seconds">;
let rest: Rest = state;
export const useSessionRest = (): Rest => useSyncExternalStore(fn => {
  listeners.add(fn);
  return () => { listeners.delete(fn); };
}, () => {
  const { seconds: _, ...now } = state;
  const keys = Object.keys(now) as (keyof Rest)[];
  return keys.every(k => Object.is(now[k], rest[k])) ? rest : (rest = now);
});
export const useSession = <T>(pick: (s: Session) => T): T => useSyncExternalStore(fn => {
  listeners.add(fn);
  return () => { listeners.delete(fn); };
}, () => pick(state));
