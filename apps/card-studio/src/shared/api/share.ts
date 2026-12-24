// Typed calls for sharing a card as one picture (electron/ipc/share.mts). Go draws and signs it; the
// window shows, copies and saves that same file, so nothing here ever re-encodes a pixel (R24).
import { call } from "../bridge.ts";
import type { Worn } from "../../../electron/ipc/share.mts";

export type ShareKind = "png" | "gif" | "card" | "sticker";
/** One drawing main holds. `url` shows it; a file that is not a picture has nothing to show. */
export interface Drawing { token: string; url: string; bytes: number; problems: { layer?: string; problem: string }[] }

export const state = () => call<Worn>("studio:share:state");
/** No id draws the classic card. `base` refuses a design that changed since the window saved it, and
 *  `code` puts the code at x,y (0 to 1) on this picture alone; "none" leaves it off, so it is no card. */
export const draw = (options: { id?: string; base?: string; kind: ShareKind; name: string; code?: string }) => call<Drawing>("studio:share:draw", options);
export const copy = (token: string) => call<void>("studio:share:copy", { token });
export const save = (token: string) => call<{ shown: string }>("studio:share:save", { token });
export const close = () => call<void>("studio:share:close");
/** The folder a share lands in, for the words that name it. */
export const pictures = () => call<string>("studio:share:pictures");

/** Back to stock (design.md R33): `profile reset`, with the old profile kept for the undo. */
export const stock = () => call<{ before: Record<string, unknown> }>("studio:share:stock");
/** Undo of Back to stock: the saved profile written back through `profile set`. */
export const restore = (profile: Record<string, unknown>) => call<void>("studio:share:restore", { profile });
