// What the Layout tab's "Show" choice writes: Go has `preset` and `blocks`, and no `layout` setting.
import type { Value } from "./undo.ts";

// which parts each choice turns on; the choice and the parts are one change, so one Undo
export const PRESETS: Record<string, Record<string, boolean>> = {
  full: { epithets: true, telemetry: true, specs: true },
  minimal: { epithets: false, telemetry: false, specs: true },
};

export const layoutPairs = (preset: string): [string, Value][] =>
  [["preset", preset], ...Object.entries(PRESETS[preset]).map(([part, on]): [string, Value] => ["blocks." + part, on])];
