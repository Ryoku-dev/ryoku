// What every area shares: designs, the schema and guide, the clipboard, file dialogs and links.
// Every lasting change goes through ryoku-hub; Electron only reads project.json for its md5.
import { app, BrowserWindow, clipboard, dialog, nativeImage, shell } from "electron";
import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { HubError, studio } from "../hub.mts";
import { projectsDir } from "../paths.mts";
import { watchProject } from "../watch.mts";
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

const md5 = (bytes: Buffer) => createHash("md5").update(bytes).digest("hex");
let unwatch = () => {};
let watching = "";
let saidNoBase = false;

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
  on("load", async p => {
    const id = check.id(p.id);
    const dir = join(projectsDir(), id);
    // the md5 is read before the load, so a write landing in between shows up as a conflict
    const base = md5(await readFile(join(dir, "project.json")).catch(() => {
      throw new HubError("That design is gone.", "error");
    }));
    const project = await studio("load", [id]);
    // one design is watched at a time: the one the window opened last
    if (watching !== id) {
      unwatch();
      unwatch = watchProject(dir, id, changed => ctx.send("studio:project:changed", changed));
      watching = id;
    }
    return { project, md5: base };
  });
  on("save", async p => {
    const id = check.id(p.id);
    const base = p.base === undefined ? undefined : check.md5(p.base);
    const stdin = JSON.stringify(check.object(p.project));
    try {
      return await studio("save", base ? [id, "--base", base] : [id], { stdin });
    } catch (error) {
      // an older ryoku-hub knows only `studio save <id>`: save without the check until it updates
      if (!base || !(error instanceof HubError) || error.message !== "usage: studio save <id>") throw error;
      if (!saidNoBase) console.warn("card-studio: this ryoku-hub has no save --base, so saves skip the conflict check");
      saidNoBase = true;
      return studio("save", [id], { stdin });
    }
  });
  on("rename", p => studio("rename", [check.id(p.id), check.text(p.name, 120)]));
  on("duplicate", p => studio("duplicate", [check.id(p.id)]));
  on("delete", p => studio("delete", [check.id(p.id)]));
  on("schema", () => studio("schema"));
  on("guide", p => studio("guide", p.topic === undefined ? [] : [check.oneOf(p.topic, GUIDES)]));
  on("info", () => ({ version: app.getVersion(), electron: process.versions.electron, chrome: process.versions.chrome }));

  on("read-text", () => clipboard.readText());
  on("write-text", p => clipboard.writeText(check.text(p.text, 4 << 20)));
  on("read-png", () => {
    const image = clipboard.readImage();
    return image.isEmpty() ? null : image.toPNG();
  });
  on("write-png", p => {
    if (!(p.png instanceof Uint8Array) || p.png.byteLength > 64 << 20) throw new Refused("Expected PNG bytes.");
    const image = nativeImage.createFromBuffer(Buffer.from(p.png));
    if (image.isEmpty()) throw new Refused("That is not a picture.");
    clipboard.writeImage(image);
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
