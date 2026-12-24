// Typed calls for card files (electron/ipc/cardfile.mts). The key's text stays in main.
import { call } from "../bridge.ts";
import type { Check, Made, Opened, Report } from "../../../electron/ipc/cardfile.mts";
export type { Check, Made, Opened, Report };

export const make = (id: string, name: string) => call<Made>("studio:cardfile:make", { id, name });
/** The key picture as the window drew it; kept only when its QR still reads. */
export const keyPicture = (png: Uint8Array) => call<{ drawn: boolean }>("studio:cardfile:key", { png });
export const copy = () => call<void>("studio:cardfile:copy");
export const save = () => call<{ shown: string }>("studio:cardfile:save");
export const copyKey = () => call<void>("studio:cardfile:copy-key");
export const forget = () => call<void>("studio:cardfile:forget");

export const open = (file: string, beside: string[] = []) => call<Opened>("studio:cardfile:open", { file, beside });
/** With no picture the key is on the clipboard. */
export const unlock = (file?: string) => call<Opened>("studio:cardfile:unlock", { file });
export const accept = (older: boolean) => call<{ id: string; design: boolean; designError: string }>("studio:cardfile:accept", { older });
export const close = () => call<void>("studio:cardfile:close");
/** Play a card that has code of its own, in ryoku-hub's locked box; answers when its window closes. */
export const play = (id: string) => call<void>("studio:cardfile:play", { id });
