// The look's motion scale, kept apart from theme.mts so a test reaches it without the IPC context.
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { xdg } from "./paths.mts";

/** Lithic.qml's `pace`: shell.json theme.motion.scale when it is a number above 0, else 1. */
export async function readMotionScale(file = join(xdg.config(), "ryoku", "shell.json")): Promise<number> {
  try {
    const scale = JSON.parse(await readFile(file, "utf8"))?.theme?.motion?.scale;
    return typeof scale === "number" && scale > 0 ? scale : 1;
  } catch { return 1; }
}
