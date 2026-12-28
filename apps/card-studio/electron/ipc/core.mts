// What every area shares: designs, the schema and guide, the clipboard, file dialogs and links.
// Every lasting change goes through ryoku-hub; Electron only reads project.json, once per state,
// and hands those exact bytes to `studio validate` for the project and hashes them for the base.
import { app, BrowserWindow, clipboard, dialog, shell } from "electron";
import { execFile } from "node:child_process";
import { readFile, stat } from "node:fs/promises";
import { join } from "node:path";
import { FILE_KINDS, fileFilter, fileFolder } from "../files.mts";
import { access } from "../gates.mts";
import { HubError, studio } from "../hub.mts";
import { projectsDir } from "../paths.mts";
import { grant } from "../picks.mts";
import { md5, watchProject } from "../watch.mts";
import { check, Refused, type Context } from "./context.mts";
import { whileAsking } from "../quit.mts";

const GUIDES = ["start", "interactive", "agent", "layers", "motion", "qml", "share", "card"] as const;
// the sites the studio's Resources list points at
const LINKS = new Set(["en.emblemsbf.com", "en.gtalogo.com", "icon-sets.iconify.design"]);

let unwatch = () => {};
let schema: Promise<unknown> | undefined;

// once per run; a failure is not kept, so the next ask tries again
export const hubSchema = () => schema ??= studio("schema").catch(error => {
  schema = undefined;
  throw error;
});

export function register(ctx: Context): void {
  const on = (name: string, fn: (payload: Record<string, unknown>, win: BrowserWindow | null) => unknown) =>
    ctx.handle(`studio:core:${name}`, (payload, event) =>
      fn(payload === undefined || payload === null ? {} : check.object(payload), BrowserWindow.fromWebContents(event.sender)));

  on("projects", async () => {
    const list = await studio("list") as { id: string; name: string; updated: number; thumb: string; damaged?: boolean }[];
    return list.map(({ id, name, updated, thumb, damaged }) => ({ id, name, updated, thumb: !!thumb, damaged: !!damaged }));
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
    }, () => {
      // the video folder's mark (swapped whole by set, gone after remove) tells a video change from a save's touch
      void stat(join(dir, "video")).then(info => `${info.ino}:${info.ctimeMs}`, () => "")
        .then(video => { if (live) ctx.send("studio:editor:touched", { id, video }); });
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
  on("rescue", p => studio("rescue", [check.id(p.id), check.text(p.name, 120)]));
  on("delete", p => studio("delete", [check.id(p.id)]));
  // every family fontconfig knows, as the Qt studio lists them; "Noto Sans,Noto Sans Thin" is Noto Sans
  on("fonts", () => new Promise<string[]>(resolve => execFile("fc-list", [":", "family"], { timeout: 10_000, maxBuffer: 4 << 20 },
    (_error, out) => resolve([...new Set(out.split("\n").map(line => line.split(",")[0].trim()))].sort((a, b) => a.localeCompare(b))))));
  on("schema", hubSchema);
  // what this ryoku-hub can do, and why editing is off when it lacks a verb the store needs (R23)
  on("capabilities", () => hubSchema().then(access, () => access(null)));
  on("guide", p => studio("guide", p.topic === undefined ? [] : [check.oneOf(p.topic, GUIDES)]));
  on("info", () => ({ version: app.getVersion(), electron: process.versions.electron, chrome: process.versions.chrome }));

  on("read-text", () => clipboard.readText());
  on("write-text", p => clipboard.writeText(check.text(p.text, 4 << 20)));

  on("open-file", async (p, win) => {
    const kind = check.oneOf(p.kind, FILE_KINDS);
    const folder = fileFolder(kind);
    const options = { properties: ["openFile" as const], filters: [fileFilter(kind)], ...folder && { defaultPath: app.getPath(folder) } };
    const { canceled, filePaths } = await whileAsking(win ? dialog.showOpenDialog(win, options) : dialog.showOpenDialog(options));
    return canceled ? null : grant(filePaths[0] ?? null);
  });
  on("open-external", async p => {
    const url = URL.parse(check.text(p.url, 2048));
    if (!url || url.protocol !== "https:" || !LINKS.has(url.hostname) || url.username || url.password || url.port) {
      throw new Refused("Card Studio does not open that link.");
    }
    await shell.openExternal(url.href);
  });
}
