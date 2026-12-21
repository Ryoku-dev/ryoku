// The editor's calls (WP6): everything the store and the Design workspace ask of ryoku-hub beyond
// core's load and save. None of them writes project.json (R19): pictures come in with
// `import --file-only`, pastes without --add, depth and cloud with --patch, and the store saves
// each answer itself through `save --base`. The only project.json writer here is the recovered
// copy (`save --copy`), which makes a new design.
import { execFile } from "node:child_process";
import { watch } from "node:fs";
import { mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { HubError, studio } from "../hub.mts";
import { projectsDir, readContained, xdg } from "../paths.mts";
import { check, Refused, type Context } from "./context.mts";

const PLANES = ["background", "art0", "art1", "art2", "art3", "frame", "emblem"] as const;
const MODES = ["auto", "layers", "picture"] as const;
const DEPTH = ["cutout", "map", "parallax", "lasso"] as const;
const PICTURE = /\.(png|jpe?g|webp|gif|bmp|ase|aseprite)$/i;
const PICTURE_BYTES = 32 << 20; // what ryoku-hub reads of a picture (mediaOutputLimit)
const SVG_BYTES = 4 << 20;      // what studio paste takes
// the worker's own words when its Python packages are missing (studiodepth.py)
const NO_PYTHON = "Depth needs Python with numpy, opencv-python-headless and onnxruntime.";

const path = (value: unknown) => {
  const text = check.text(value, 4096);
  if (!text.startsWith("/")) throw new Refused("Expected a full path.");
  return text;
};
// a private folder in the run's runtime dir for files that live only while one call runs
async function scratch<T>(use: (dir: string) => Promise<T>): Promise<T> {
  const dir = await mkdtemp(join(xdg.runtime(), "card-studio-editor-"));
  try {
    return await use(dir);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}
// a picture's bytes as `studio import --file-only` answers them; an SVG is markup, so it comes in
// as a pasted picture would (Project.qml importFile)
async function importFile(id: string, file: string, plane: string) {
  if (/\.svg$/i.test(file)) {
    const text = await readFile(file, "utf8").catch(() => { throw new HubError("That file could not be read.", "error"); });
    if (Buffer.byteLength(text) > SVG_BYTES) throw new Refused("That drawing is larger than Card Studio takes (4 MiB).");
    return { paste: await studio("paste", [id, "--plane", plane, "--mode", "picture"], { stdin: text }) };
  }
  if (!PICTURE.test(file)) throw new Refused("Choose a picture: PNG, JPEG, WebP, GIF, BMP, SVG or Aseprite.");
  return { picture: await studio("import", [id, file, "--file-only"]) };
}

// Depth's Python, asked once per run: the local models need numpy, OpenCV and onnxruntime (R16)
let python: Promise<string | null> | undefined;
const depthReady = () => python ??= new Promise(resolve => {
  execFile("python3", ["-EP", "-c", "import numpy, cv2, onnxruntime"], { timeout: 20_000 }, error => resolve(error ? NO_PYTHON : null));
});

export function register(ctx: Context): void {
  const on = (name: string, fn: (payload: Record<string, unknown>) => unknown) =>
    ctx.handle(`studio:editor:${name}`, payload => fn(check.object(payload ?? {})));

  // Save mine as a copy, or Save as a new design for a deleted one (R21): missing pictures are
  // left out and listed in `dropped`
  on("copy", p => studio("save", [check.id(p.id), "--copy"], { stdin: JSON.stringify(check.object(p.project)) }));
  // the window gets the facts and the poster frame the card draws as its art, never Go's paths
  on("video", async p => {
    const id = check.id(p.id);
    const { source: _source, poster: _poster, ...video } = await studio("video", ["get", id]) as { revision?: string; source?: string; poster?: string };
    if (!video.revision) return null;
    const cover = await readContained(projectsDir(), `${id}/video/poster.png`);
    return { ...video, cover: cover && cover.length <= PICTURE_BYTES ? new Uint8Array(cover) : null };
  });
  on("import", p => importFile(check.id(p.id), path(p.file), check.oneOf(p.plane ?? "art0", PLANES)));
  // a dropped file's own bytes (the window cannot name its path), kept only while Go reads them
  on("import-bytes", p => {
    const id = check.id(p.id);
    const name = check.text(p.name, 255).replace(/^.*[/\\]/, "") || "picture.png";
    const bytes = p.bytes;
    if (!(bytes instanceof Uint8Array)) throw new Refused("Expected the file's bytes.");
    if (bytes.byteLength > PICTURE_BYTES) throw new Refused("That picture is larger than Card Studio takes (32 MiB).");
    return scratch(async dir => {
      const file = join(dir, name);
      await writeFile(file, bytes, { mode: 0o600 });
      return importFile(id, file, check.oneOf(p.plane ?? "art0", PLANES));
    });
  });
  on("paste", p => studio("paste", [check.id(p.id), "--plane", check.oneOf(p.plane, PLANES), "--mode", check.oneOf(p.mode ?? "auto", MODES)],
    { stdin: check.text(p.text, SVG_BYTES) }));
  on("depth-ready", depthReady);
  on("depth", p => {
    const marks = Array.isArray(p.marks) ? p.marks : [];
    if (marks.length > 512) throw new Refused("At most 512 marks.");
    const points = marks.map(mark => {
      const [x, y, keep] = Array.isArray(mark) ? mark : [];
      if (typeof x !== "number" || typeof y !== "number" || !(x >= 0 && x <= 1 && y >= 0 && y <= 1)) throw new Refused("Marks are between 0 and 1.");
      return `${x},${y},${keep ? 1 : 0}`;
    });
    return studio("depth", [check.id(p.id), check.text(p.layer, 64), check.oneOf(p.mode, DEPTH), ...points, "--patch"]);
  });
  on("depth-install", () => studio("depth", ["install"]));
  on("cloud", p => studio("cloud", [check.id(p.id), path(p.file), "--patch"]));
  // Exact preview: the QML card at the revision the window saved, read into memory, never kept
  on("render", p => {
    const id = check.id(p.id);
    const base = check.md5(p.base);
    return scratch(async dir => {
      const out = join(dir, "exact.png");
      await studio("render", [id, out, "--base", base], { output: out });
      return new Uint8Array(await readFile(out));
    });
  });
  on("wear", p => p.id === "" ? studio("unwear") : studio("wear", [check.id(p.id)]));
  on("worn", () => studio("worn"));

  // `studio video set` and `remove` touch project.json's time and leave its bytes, which core's
  // watcher compares, so the open design's folder is followed here for that touch alone. The
  // video folder's mark (swapped whole by set, gone after remove) tells it from a save's touch
  let unfollow = () => {};
  on("follow", p => {
    unfollow();
    const id = check.id(p.id);
    const file = join(projectsDir(), id, "project.json");
    let last = 0;
    let timer: NodeJS.Timeout | undefined;
    const look = () => stat(file).then(async info => {
      if (last && info.mtimeMs !== last) {
        const video = await stat(join(projectsDir(), id, "video")).then(dir => `${dir.ino}:${dir.ctimeMs}`, () => "");
        ctx.send("studio:editor:touched", { id, video });
      }
      last = info.mtimeMs;
    }, () => undefined);
    let watcher: ReturnType<typeof watch> | undefined;
    try {
      watcher = watch(join(projectsDir(), id), () => {
        clearTimeout(timer);
        timer = setTimeout(look, 150);
      });
      watcher.on("error", () => undefined);
    } catch { /* the folder is gone; core's watcher says so */ }
    void look();
    unfollow = () => {
      clearTimeout(timer);
      watcher?.close();
    };
  });
}
