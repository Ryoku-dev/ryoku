// What every area shares: designs, the schema and guide, the clipboard, file dialogs and links.
// Every lasting change goes through ryoku-hub; Electron only reads project.json, once per state,
// and hands those exact bytes to `studio validate` for the project and hashes them for the base.
import { app, BrowserWindow, clipboard, dialog, shell } from "electron";
import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { mkdtempSync, rmSync } from "node:fs";
import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { access } from "../gates.mts";
import { HubError, studio } from "../hub.mts";
import { projectsDir, xdg } from "../paths.mts";
import { md5, watchProject } from "../watch.mts";
import { check, Refused, type Context } from "./context.mts";

const GUIDES = ["start", "interactive", "agent", "layers", "motion", "qml", "share", "submit", "card"] as const;
const CLASSIC = ["picture", "adjust", "words", "layout", "badge"] as const;
// what a file dialog offers, by what the caller wants the file for
const FILES = {
  picture: { name: "Pictures", extensions: ["png", "jpg", "jpeg", "webp", "gif", "svg"] },
  qml: { name: "QML", extensions: ["qml"] },
  project: { name: "Card Studio designs", extensions: ["ryokuproject"] },
  cloud: { name: "Point clouds", extensions: ["ply"] },
  png: { name: "PNG pictures", extensions: ["png"] },
  gif: { name: "GIF animations", extensions: ["gif"] },
  card: { name: "Ryoku cards", extensions: ["ryokucard"] },
};
const KINDS = Object.keys(FILES) as (keyof typeof FILES)[];
// the sites the studio's Resources list and a hosted share link point at
const LINKS = new Set(["en.emblemsbf.com", "en.gtalogo.com", "icon-sets.iconify.design", "cards.ryoku.dev"]);

// a pasted picture, best first: the moving kinds, so an animation survives (R24), then lossless
const PICTURES = ["image/gif", "image/webp", "image/png", "image/jpeg"];
const PASTE_LIMIT = 32 << 20; // what ryoku-hub reads of a picture (mediaOutputLimit)
let unwatch = () => {};
let schema: Promise<unknown> | undefined;
let pastes = "";

// once per run; a failure is not kept, so the next ask tries again
export const hubSchema = () => schema ??= studio("schema").catch(error => {
  schema = undefined;
  throw error;
});

// wl-paste output, or null when there is no clipboard or nothing of that type
const wlPaste = (args: string[]) => new Promise<Buffer | null>((resolve, reject) => {
  execFile("wl-paste", args, { encoding: "buffer", maxBuffer: PASTE_LIMIT, timeout: 10_000 }, (error, stdout) => {
    if ((error as NodeJS.ErrnoException | null)?.code === "ERR_CHILD_PROCESS_STDIO_MAXBUFFER") reject(new Refused("That picture is larger than Card Studio takes (32 MiB)."));
    else resolve(error ? null : stdout);
  });
});

export function register(ctx: Context): void {
  const on = (name: string, fn: (payload: Record<string, unknown>, win: BrowserWindow | null) => unknown) =>
    ctx.handle(`studio:core:${name}`, (payload, event) =>
      fn(payload === undefined || payload === null ? {} : check.object(payload), BrowserWindow.fromWebContents(event.sender)));

  on("projects", async () => {
    const list = await studio("list") as { id: string; name: string; updated: number; thumb: string }[];
    return list.map(({ id, name, updated, thumb }) => ({ id, name, updated, thumb: !!thumb }));
  });
  on("create", async p => {
    const args: string[] = [];
    if (p.name !== undefined) args.push("--name", check.text(p.name, 120));
    if (p.template !== undefined) {
      const template = check.text(p.template, 64);
      if (!/^[a-z0-9-]+$/.test(template)) throw new Refused("There is no template by that name.");
      args.push("--template", template);
    } else if (p.fromWorn === true) args.push("--from-worn");
    const { id } = await studio("create", args) as { id: string };
    return { id };
  });
  // One read of project.json: its md5 is the next save's base and Go parses the same bytes (R6)
  on("load", async p => {
    const id = check.id(p.id);
    const dir = join(projectsDir(), id);
    const bytes = await readFile(join(dir, "project.json")).catch(() => {
      throw new HubError("That design is gone.", "error");
    });
    const base = md5(bytes);
    const project = await studio("validate", [id], { stdin: bytes });
    // One design is watched at a time: the one the window loaded last. Its changes reach the
    // window in order, each with the project parsed from the bytes it hashed.
    unwatch();
    let live = true;
    let sending = Promise.resolve();
    const stop = watchProject(dir, base, event => {
      sending = sending.then(async () => {
        const change = "gone" in event ? { md5: null, gone: true } : {
          md5: event.md5,
          ...await studio("validate", [id], { stdin: event.bytes }).then(
            project => ({ project }), error => ({ project: null, error: (error as Error).message })),
        };
        if (live) ctx.send("studio:project:changed", { id, ...change });
      });
    });
    unwatch = () => { live = false; stop(); };
    return { project, md5: base };
  });
  // every save names its base; a ryoku-hub without save --base refuses it (the app is read only then)
  on("save", p => {
    const id = check.id(p.id);
    const base = p.base === undefined ? [] : ["--base", check.md5(p.base)];
    return studio("save", [id, ...base], { stdin: JSON.stringify(check.object(p.project)) });
  });
  on("rename", p => studio("rename", [check.id(p.id), check.text(p.name, 120)]));
  on("duplicate", p => studio("duplicate", [check.id(p.id)]));
  on("delete", p => studio("delete", [check.id(p.id)]));
  on("schema", hubSchema);
  // what this ryoku-hub can do, and why editing is off when it lacks a verb the store needs (R23)
  on("capabilities", () => hubSchema().then(access, () => access(null)));
  on("guide", p => studio("guide", p.topic === undefined ? [] : [check.oneOf(p.topic, GUIDES)]));
  on("info", () => ({ version: app.getVersion(), electron: process.versions.electron, chrome: process.versions.chrome }));

  on("read-text", () => clipboard.readText());
  on("write-text", p => clipboard.writeText(check.text(p.text, 4 << 20)));
  // The copied picture's own bytes in a file for `studio import --file-only`: Electron's image
  // clipboard would re-encode them, losing the animation and the proof a card carries (R24).
  // ponytail: pastes stay in the run's folder until quit; delete each after import if they pile up
  on("paste-file", async () => {
    const offered = String(await wlPaste(["--list-types"]) ?? "").split("\n");
    const type = PICTURES.find(kind => offered.includes(kind));
    const bytes = type && await wlPaste(["--type", type]);
    if (!type || !bytes?.length) return null;
    if (!pastes) {
      pastes = mkdtempSync(join(xdg.runtime(), "card-studio-paste-"));
      app.once("will-quit", () => rmSync(pastes, { recursive: true, force: true }));
    }
    const path = join(pastes, `${randomUUID()}.${type.slice("image/".length)}`);
    await writeFile(path, bytes, { mode: 0o600 });
    return { path, type };
  });

  on("open-file", async (p, win) => {
    const options = { properties: ["openFile" as const], filters: [FILES[check.oneOf(p.kind, KINDS)]] };
    const { canceled, filePaths } = await (win ? dialog.showOpenDialog(win, options) : dialog.showOpenDialog(options));
    return canceled ? null : filePaths[0] ?? null;
  });
  on("save-file", async (p, win) => {
    const filter = FILES[check.oneOf(p.kind, KINDS)];
    const name = check.text(p.name ?? "card", 120).replace(/[/\\]/g, "-");
    const options = { defaultPath: join(app.getPath("pictures"), `${name}.${filter.extensions[0]}`), filters: [filter] };
    const { canceled, filePath } = await (win ? dialog.showSaveDialog(win, options) : dialog.showSaveDialog(options));
    return canceled || !filePath ? null : filePath;
  });
  on("open-external", async p => {
    const url = URL.parse(check.text(p.url, 2048));
    if (!url || url.protocol !== "https:" || !LINKS.has(url.hostname) || url.username || url.password || url.port) {
      throw new Refused("Card Studio does not open that link.");
    }
    await shell.openExternal(url.href);
  });
  // the classic card places are the Hub's QML window; the shell routes them there
  on("open-classic", p => new Promise<void>((resolve, reject) => {
    execFile("ryoku-shell", ["studio", "open", check.oneOf(p.section, CLASSIC)], { timeout: 15_000 },
      error => error ? reject(new HubError("The classic card window did not open.", "error")) : resolve());
  }));
}
