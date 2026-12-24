// Where Card Studio's files are, and the one rule that turns a studio:// URL into a file.
// Pure Node, so the unit tests import it without Electron.
import { lstatSync } from "node:fs";
import { constants } from "node:fs";
import { open, realpath } from "node:fs/promises";
import { homedir } from "node:os";
import { join, sep } from "node:path";
import { fileURLToPath } from "node:url";

const home = () => process.env.HOME || homedir();
export const xdg = {
  config: () => process.env.XDG_CONFIG_HOME || join(home(), ".config"),
  data: () => process.env.XDG_DATA_HOME || join(home(), ".local", "share"),
  state: () => process.env.XDG_STATE_HOME || join(home(), ".local", "state"),
  cache: () => process.env.XDG_CACHE_HOME || join(home(), ".cache"),
  runtime: () => process.env.XDG_RUNTIME_DIR || "/tmp",
};

export const projectsDir = () => join(xdg.data(), "ryoku", "card-studio", "projects");
// friends' cards; a card file keeps its design in <16hex>/design/, rebuilt by Go when it was added
export const cardsDir = () => join(xdg.data(), "ryoku", "cards");
/** A design's folder: one of the person's own (12 hex) or the one inside a friend's card (16 hex). */
export const designDir = (id: string) => id.length === 16 ? join(cardsDir(), id, "design") : join(projectsDir(), id);
// the Hub's moving faces, one folder per design and one file per saved revision
export const faceDir = () => join(xdg.cache(), "ryoku", "card-studio-face");
export const appDistDir = () => fileURLToPath(new URL("../dist/", import.meta.url));

// The Hub's studio folder, found as Go's studioAppDir finds it (ryoku/hub/backend/studiorender.go):
// the checkout's while the shell runs from one, else the deployed tree, whichever holds a
// regular library/manifest.json.
export function studioAppDir(): string | null {
  const tried = [join(xdg.config(), "quickshell", "hub", "studio")];
  if (process.env.RYOKU_SHELL_DIR) tried.unshift(join(process.env.RYOKU_SHELL_DIR, "..", "hub", "quickshell", "studio"));
  return tried.find(dir => {
    try { return lstatSync(join(dir, "library", "manifest.json")).isFile(); } catch { return false; }
  }) ?? null;
}

export interface Roots { app: string; projects: string; cards?: string; studio: string | null; face?: string }
export interface Found { root: string; file: string; type: string; app: boolean }

const appTypes: Record<string, string> = {
  html: "text/html", js: "text/javascript", css: "text/css", json: "application/json", svg: "image/svg+xml",
  png: "image/png", webp: "image/webp", ttf: "font/ttf", woff2: "font/woff2",
};
const dataTypes: Record<string, string> = { png: "image/png", webp: "image/webp", svg: "image/svg+xml", json: "application/json" };

// studio://app/<file> is the built renderer; the other hosts hold pictures and JSON only, named
// the way Go names them, so no HTML or script ever comes from a project or the Hub's folder.
export function route(url: string, roots: Roots): Found | null {
  let parsed: URL;
  try { parsed = new URL(url); } catch { return null; }
  // only a saved video's poster takes a ?v=<revision>, so one URL stands for one revision
  const stamp = parsed.search === "" || /^\?v=[\w.-]{1,64}$/.test(parsed.search);
  if (parsed.protocol !== "studio:" || !stamp || parsed.username || parsed.port) return null;
  const path = parsed.pathname;
  const data = (root: string | null, file: string): Found | null =>
    root && (!parsed.search || file.endsWith("/video/poster.png")) ? { root, file, type: dataTypes[file.slice(file.lastIndexOf(".") + 1)], app: false } : null;
  let m: RegExpExecArray | null;
  switch (parsed.host) {
    case "app": {
      if (parsed.search) return null;
      const file = path === "/" ? "index.html" : path.slice(1);
      const type = appTypes[file.slice(file.lastIndexOf(".") + 1)];
      // no segment may start with a dot, so neither ".." nor hidden files
      if (!type || !/^[\w-][\w.-]*(\/[\w-][\w.-]*)*$/.test(file)) return null;
      return { root: roots.app, file, type, app: true };
    }
    case "project":
      if ((m = /^\/([0-9a-f]{12})\/asset\/([0-9a-f]{16}\.(?:png|webp|svg))$/.exec(path))) return data(roots.projects, `${m[1]}/assets/${m[2]}`);
      if ((m = /^\/([0-9a-f]{16})\/asset\/([0-9a-f]{16}\.(?:png|webp|svg))$/.exec(path))) return data(roots.cards ?? null, `${m[1]}/design/assets/${m[2]}`);
      if ((m = /^\/([0-9a-f]{12})\/thumb\.png$/.exec(path))) return data(roots.projects, `${m[1]}/thumb.png`);
      if ((m = /^\/([0-9a-f]{12})\/video\/poster\.png$/.exec(path))) return data(roots.projects, `${m[1]}/video/poster.png`);
      return null;
    case "face":
      if ((m = /^\/([0-9a-f]{12})\/([0-9a-f]{32})\.webp$/.exec(path))) return data(roots.face ?? null, `${m[1]}/${m[2]}.webp`);
      return null;
    case "library":
      if ((m = /^\/(manifest\.json|[a-z0-9-]+\/[a-z0-9-]+\.svg)$/.exec(path))) return data(roots.studio && join(roots.studio, "library"), m[1]);
      return null;
    case "templates":
      if ((m = /^\/([a-z0-9-]+\.(?:json|png))$/.exec(path))) return data(roots.studio && join(roots.studio, "templates"), m[1]);
      return null;
    case "posters":
      if ((m = /^\/([a-z]+(?:-night)?\.webp)$/.exec(path))) {
        return data(roots.studio && join(roots.studio, "..", "components", "about", "scenes"), m[1]);
      }
      return null;
  }
  return null;
}

// Reads root/file only when its real path stays inside the root's real path and it is a
// regular file; a link that leads out, a folder or a missing file reads as null.
export async function readContained(root: string, file: string): Promise<Buffer | null> {
  try {
    const [base, real] = await Promise.all([realpath(root), realpath(join(root, file))]);
    if (!real.startsWith(base + sep)) return null;
    const handle = await open(real, constants.O_RDONLY | constants.O_NOFOLLOW);
    try {
      return (await handle.stat()).isFile() ? await handle.readFile() : null;
    } finally {
      await handle.close();
    }
  } catch {
    return null;
  }
}
