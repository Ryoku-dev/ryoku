// What the clipboard holds, and the run's folder for files that have none of their own: a pasted
// picture, or one dropped out of a browser. Every path here is granted, since main made or read it.
import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { mkdtempSync, rmSync } from "node:fs";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { HubError } from "./hub.mts";
import { tr } from "./i18n.mts";
import { xdg } from "./paths.mts";
import { grant } from "./picks.mts";

// best first: the moving kinds, so an animation survives (R24), then lossless
const PICTURES = ["image/gif", "image/webp", "image/png", "image/jpeg"];
export const PASTE_LIMIT = 32 << 20; // what ryoku-hub reads of a picture (mediaOutputLimit)
let folder = "";
const kept: string[] = [];

// wl-paste output, or null when there is no clipboard or nothing of that type
const wlPaste = (args: string[]) => new Promise<Buffer | null>((resolve, reject) => {
  execFile("wl-paste", args, { encoding: "buffer", maxBuffer: PASTE_LIMIT, timeout: 10_000 }, (error, stdout) => {
    if ((error as NodeJS.ErrnoException | null)?.code === "ERR_CHILD_PROCESS_STDIO_MAXBUFFER") reject(new HubError(tr("That picture is larger than Card Studio takes (32 MiB)."), "input"));
    else if ((error as { killed?: boolean } | null)?.killed) reject(new HubError(tr("The clipboard took too long to hand over its picture. Try again."), "input"));
    else resolve(error ? null : stdout);
  });
});
const offered = async () => String(await wlPaste(["--list-types"]) ?? "").split("\n");

/** Bytes with no file of their own, kept until quit, the newest few only: it is RAM on a tmpfs. */
export async function scratch(extension: string, bytes: Uint8Array): Promise<string> {
  if (!folder) {
    folder = mkdtempSync(join(xdg.runtime(), "card-studio-paste-"));
    process.on("exit", () => rmSync(folder, { recursive: true, force: true }));
  }
  const path = join(folder, `${randomUUID()}.${extension}`);
  await writeFile(path, bytes, { mode: 0o600 });
  kept.push(path);
  while (kept.length > 8) rmSync(kept.shift()!, { force: true });
  return grant(path);
}

/** The files copied in a file manager; main reads the list itself, so the window cannot name one. */
export async function copiedFiles(types?: string[]): Promise<string[]> {
  if (!(types ?? await offered()).includes("text/uri-list")) return [];
  return String(await wlPaste(["--type", "text/uri-list"]) ?? "").split(/\r?\n/).flatMap(line => {
    try { return line.startsWith("file:///") ? [grant(fileURLToPath(line))] : []; } catch { return []; }
  }).slice(0, 8);
}

/** The copied picture's own bytes in a file: Electron's image clipboard would re-encode them, losing
 *  the animation and the proof a card carries (R24). */
export async function copiedPicture(types?: string[]): Promise<{ path: string; type: string } | null> {
  const has = types ?? await offered();
  const type = PICTURES.find(kind => has.includes(kind));
  const bytes = type ? await wlPaste(["--type", type]) : null;
  return type && bytes?.length ? { path: await scratch(type.slice("image/".length), bytes), type } : null;
}

export const clipboardTypes = offered;
export const copiedText = async () => String(await wlPaste(["--no-newline", "--type", "text"]) ?? "");
