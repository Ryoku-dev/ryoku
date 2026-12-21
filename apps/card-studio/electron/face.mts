// A design with a QML face is drawn by the Hub only. This runs `studio render <id> <file.webp>`
// for the saved revision and keeps the answer under the cache, so each revision is drawn once.
// Pure Node, so the unit tests run it against a fake ryoku-hub on PATH.
import { mkdir, readdir, readFile, rename, rm, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { HubError, studio } from "./hub.mts";
import { tr } from "./i18n.mts";
import { faceDir } from "./paths.mts";

export interface Face { url: string; fps: number; frames: number; loop: number }
// null: nothing to show yet and nothing wrong (a newer revision or a quit took over)
export type FaceAnswer = Face | { failed: string } | null;

export const CAPABILITY = "render-webp";
// Go gives the draw 6 min and the encode 2 more, so it always reports first
const TIMEOUT = 510_000;
const KEEP = 2;

const stem = (md5: string) => `${md5}.webp`;
const valid = (f: Partial<Face>): f is Face =>
  Number.isInteger(f.frames) && f.frames! >= 1 && f.frames! <= 240 && typeof f.fps === "number" && f.fps >= 1 && f.fps <= 60
  && typeof f.loop === "number" && f.loop > 0 && f.loop < 3600;

async function cached(root: string, id: string, md5: string): Promise<Face | null> {
  try {
    if (!(await stat(join(root, id, stem(md5)))).isFile()) return null;
    const meta = JSON.parse(await readFile(join(root, id, `${md5}.json`), "utf8")) as Partial<Face>;
    return valid(meta) ? { url: `studio://face/${id}/${md5}.webp`, fps: meta.fps, frames: meta.frames, loop: meta.loop } : null;
  } catch { return null; }
}

// the newest two saved revisions stay, so undoing one edit is still a cache hit
async function prune(dir: string, keep: string): Promise<void> {
  const names = (await readdir(dir).catch(() => [])).filter(n => /^[0-9a-f]{32}\.webp$/.test(n));
  const dated = await Promise.all(names.map(async n => ({ n, t: (await stat(join(dir, n)).catch(() => null))?.mtimeMs ?? 0 })));
  const old = dated.filter(d => d.n !== stem(keep)).sort((a, b) => b.t - a.t).slice(KEEP - 1);
  for (const { n } of old) await Promise.all([rm(join(dir, n), { force: true }), rm(join(dir, n.replace(/\.webp$/, ".json")), { force: true })]);
}

// one hub render at a time for the whole app, and one in flight per design
let slot: Promise<unknown> = Promise.resolve();
const flights = new Map<string, { md5: string; controller: AbortController; promise: Promise<FaceAnswer> }>();

/** Ask for a design's face at a saved revision. Never throws for the quiet cases. */
export function faceRender(id: string, md5: string, capable: () => Promise<boolean>, root = faceDir()): Promise<FaceAnswer> {
  const live = flights.get(id);
  if (live?.md5 === md5) return live.promise;
  live?.controller.abort();
  const controller = new AbortController();
  const work = async (): Promise<FaceAnswer> => {
    const hit = await cached(root, id, md5);
    if (hit) return hit;
    if (controller.signal.aborted) return null;
    if (!(await capable().catch(() => false))) return { failed: tr("Update Ryoku to see this design move here.") };
    const dir = join(root, id), part = join(dir, `.${md5}.part.webp`);
    await mkdir(dir, { recursive: true, mode: 0o700 });
    try {
      // the Hub picks moving output by the .webp ending, so the part file keeps it
      const done = await studio("render", [id, part, "--base", md5], { timeout: TIMEOUT, signal: controller.signal }) as Partial<Face>;
      if (controller.signal.aborted) return null;
      if (!valid(done)) throw new HubError("ryoku-hub gave a face Card Studio cannot read.", "output");
      // a problem with no layer is the face itself: its QML did not load, so the loop is blank
      const broken = (done as { problems?: { layer?: string; problem: string }[] }).problems?.find(p => !p.layer);
      if (broken) throw new HubError(broken.problem, "output");
      const meta = { fps: done.fps, frames: done.frames, loop: done.loop };
      await writeFile(join(dir, `${md5}.json.part`), JSON.stringify(meta), { mode: 0o600 });
      await rename(join(dir, `${md5}.json.part`), join(dir, `${md5}.json`));
      await rename(part, join(dir, stem(md5)));
      await prune(dir, md5);
      return { url: `studio://face/${id}/${md5}.webp`, ...meta };
    } catch (error) {
      // a newer saved revision asks again; a quit or a newer ask cancels
      if (error instanceof HubError && (error.kind === "canceled" || error.kind === "conflict" || error.message === "changed")) return null;
      return { failed: error instanceof Error ? error.message : String(error) };
    } finally {
      await rm(part, { force: true });
    }
  };
  const turn = slot.then(work);
  slot = turn.catch(() => undefined);
  const promise = turn.finally(() => { if (flights.get(id)?.promise === promise) flights.delete(id); });
  flights.set(id, { md5, controller, promise });
  return promise;
}

/** Stops every render, queued or running; the app is quitting. */
export function abortFaces(): void {
  for (const f of flights.values()) f.controller.abort();
}
