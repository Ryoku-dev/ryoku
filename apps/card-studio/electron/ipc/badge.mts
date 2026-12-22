// The Badge tab (BadgeTab.qml, Badge.qml). Every verb is Go's; each job ends with a fresh
// `badge status`, as Badge.run does, so the window shows what the disk now holds.
import { homedir } from "node:os";
import { dirname, join } from "node:path";
import { previewPack, type PackSpec } from "../card-protocol.mts";
import { HubError, run } from "../hub.mts";
import { tr } from "../i18n.mts";
import { grant, granted, isGranted } from "../picks.mts";
import { whileAsking } from "../quit.mts";
import type { Context } from "./context.mts";

// context.mts loads Electron, so the checks here are plain, and the tests can import this file
const refuse = (message: string) => new HubError(message, "input");
const object = (value: unknown): Record<string, unknown> => {
  if (value && typeof value === "object" && !Array.isArray(value)) return value as Record<string, unknown>;
  throw refuse("Expected an object.");
};
const text = (value: unknown, max = 4096): string => {
  if (typeof value === "string" && value.length <= max && !value.includes("\0")) return value;
  throw refuse(`Expected text of at most ${max} characters.`);
};
// a path or a code is an argument, never a flag
const argument = (value: unknown, max = 4096): string => {
  const s = text(value, max).trim();
  if (!s || s.startsWith("-")) throw refuse("That is not a usable value.");
  return s;
};
// a pack goes to a .zip the person chose in the save dialog, in a folder they chose, or in
// Downloads where the field starts
const packTarget = (value: unknown): string => {
  const file = argument(value);
  const folder = dirname(file);
  if (!file.startsWith("/") || !/\.zip$/i.test(file)) throw refuse(tr("Choose a .zip file name in the save folder."));
  if (folder !== downloads() && !isGranted(file) && !isGranted(folder)) {
    throw refuse(tr("Choose where to save it with the Choose button, or save into Downloads."));
  }
  return file;
};
const downloads = () => join(process.env.HOME || homedir(), "Downloads");

export function argvFor(input: Record<string, unknown>): string[] {
  switch (input.action) {
    case "activate": return ["badge", "activate", argument(input.code)];
    case "unwear": return ["design", "unwear"];
    case "check": return ["design", "check", granted(input.folder)];
    case "wear": return ["design", "wear", granted(input.folder)];
    case "pack": return ["design", "pack", granted(input.folder), packTarget(input.out)];
  }
  throw refuse("That badge action does not exist.");
}

const status = (fresh = false) => run(fresh ? ["badge", "status", "--refresh"] : ["badge", "status"], { timeout: 45_000 });

export function register(ctx: Context): void {
  ctx.handle("studio:badge:status", payload => status(object(payload ?? {}).fresh === true));

  // where a saved design pack starts: Downloads, as BadgeTab.qml's field does
  ctx.handle("studio:badge:downloads", () => downloads());

  ctx.handle("studio:badge:folder", async (_payload, event) => {
    const { BrowserWindow, dialog } = await import("electron");
    const win = BrowserWindow.fromWebContents(event.sender);
    const options = { properties: ["openDirectory" as const] };
    const { canceled, filePaths } = await whileAsking(win ? dialog.showOpenDialog(win, options) : dialog.showOpenDialog(options));
    return canceled ? null : grant(filePaths[0] ?? null);
  });

  // the pack's save dialog: the file the person names is the one a pack may be written to
  ctx.handle("studio:badge:save", async (payload, event) => {
    const { BrowserWindow, dialog } = await import("electron");
    const win = BrowserWindow.fromWebContents(event.sender);
    const name = text(object(payload ?? {}).name ?? "design.zip", 120).replace(/[/\\]/g, "-");
    const options = { defaultPath: join(downloads(), name), filters: [{ name: "ZIP", extensions: ["zip"] }] };
    const { canceled, filePath } = await whileAsking(win ? dialog.showSaveDialog(win, options) : dialog.showSaveDialog(options));
    if (canceled || !filePath) return null;
    return grant(/\.zip$/i.test(filePath) ? filePath : `${filePath}.zip`);
  });

  ctx.handle("studio:badge:job", async payload => {
    const input = object(payload);
    const argv = argvFor(input);
    let result: unknown;
    try {
      result = await run(argv, { timeout: 45_000 });
    } catch (error) {
      // the status that follows a failed job is still read, so the window never shows a stale one
      if (error instanceof HubError) error.data = { ...(error.data && typeof error.data === "object" ? error.data : {}), status: await status().catch(() => null) };
      throw error;
    }
    // a design Go accepted can be shown on Your card, so its pictures are served from where it lies
    const seen = result as { ok?: boolean; design?: PackSpec };
    if (input.action === "check" && seen?.ok && seen.design) previewPack({ dir: String(input.folder), spec: seen.design });
    if (input.action === "wear" && !(result as { worn?: unknown })?.worn) throw new HubError("The badge tool returned an unreadable answer. Try again.", "output");
    return { result, status: await status() };
  });
}
