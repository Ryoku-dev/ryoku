// Tells main when the open design's project.json changes on disk (an agent's `ryoku-hub studio
// set`, or this window's own save coming back) or disappears. Each change carries the bytes it
// hashed, so the store's base and the project it holds always come from the same read (design.md
// R20); "gone" (R21) lets the store keep the work when the folder or project.json is deleted.
import { createHash } from "node:crypto";
import { watch } from "node:fs";
import { readFile, stat } from "node:fs/promises";
import { join } from "node:path";

export type DiskEvent = { md5: string; bytes: Buffer } | { gone: true };
export const md5 = (bytes: Buffer) => createHash("md5").update(bytes).digest("hex");

// Reports every state after `base` (the md5 main loaded), a change that landed before the watch
// started included. Go renames a temp file over project.json, which would end a watch on the file
// itself, so this watches the folder and reads the file again after any event in it. `touched`
// hears a write that left the bytes alone (`studio video set` and `remove` only touch the time).
export function watchProject(dir: string, base: string, changed: (event: DiskEvent) => void, touched?: () => void): () => void {
  let timer: NodeJS.Timeout | undefined;
  let last = base;
  let mtime = 0;
  // one read at a time, so an older read never reports after a newer one
  let reading = Promise.resolve();
  const look = async () => {
    let bytes: Buffer;
    try {
      bytes = await readFile(join(dir, "project.json"));
    } catch (error) {
      const code = (error as NodeJS.ErrnoException).code;
      if ((code === "ENOENT" || code === "ENOTDIR") && last !== "gone") {
        last = "gone";
        changed({ gone: true });
      }
      return;
    }
    const sum = md5(bytes);
    const time = await stat(join(dir, "project.json")).then(info => info.mtimeMs, () => 0);
    if (sum !== last) {
      last = sum;
      changed({ md5: sum, bytes });
    } else if (mtime && time && time !== mtime) touched?.();
    mtime = time || mtime;
  };
  const soon = () => {
    clearTimeout(timer);
    timer = setTimeout(() => { reading = reading.then(look); }, 100);
  };
  let watcher: ReturnType<typeof watch> | undefined;
  try {
    watcher = watch(dir, soon);
    // the folder was removed or moved away
    watcher.on("error", soon);
  } catch { /* the folder is gone already; the first look says so */ }
  soon();
  return () => {
    clearTimeout(timer);
    watcher?.close();
  };
}
