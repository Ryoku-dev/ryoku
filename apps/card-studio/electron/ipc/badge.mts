// The Badge tab and the online switch (BadgeTab.qml, Badge.qml, CardOnlineSwitch.qml). Every
// verb is Go's; each job ends with a fresh `badge status`, as Badge.run does, so the window
// shows what the disk now holds.
import { homedir } from "node:os";
import { dirname, join } from "node:path";
import { previewPack, type PackSpec } from "../card-protocol.mts";
import { cardCodeFlags, cardFacts } from "../card-facts.mts";
import { HubError, run } from "../hub.mts";
import { tr } from "../i18n.mts";
import { grant, granted, isGranted } from "../picks.mts";
import { whileAsking } from "../quit.mts";
import { published } from "../profile-edit.mts";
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
// what only the owner's machine may ask for: `badge status` says owner when the issuer key is here
const OWNER = ["issue", "revoke", "fetch"];
const ROLES = ["tester", "contributor", "nixos", "core", "founder"];

export function argvFor(input: Record<string, unknown>): string[] {
  switch (input.action) {
    case "activate": return ["badge", "activate", argument(input.code)];
    case "online": return ["badge", "online", input.on === true ? "on" : "off"];
    case "erase": return ["badge", "erase"];
    case "sync": return ["badge", "sync"];
    case "unwear": return ["design", "unwear"];
    case "retire": return ["design", "retire"];
    case "check": return ["design", "check", granted(input.folder)];
    case "wear": return ["design", "wear", granted(input.folder)];
    case "pack": return ["design", "pack", granted(input.folder), packTarget(input.out)];
    case "fetch": return ["design", "fetch", argument(input.sha, 128), "--pending", "--issuer", "owner"];
    case "revoke": return ["badge", "revoke", "--issuer", "owner", argument(input.code)];
    case "issue": {
      const role = String(input.role);
      if (!ROLES.includes(role)) throw refuse("That is not a badge role.");
      const program = typeof input.program === "string" ? input.program.trim() : "";
      return ["badge", "issue", "--issuer", "owner", "--request", argument(input.request), "--login", argument(input.login, 128),
        "--role", role, ...program ? ["--program", text(program, 256)] : []];
    }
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
    if (OWNER.includes(String(input.action)) && (await status() as { owner?: unknown } | null)?.owner !== true) {
      throw refuse("Owner tools work only on the owner's machine.");
    }
    const sync = input.action === "sync";
    let result: unknown;
    try {
      // a retry of the card record carries the exact flags of the card's code, as Badge.publish does
      result = await run(sync ? [...argv, ...cardCodeFlags(await cardFacts())] : argv, { timeout: sync ? 120_000 : 45_000 });
    } catch (error) {
      // the status that follows a failed job is still read, so the window never shows a stale one
      if (error instanceof HubError) error.data = { ...(error.data && typeof error.data === "object" ? error.data : {}), status: await status().catch(() => null) };
      throw error;
    }
    // a design Go accepted can be shown on Your card, so its pictures are served from where it lies
    const seen = result as { ok?: boolean; dir?: string; design?: PackSpec };
    if (input.action === "check" && seen?.ok && seen.design) previewPack({ dir: String(input.folder), spec: seen.design });
    if (input.action === "fetch" && seen?.dir && seen.design) previewPack({ dir: seen.dir, spec: seen.design });
    if (input.action === "wear" && !(result as { worn?: unknown })?.worn) throw new HubError("The badge tool returned an unreadable answer. Try again.", "output");
    // these change the status the card record is built from; Badge.qml's onBadgeChanged and onOnlineChanged answer them
    if (["online", "activate", "erase", "wear", "unwear", "retire"].includes(String(input.action))) published.schedule();
    return { result, status: await status() };
  });
}
