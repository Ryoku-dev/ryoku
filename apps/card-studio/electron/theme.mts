// The desktop's look: the Lithic exporter built from docs/lithic/library/go reads the same
// files Lithic.qml reads and prints {design, dark, reduceMotion, variables}.
import { execFile } from "node:child_process";
import { readFile } from "node:fs/promises";
import { watch } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import type { Context } from "./ipc/context.mts";
import { xdg } from "./paths.mts";

export interface Look {
  design: "lithic" | "material" | "adwaita" | "fluent";
  dark: boolean;
  reduceMotion: boolean;
  motionScale: number; // shell.json theme.motion.scale, as Lithic.motionScale: 1 when absent or not above 0
  variables: Record<string, string>;
}

const exporter = fileURLToPath(new URL("../dist-native/lithic-desktop-json", import.meta.url));
let current: Promise<Look | null> | undefined;

/** Lithic.qml's `pace`: shell.json theme.motion.scale when it is a number above 0, else 1. */
export async function readMotionScale(file = join(xdg.config(), "ryoku", "shell.json")): Promise<number> {
  try {
    const scale = JSON.parse(await readFile(file, "utf8"))?.theme?.motion?.scale;
    return typeof scale === "number" && scale > 0 ? scale : 1;
  } catch { return 1; }
}

// null when the exporter is missing or fails: the window then wears its own dark palette
function read(): Promise<Look | null> {
  return new Promise(resolve => {
    execFile(exporter, [], { timeout: 3000 }, (error, stdout) => {
      if (error) return resolve(null);
      try {
        const parsed = JSON.parse(stdout) as Look;
        void readMotionScale().then(motionScale => resolve({ ...parsed, motionScale }));
      } catch { resolve(null); }
    });
  });
}

export const look = () => (current ??= read());

// the files palette.ReadDesktop reads; their folders are watched because the shell replaces them
const files: [string, string[]][] = [
  [join(xdg.config(), "ryoku"), ["shell.json", "theme.json", "matugen.json"]],
  [join(xdg.cache(), "ryoku"), ["colors.json"]],
];

export function watchLook(changed: (look: Look | null) => void): () => void {
  let timer: NodeJS.Timeout | undefined;
  const watchers = files.flatMap(([dir, names]) => {
    try {
      const watcher = watch(dir, (_event, name) => {
        if (!name || !names.includes(name)) return;
        clearTimeout(timer);
        timer = setTimeout(async () => {
          const before = JSON.stringify(await look());
          current = read();
          const next = await current;
          if (JSON.stringify(next) !== before) changed(next);
        }, 150);
      });
      watcher.on("error", () => undefined);
      return [watcher];
    } catch {
      return [];
    }
  });
  return () => {
    clearTimeout(timer);
    for (const watcher of watchers) watcher.close();
  };
}

// studio:theme:get answers the look; studio:theme:changed carries the next one (null: none)
export function registerTheme(ctx: Context): () => void {
  ctx.handle("studio:theme:get", () => look());
  return watchLook(next => ctx.send("studio:theme:changed", next));
}
