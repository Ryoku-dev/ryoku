// What every IPC area gets: one way to answer the window, checked and wrapped the same way.
import { ipcMain, type BrowserWindow, type IpcMainInvokeEvent } from "electron";
import { HubError } from "../hub.mts";
import { trustedFrame } from "../window.mts";

export interface Context {
  window(): BrowserWindow | null;
  send(channel: string, payload?: unknown): void;
  // fn validates its payload with `check` before anything reaches ryoku-hub
  handle(channel: string, fn: (payload: unknown, event: IpcMainInvokeEvent) => unknown): void;
}

// a payload that fails a check; the window sees kind "input"
export class Refused extends Error {}

export type Reply = { ok: true; value: unknown } | { ok: false; error: { kind: string; message: string; data?: unknown } };

// Electron hands only an error's message across, so every answer is an envelope that keeps
// the kind and the hub's own answer (a conflict's md5, a refusal's report).
export function createContext(window: () => BrowserWindow | null): Context {
  return {
    window,
    send(channel, payload) {
      const win = window();
      if (win && !win.isDestroyed()) win.webContents.send(channel, payload);
    },
    handle(channel, fn) {
      ipcMain.handle(channel, async (event, payload): Promise<Reply> => {
        if (!trustedFrame(event.senderFrame)) return { ok: false, error: { kind: "input", message: "Not from Card Studio." } };
        try {
          return { ok: true, value: await fn(payload, event) };
        } catch (error) {
          if (error instanceof HubError) return { ok: false, error: { kind: error.kind, message: error.message, data: error.data } };
          if (error instanceof Refused) return { ok: false, error: { kind: "input", message: error.message } };
          console.error(`card-studio: ${channel}:`, error);
          return { ok: false, error: { kind: "error", message: (error as Error)?.message ?? String(error) } };
        }
      });
    },
  };
}

export const check = {
  object(value: unknown): Record<string, unknown> {
    if (value && typeof value === "object" && !Array.isArray(value)) return value as Record<string, unknown>;
    throw new Refused("Expected an object.");
  },
  id(value: unknown): string {
    if (typeof value === "string" && /^[0-9a-f]{12}$/.test(value)) return value;
    throw new Refused("That is not a design id.");
  },
  md5(value: unknown): string {
    if (typeof value === "string" && /^[0-9a-f]{32}$/.test(value)) return value;
    throw new Refused("That is not an md5.");
  },
  text(value: unknown, max = 200): string {
    if (typeof value === "string" && value.length <= max && !value.includes("\0")) return value;
    throw new Refused(`Expected text of at most ${max} characters.`);
  },
  oneOf<T extends string>(value: unknown, list: readonly T[]): T {
    if ((list as readonly unknown[]).includes(value)) return value as T;
    throw new Refused(`Expected one of ${list.join(", ")}.`);
  },
};
