// Typed calls for card files (electron/ipc/cardfile.mts). The QR text itself stays in main.
import { call } from "../bridge.ts";

export interface Check { id: string; title: string; state: "pass" | "warn" | "fail"; detail: string }
export interface Made { ok: boolean; error: string; shown: string; checks: Check[]; qr: string }

export const make = (id: string, name: string) => call<Made>("studio:cardfile:make", { id, name });
export const copyQr = () => call<void>("studio:cardfile:copy-qr");
export const saveQr = () => call<{ shown: string }>("studio:cardfile:save-qr");
export const forget = () => call<void>("studio:cardfile:forget");
/** The Settings binder: the only place that opens a card file from someone else. */
export const openBinder = () => call<void>("studio:cardfile:binder");
