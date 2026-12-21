// The system card's Share place (CardShare.qml, ShareImages.qml). Go draws and signs every card:
// `cards render own` for the worn card, `studio render` for the Advanced rows. A Copy renders to
// a private file and `cards copy` offers that file, so the proof survives (design.md R24).
import { mkdtemp, rm } from "node:fs/promises";
import { homedir, userInfo } from "node:os";
import { join } from "node:path";
import { HubError, run, studio } from "../hub.mts";
import { profileRun } from "../profile-edit.mts";
import { xdg } from "../paths.mts";
import { tr } from "../i18n.mts";
import type { Context } from "./context.mts";

// context.mts loads Electron, so the checks here are plain, and the tests can import this file
const refuse = (message: string) => new HubError(message, "input");
const object = (value: unknown): Record<string, unknown> => {
  if (value && typeof value === "object" && !Array.isArray(value)) return value as Record<string, unknown>;
  throw refuse("Expected an object.");
};
const oneOf = <T extends string>(value: unknown, list: readonly T[]): T => {
  if ((list as readonly unknown[]).includes(value)) return value as T;
  throw refuse(`Expected one of ${list.join(", ")}.`);
};
const id = (value: unknown): string => {
  if (typeof value === "string" && /^[0-9a-f]{12}$/.test(value)) return value;
  throw refuse("That is not a design id.");
};

// Paths.qml: the session's XDG_PICTURES_DIR unless it names the home folder itself
export function picturesDir(): string {
  const home = process.env.HOME || homedir();
  const clean = (process.env.XDG_PICTURES_DIR || "").replace(/\/+$/, "");
  return clean && clean !== home ? clean : join(home, "Pictures");
}

const pad = (n: number, width = 2) => String(n).padStart(width, "0");
// CardShare.fileName and destination: ryoku-card-<user>-<yyyyMMdd-HHmmss-zzz>.<ext>
export function shareName(ext: string, now = new Date()): string {
  const user = (process.env.USER || userInfo().username).replace(/[^A-Za-z0-9._-]/g, "").slice(0, 53) || "card";
  const stamp = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}-${pad(now.getMilliseconds(), 3)}`;
  return `ryoku-card-${user}-${stamp}.${ext}`;
}

export interface Worn { worn: { id: string; name: string } | null; free: boolean; video: boolean; videoFailed: boolean; revision: string }

export async function wornState(): Promise<Worn> {
  // a failed `studio worn` is not "nothing worn": the video guard must not be skipped on a guess
  const answer = await studio("worn").then(value => value as { live: { id: string; name: string } | null }, () => null);
  if (!answer) return { worn: null, free: false, video: false, videoFailed: true, revision: "" };
  const { live } = answer;
  if (!live) return { worn: null, free: false, video: false, videoFailed: false, revision: "" };
  const [free, video] = await Promise.all([
    studio("get", [live.id, "card.sticker.enabled"]).then(value => value === true, () => false),
    studio("video", ["get", live.id]).then(value => ({ revision: String((value as { revision?: string })?.revision || ""), failed: false }), () => ({ revision: "", failed: true })),
  ]);
  return { worn: { id: live.id, name: live.name }, free, video: !!video.revision, videoFailed: video.failed, revision: video.revision };
}

const shown = (path: string) => {
  const home = process.env.HOME || homedir();
  return home.length > 1 && path.startsWith(home) ? "~" + path.slice(home.length) : path;
};

// Copy renders into a folder only this run can read and offers the file; Save writes a new name
// in Pictures. The folder goes away either way: `cards copy` keeps its own persistent file.
async function deliver(job: "copy" | "save", ext: string, make: (path: string) => Promise<unknown>) {
  if (job === "save") {
    const path = join(picturesDir(), shareName(ext));
    await make(path);
    return { path, shown: shown(path), copied: false };
  }
  const dir = await mkdtemp(join(xdg.runtime(), "card-studio-share-"));
  try {
    const path = join(dir, `card.${ext}`);
    await make(path);
    await run(["cards", "copy", path], { timeout: 30_000 });
    return { path, shown: shown(path), copied: true };
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

// `profile set|unset|reset` print nothing: the write is done once profile.json holds it (as ipc/profile.mts)
const written = () => ({ output: join(xdg.config(), "ryoku", "profile.json") });

export function register(ctx: Context): void {
  ctx.handle("studio:share:state", () => wornState());
  ctx.handle("studio:share:pictures", () => shown(picturesDir()));

  ctx.handle("studio:share:own", async payload => {
    const input = object(payload);
    const job = oneOf(input.job, ["copy", "save"] as const);
    const still = input.still === true;
    const now = await wornState();
    // CardShare.draw: a video card is the signed PNG only, and waits for the video check
    if (now.videoFailed) throw refuse(tr("Could not verify the saved video. Reopen Video before sharing."));
    if (now.video && !still) throw refuse(tr("Share a video as the original PNG."));
    // CardShare.run: a card drawn for one video revision is not offered if the video changed meanwhile
    return deliver(job, still ? "png" : "gif", async path => {
      await run(["cards", "render", "own", still ? "still" : "moving", path], { timeout: 90_000 });
      const after = await wornState();
      if (after.revision !== now.revision || after.videoFailed !== now.videoFailed) {
        await rm(path, { force: true });
        throw refuse(tr("The video changed. Share the card again."));
      }
    });
  });

  // the Advanced rows: Legacy sticker and .ryokucard, made from the worn design as the design
  // share dialog makes them
  ctx.handle("studio:share:worn", async payload => {
    const input = object(payload);
    const wornId = id(input.id);
    const kind = oneOf(input.kind, ["sticker", "card"] as const);
    const job = oneOf(input.job, ["copy", "save"] as const);
    const now = await wornState();
    if (now.worn?.id !== wornId) throw refuse(tr("Wear this design to share it from here."));
    if (!now.free) throw refuse(tr("Choose Free canvas before sharing a playable file."));
    if (now.video || now.videoFailed) throw refuse(tr("Share a video as the original PNG."));
    const sticker = kind === "sticker";
    return deliver(job, sticker ? "png" : "ryokucard", path =>
      studio("render", [wornId, path, ...(sticker ? ["--plane", "sticker"] : [])]));
  });

  // Back to stock (design.md R33): the old profile is kept for the undo
  ctx.handle("studio:share:stock", async () => {
    const before = await run(["profile", "get"]) as Record<string, unknown>;
    await profileRun(["reset"], written());
    return { before };
  });

  // `profile set` takes path=value pairs, and `text` takes its strings as they are
  ctx.handle("studio:share:restore", async payload => {
    const { profile } = object(payload);
    const old = object(profile);
    // what stock wrote that the old profile never had goes through `profile unset` (R33)
    const stock = await run(["profile", "get"]).then(value => object(value), () => ({} as Record<string, unknown>));
    const oldText = object(old.text ?? {});
    for (const [key, value] of Object.entries(stock)) {
      if (key === "text" && value && typeof value === "object") {
        for (const name of Object.keys(value)) if (!(name in oldText)) await profileRun(["unset", `text.${name}`], written());
      } else if (!(key in old)) await profileRun(["unset", key], written());
    }
    const pairs: string[] = [];
    for (const [key, value] of Object.entries(old)) {
      if (key === "text" && value && typeof value === "object") {
        for (const [name, text] of Object.entries(value)) {
          pairs.push(`text.${name}=${typeof text === "string" ? text : JSON.stringify(text)}`);
        }
      } else {
        pairs.push(`${key}=${JSON.stringify(value)}`);
      }
    }
    if (pairs.length) await profileRun(["set", ...pairs], written());
  });
}
