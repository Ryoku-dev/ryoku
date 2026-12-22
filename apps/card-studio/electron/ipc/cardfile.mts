// Card files (.ryocard): a design sealed in one file that opens only with its QR. The QR text holds
// the file's key, so it stays here in main and goes to ryoku-hub and wl-copy on stdin. The window
// gets the checks and a picture. A card file from someone else is never read here: the Settings
// binder has the one warning sheet, and this only opens it.
import { execFile } from "node:child_process";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";
import { HubError, run, studio } from "../hub.mts";
import { tr } from "../i18n.mts";
import { xdg } from "../paths.mts";
import type { Context } from "./context.mts";
import { picturesDir } from "./share.mts";

export interface Check { id: string; title: string; state: "pass" | "warn" | "fail"; detail: string }
export interface Made { ok: boolean; error: string; shown: string; checks: Check[]; qr: string }

const input = (value: unknown) => (value && typeof value === "object" ? value : {}) as Record<string, unknown>;
const shown = (path: string) => path.startsWith(`${homedir()}/`) ? `~${path.slice(homedir().length)}` : path;

export function cardFileName(name: string, at = new Date()): string {
  const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 32) || "card";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `ryoku-${slug}-${at.getFullYear()}${pad(at.getMonth() + 1)}${pad(at.getDate())}-${pad(at.getHours())}${pad(at.getMinutes())}${pad(at.getSeconds())}.ryocard`;
}

export function register(ctx: Context): void {
  let last: { path: string; qr: string } | null = null;
  const held = () => {
    if (last) return last;
    throw new HubError(tr("Make the card file again."), "input");
  };

  ctx.handle("studio:cardfile:make", async (payload): Promise<Made> => {
    const { id, name } = input(payload);
    if (typeof id !== "string" || !/^[0-9a-f]{12}$/.test(id)) throw new HubError("That is not a design id.", "input");
    last = null;
    const path = join(picturesDir(), cardFileName(String(name ?? "")));
    let answer: { path?: string; qr?: string; checks?: Check[] };
    try {
      answer = await studio("card-file", [id, path], { timeout: 8 * 60_000 }) as typeof answer;
    } catch (error) {
      // a card that failed its checks is an answer: the person sees which one and why
      const checks = error instanceof HubError && (error.data as { checks?: Check[] } | undefined)?.checks;
      if (checks) return { ok: false, error: tr("The card did not pass its checks, so no file was written."), shown: "", checks, qr: "" };
      throw error;
    }
    if (!answer.qr) throw new HubError("ryoku-hub gave an answer Card Studio cannot read.", "output");
    last = { path, qr: answer.qr };
    const dir = await mkdtemp(join(xdg.runtime(), "card-studio-qr-"));
    try {
      const png = join(dir, "qr.png");
      await run(["cardfile", "qr", png], { stdin: last.qr });
      return { ok: true, error: "", shown: shown(path), checks: answer.checks ?? [], qr: `data:image/png;base64,${(await readFile(png)).toString("base64")}` };
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });

  ctx.handle("studio:cardfile:save-qr", async () => {
    const { path, qr } = held();
    const png = path.replace(/\.ryocard$/, "-qr.png");
    await run(["cardfile", "qr", png], { stdin: qr });
    return { shown: shown(png) };
  });

  // --sensitive keeps the key out of the clipboard history
  ctx.handle("studio:cardfile:copy-qr", () => new Promise<void>((resolve, reject) => {
    const child = execFile("wl-copy", ["--sensitive", "--type", "text/plain"], { timeout: 10_000 }, error =>
      error ? reject(new HubError(tr("The QR text could not be copied."), "error")) : resolve());
    child.stdin?.on("error", () => undefined);
    child.stdin?.end(held().qr);
  }));

  ctx.handle("studio:cardfile:forget", () => { last = null; });

  ctx.handle("studio:cardfile:binder", () => new Promise<void>((resolve, reject) => {
    execFile("ryoku-shell", ["hub", "open", "binder"], { timeout: 15_000 }, error =>
      error ? reject(new HubError(tr("Settings could not be opened."), "error")) : resolve());
  }));
}
