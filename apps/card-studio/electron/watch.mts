// Tells the window when project.json changes on disk: an agent's `ryoku-hub studio set`, or
// the Studio's own save echoing back (the store tells them apart by md5).
import { createHash } from "node:crypto";
import { watch } from "node:fs";
import { readFile } from "node:fs/promises";
import { join } from "node:path";

export function watchProject(dir: string, id: string, changed: (event: { id: string; md5: string }) => void): () => void {
  let timer: NodeJS.Timeout | undefined;
  let last = "";
  // Go writes project.json by renaming a temp file over it, which would end a watch on the
  // file itself, so watch its folder.
  let watcher: ReturnType<typeof watch> | undefined;
  try {
    watcher = watch(dir, (_event, name) => {
      if (name !== "project.json") return;
      clearTimeout(timer);
      timer = setTimeout(async () => {
        try {
          const md5 = createHash("md5").update(await readFile(join(dir, "project.json"))).digest("hex");
          if (md5 !== last) changed({ id, md5: (last = md5) });
        } catch { /* deleted or mid-rename; the next event says more */ }
      }, 100);
    });
    watcher.on("error", () => undefined);
  } catch { /* the project folder is gone */ }
  return () => {
    clearTimeout(timer);
    watcher?.close();
  };
}
