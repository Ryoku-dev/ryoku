// The person's Pictures folder and the names of what Card Studio puts there: a file is called after
// the card in it, since a person looks for it by that and a friend sees it in the chat.
import { lstat, mkdir } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";

const home = () => process.env.HOME || homedir();

// Paths.qml: the session's XDG_PICTURES_DIR unless it names the home folder itself
export function picturesDir(): string {
  const clean = (process.env.XDG_PICTURES_DIR || "").replace(/\/+$/, "");
  return clean && clean !== home() ? clean : join(home(), "Pictures");
}

export const shown = (path: string) => home().length > 1 && path.startsWith(`${home()}/`) ? "~" + path.slice(home().length) : path;

/** The words of a card's name a file can carry, in any script. */
export const fileName = (name: string) => name.replace(/[^\p{L}\p{M}\p{N}]+/gu, " ").trim().slice(0, 48).trim() || "Ryoku card";

/** A path in dir that nothing has yet: "Moonfang.gif", then "Moonfang 2.gif". */
export async function freePath(dir: string, name: string, extension: string): Promise<string> {
  await mkdir(dir, { recursive: true });
  for (let n = 1; ; n++) {
    const stem = join(dir, fileName(name) + (n > 1 ? ` ${n}` : ""));
    const taken = await Promise.all([`${stem}.${extension}`, `${stem}-key.png`].map(path => lstat(path).then(() => true, () => false)));
    if (!taken.includes(true)) return `${stem}.${extension}`;
  }
}
