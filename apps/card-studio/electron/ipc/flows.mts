// The flows area (WP7): designs state, the music and video clip dialogs, the design share dialog,
// and what Import asks of Go. Every lasting change is a ryoku-hub verb; this area writes nothing
// except its own state under Electron's state folder (never the projects root).
import { randomUUID } from "node:crypto";
import { app, dialog } from "electron";
import { mkdir, mkdtemp, rename, rm, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";
import { cardFacts } from "../card-facts.mts";
import { listedCards } from "../card-protocol.mts";
import { HubError, run, studio } from "../hub.mts";
import { profileRun } from "../profile-edit.mts";
import { projectsDir, readContained, xdg } from "../paths.mts";
import { check, Refused, type Context } from "./context.mts";
import { tr } from "../i18n.mts";
import { whileAsking } from "../quit.mts";
import { readThumb, writeThumb } from "../thumbs.mts";

// Node waits longer than Go, so Go's words arrive first: a song is decoded within 30 s (we wait
// 120 s), a clip takes up to 110 s to compress and 30 s for its poster (we wait 180 s), and a
// transferred archive reads up to 32 MB (195 s, or the R4 default of 20 s).
const MUSIC = { timeout: 120_000 };
const VIDEO = { timeout: 180_000 };
const ARCHIVE = { timeout: 195_000 };
const RENDER = ["png", "gif", "card", "sticker"] as const;
const COPIED = ["copy", "save"] as const;
// what each place lets a person pick, in the words the file dialog shows (G9, R39, R40)
const CHOOSE = {
  song: { name: "Songs", extensions: ["mp3", "m4a", "aac", "ogg", "opus", "wav", "flac"] },
  video: { name: "Videos", extensions: ["mp4", "mov", "webm"] },
  card: { name: "Ryoku cards", extensions: ["png", "jpg", "jpeg", "webp", "gif", "bmp", "ryokucard", "mp4", "webm", "mkv"] },
  archive: { name: "Card Studio designs", extensions: ["ryokuproject"] },
  artwork: { name: "Pictures", extensions: ["png", "jpg", "jpeg", "webp", "gif", "bmp", "svg", "ase", "aseprite"] },
} as const;
const CHOSEN = Object.keys(CHOOSE) as (keyof typeof CHOOSE)[];

// Electron's own state folder: what this app remembers, and nothing the desktop or Go reads
const stateDir = () => join(app.getPath("userData"), "flows");
const chosenFolder = { song: "music", video: "videos", card: "downloads", archive: "downloads", artwork: "pictures" } as const;
const cardId = (value: unknown) => matching(value, /^[a-f0-9]{16}$/, "That is not a received card.");
const printRev = (value: unknown) => matching(value, /^[a-f0-9]{12}$/, "That is not a print revision.");
function matching(value: unknown, pattern: RegExp, message: string) {
  if (typeof value !== "string" || !pattern.test(value)) throw new Refused(message);
  return value;
}

async function lastProject(root: string) {
  const bytes = await readContained(root, "state.json");
  try {
    if (bytes && bytes.length <= 8192) return matching(JSON.parse(String(bytes)).lastProject, /^(?:[a-f0-9]{12})?$/, "That is not a design id.");
  } catch { /* Ignore old state the app cannot read. */ }
  return undefined;
}

const path = (value: unknown) => {
  const text = check.text(value, 4096);
  if (!text.startsWith("/") || text.startsWith("//")) throw new Refused("Expected a local file.");
  return text;
};
// Files Go reads must come from the person's own pick in the file dialog, never a name the window made up.
const picked = new Set<string>();
const pickedFile = (value: unknown) => {
  const text = path(value);
  if (!picked.has(text)) throw new Refused("Choose that file again.");
  return text;
};

// a whole number in the range Go itself accepts, so a bad one reads as a refusal and not as a call
const number = (value: unknown, from: number, to: number) => {
  if (typeof value !== "number" || !Number.isInteger(value) || value < from || value > to) {
    throw new Refused(`Expected a whole number from ${from} to ${to}.`);
  }
  return value;
};

// Go's absolute answer for the window's studio:// name, checked against the folder it owns: a clip
// the design holds, or the preview an inspect call decoded into the cache. Nothing else plays.
function musicUrl(source: unknown, id: string, saved: string, preview: string) {
  if (source === join(saved, "music.opus")) return `studio://music/clip/${id}.opus`;
  return source === join(preview, `${id}.wav`) ? `studio://music/preview/${id}.wav` : "";
}

function videoUrl(source: unknown, poster: unknown, id: string, saved: string, preview: string) {
  const clip = source === join(saved, "video.mp4") ? `studio://video/clip/${id}.mp4` : "";
  const cover = poster === join(saved, "poster.png") ? `studio://video/cover/${id}.png` : "";
  return clip && cover ? { clip, cover }
    : source === join(preview, "video.mp4") && poster === join(preview, "poster.png")
      ? { clip: `studio://video/preview/${id}.mp4`, cover: `studio://video/previewposter/${id}.png` } : null;
}

export function register(ctx: Context): void {
  const on = (name: string, fn: (payload: Record<string, unknown>) => unknown) =>
    ctx.handle(`studio:flows:${name}`, payload => fn(check.object(payload ?? {})));

  // ---- what the window remembers: the last design, and the open one's thumbnail ----

  // the QML Studio's state, read once and read only, so an older run's last design is not lost (G7)
  on("state", async () => {
    const remembered = await lastProject(stateDir());
    return { lastProject: remembered ?? await lastProject(join(xdg.data(), "ryoku", "card-studio")) ?? "" };
  });
  let remembering = Promise.resolve();
  on("remember", p => {
    const id = p.id === "" ? "" : check.id(p.id);
    const pending = remembering.then(async () => {
      const dir = stateDir(), next = join(dir, "state-next.json");
      await mkdir(dir, { recursive: true, mode: 0o700 });
      await writeFile(next, JSON.stringify({ lastProject: id }), { mode: 0o600 });
      await rename(next, join(dir, "state.json"));
    });
    remembering = pending.catch(() => undefined);
    return pending;
  });
  // the open design's tile, drawn by the window and kept under its own state folder
  on("thumb", async p => {
    const id = check.id(p.id), dir = join(stateDir(), "thumbs"), file = `${id}.png`;
    if (p.png === undefined) {
      const current = await stat(join(projectsDir(), id, "project.json")).catch(() => null);
      const cached = await stat(join(dir, file)).catch(() => null);
      if (!current || !cached || cached.mtimeMs < current.mtimeMs) return null;
      return readThumb(dir, file);
    }
    const png = p.png;
    if (!(png instanceof Uint8Array) || png.byteLength > 2 << 20) throw new Refused("That thumbnail is not a picture this app keeps.");
    await writeThumb(dir, file, png);
    return null;
  });

  on("thumb-project", p => studio("load", [check.id(p.id)]));

  // ---- Create: the designs that ship with the Hub ----

  // a song, a clip, a friend's card, an archive or a picture: the person names the file, Go reads it
  on("choose", async p => {
    const kind = check.oneOf(p.kind, CHOSEN);
    const { name, extensions } = CHOOSE[kind];
    const win = ctx.window();
    const options = { title: check.text(p.title, 200), defaultPath: app.getPath(chosenFolder[kind]),
      properties: ["openFile" as const], filters: [{ name, extensions: [...extensions] }] };
    const { canceled, filePaths } = win ? await whileAsking(dialog.showOpenDialog(win, options)) : await whileAsking(dialog.showOpenDialog(options));
    const file = canceled ? null : filePaths[0] ?? null;
    if (file) { picked.add(file); if (picked.size > 16) picked.delete(picked.values().next().value!); }
    return file;
  });

  // names only: the window reaches the picture and the project through studio://templates
  on("templates", async () => {
    const list = await studio("templates", [], { timeout: 15_000 });
    return (Array.isArray(list) ? list : []).map(({ id, name, moves }: { id: string; name: string; moves: boolean }) => ({ id, name, moves }));
  });

  // ---- Music (R39): every write names the revision the dialog was shown ----

  on("music", async p => {
    const id = check.id(p.id);
    const action = check.oneOf(p.action, ["get", "inspect", "set", "remove", "cancel"] as const);
    const args: string[] = [action, id];
    if (action === "inspect") args.push(pickedFile(p.file));
    if (action === "set") args.push(String(number(p.start, 0, 600_000)), String(number(p.span, 5_000, 60_000)));
    if (action === "set" || action === "remove" || action === "cancel") args.push(matching(p.revision, /^[a-f0-9]{1,16}$/, "That is not a music revision."));
    const answer = await studio("music", args, MUSIC) as { durationMs?: number; peaks?: number[]; source?: string; revision?: string };
    if (!answer?.revision) return null;
    const url = musicUrl(answer.source, id, join(projectsDir(), id), join(xdg.cache(), "ryoku", "studio-music"));
    if (!url) throw new HubError("The clip is not where Card Studio keeps it.", "output");
    const { source: _source, ...facts } = answer;
    return { ...facts, url: `${url}?v=${answer.revision}` };
  });
  // a received print's media, decoded into Go's cache on demand, by the name the entry verified
  on("card-media", async p => {
    const kind = check.oneOf(p.kind, ["music", "video"] as const);
    const id = cardId(p.id), rev = printRev(p.rev);
    const { source } = await run(["cards", kind, id, rev], ARCHIVE) as { source?: string };
    const name = `${kind === "music" ? "card-audio" : "card-video"}-${id}-${rev}.${kind === "music" ? "wav" : "mp4"}`;
    if (source !== join(xdg.cache(), "ryoku", "team", name)) throw new HubError("The card's media is not where Card Studio keeps it.", "output");
    return `studio://${kind}/card/${name}`;
  });

  // ---- Video (R40): the facts, the clip and the cover, never Go's paths ----

  on("video", async p => {
    const id = check.id(p.id);
    const action = check.oneOf(p.action, ["get", "inspect", "set", "remove", "cancel"] as const);
    const args: string[] = [action, id];
    if (action === "inspect") args.push(pickedFile(p.file));
    if (action === "set") args.push(String(number(p.at, 0, 60_000)));
    if (action === "set" || action === "remove" || action === "cancel") args.push(matching(p.revision, /^[a-f0-9]{24}$/, "That is not a video revision."));
    const answer = await studio("video", args, VIDEO) as Record<string, unknown>;
    if (!answer?.revision) return null;
    const folders = videoUrl(answer.source, answer.poster, id, join(projectsDir(), id, "video"), join(xdg.cache(), "ryoku", "studio-video", id));
    // the file names stay in main: the window gets its own studio:// names for the same bytes
    const { source: _source, poster: _poster, ...facts } = answer;
    if (!folders) throw new HubError("The video is not where Card Studio keeps it.", "output");
    return { ...facts, clip: `${folders.clip}?v=${facts.revision}`, cover: `${folders.cover}?v=${facts.revision}` };
  });

  // ---- the design share dialog: one render, into the pictures folder with a unique name ----

  on("share", async p => {
    const id = check.id(p.id), base = check.md5(p.base);
    const kind = check.oneOf(p.kind, RENDER), way = check.oneOf(p.way, COPIED);
    const linked = p.linked === true;
    if (linked && kind !== "png" && kind !== "gif") throw new Refused("Only a whole picture can be hosted.");
    const ext = kind === "card" ? "ryokucard" : kind === "sticker" ? "png" : kind;
    const user = String(homedir().split("/").pop() ?? "").replace(/[^A-Za-z0-9._-]/g, "").slice(0, 53);
    const at = new Date(), pad = (n: number, wide = 2) => String(n).padStart(wide, "0");
    const stamp = `${at.getFullYear()}${pad(at.getMonth() + 1)}${pad(at.getDate())}-${pad(at.getHours())}${pad(at.getMinutes())}${pad(at.getSeconds())}-${pad(at.getMilliseconds(), 3)}`;
    const scratch = way === "copy" ? await mkdtemp(join(xdg.runtime(), "card-studio-share-")) : null;
    const folder = scratch ?? app.getPath("pictures");
    try {
      await mkdir(folder, { recursive: true });
      const out = join(folder, `ryoku-card-${user || "card"}-${stamp}-${randomUUID().slice(0, 8)}.${ext}`);
      const argv = [id, out, "--base", base];
      if (linked) argv.push("--linked");
      if (kind === "sticker") argv.push("--plane", "sticker");
      if (way === "copy") argv.push("--copy");
      // Go's one-word refusal, in the words the editor's render path uses
      const answer = await studio("render", argv, { output: out }).catch(error => {
        throw error instanceof Error && error.message === "changed" ? new Refused(tr("The design changed while it was being drawn. Try again with the latest version.")) : error;
      }) as { bytes?: number; problems?: { layer?: string; problem: string }[] };
      const shown = out.startsWith(`${homedir()}/`) ? `~${out.slice(homedir().length)}` : out;
      return { file: scratch ? "" : out, shown: scratch ? "" : shown, bytes: answer.bytes ?? 0, problems: answer.problems ?? [] };
    } finally {
      if (scratch) await rm(scratch, { recursive: true, force: true });
    }
  });

  // ---- Import: editable archives, and the Binder's original files ----

  on("import-project", p => studio("import-project", [pickedFile(p.file)], ARCHIVE));
  // The picker grants exactly one export there. The renderer flushes again after it returns so
  // the file can only contain a design the person still has open and whose changes are saved.
  let exportFolder: string | null = null;
  on("export-folder", async p => {
    const win = ctx.window();
    const options = { title: check.text(p.title), defaultPath: app.getPath("documents"), properties: ["openDirectory" as const] };
    const { canceled, filePaths } = win ? await whileAsking(dialog.showOpenDialog(win, options)) : await whileAsking(dialog.showOpenDialog(options));
    return exportFolder = canceled ? null : filePaths[0] ?? null;
  });
  on("export-project", p => {
    const id = check.id(p.id), folder = path(p.folder);
    if (folder !== exportFolder) throw new Refused("Choose where to save an editable copy first.");
    exportFolder = null;
    const name = check.text(p.name, 120).replace(/[/\\]/g, "-").replace(/^\.+/, "").trim() || "Ryoku";
    const at = new Date(), pad = (n: number) => String(n).padStart(2, "0");
    const stamp = `${at.getFullYear()}${pad(at.getMonth() + 1)}${pad(at.getDate())}-${pad(at.getHours())}${pad(at.getMinutes())}${pad(at.getSeconds())}`;
    return studio("export-project", [id, join(folder, `${name}-${stamp}.ryokuproject`)], ARCHIVE);
  });
  type Entry = Parameters<typeof listedCards>[0][number] & { hero?: { kind?: string; source?: string; file?: string } };
  let cards: Entry[] = [];
  on("card-list", async p => {
    const view = await run(["cards", p.refresh === true ? "refresh" : "list"], { timeout: 45_000 }) as { cards: Entry[] };
    cards = view.cards ??= [];
    listedCards(cards);
    return view;
  });
  on("compare-facts", cardFacts);
  on("card-picture", async p => {
    const id = cardId(p.id), entry = cards.find(entry => entry.id === id), hero = entry?.hero;
    if (hero?.kind === "gallery") {
      const source = matching(hero.source, /^[a-z0-9_-]+(?:\.(?:png|gif))?$/, "Their picture could not be used.");
      return profileRun(["set", "hero.kind=gallery", `hero.source=${source}`], { text: true });
    }
    const base = join(xdg.data(), "ryoku", "cards", id);
    const record = entry?.verified && entry.badgeCheck === "ok" || entry?.record === "live" || entry?.record === "kept";
    if (hero?.kind !== "custom" || !(hero.file === `${base}.png` || record && hero.file === `${base}-record.png`)) throw new Refused("Their picture could not be used.");
    const answer = await run(["profile", "picture", hero.file], ARCHIVE) as { source: string };
    const source = matching(answer.source, /^[a-z0-9_-]+\.(?:png|gif|webp)$/, "Their picture could not be used.");
    return profileRun(["set", "hero.kind=custom", `hero.source=${source}`, "hero.style=photo", "hero.fit=false",
      "hero.zoom=1", "hero.focalX=0.5", "hero.focalY=0.5", "hero.brightness=0", "hero.contrast=0", "hero.saturation=0"], { text: true });
  });
  on("card-edition", p => run(["cards", "edition", cardId(p.id), printRev(p.rev),
    ...(p.discard === undefined ? [] : ["--discard-current", printRev(p.discard)])], ARCHIVE));
  // the ORIGINAL file, never a screenshot or a re-encoded picture (docs/card-security.md)
  on("card-add", p => {
    const file = p.clipboard === true ? "--clipboard" : pickedFile(p.file);
    return run(["cards", "add", file], ARCHIVE);
  });
  on("card-remove", p => run(["cards", "remove", cardId(p.id)], { text: true }));
}
