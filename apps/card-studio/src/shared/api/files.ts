// Typed calls for electron/ipc/files.mts: what a person drops, pastes or picks, already told apart.
// The window never names a file of its own: `file` is a path main was given.
import { call } from "../bridge.ts";
import type { Arrival } from "../../../electron/ipc/files.mts";
export type { Arrival, ArrivalKind } from "../../../electron/ipc/files.mts";

/** What the last drop held; the preload told main its paths before the page heard of it. */
export const take = () => call<Arrival[]>("studio:files:take");
/** A picture dragged out of a browser has bytes and a name, but no file. */
export const bytes = (name: string, data: Uint8Array) => call<Arrival>("studio:files:bytes", { name, bytes: data });
export const paste = () => call<Arrival[]>("studio:files:paste");
export const choose = (only?: "cards") => call<Arrival[]>("studio:files:choose", { only });
