// Sharing a card as one picture (design.md R24). Go draws and signs every file: `studio render` for
// a design, `cards render own` for the classic card. It is drawn once into this run's own folder, so
// what the window shows, what Copy hands over and what Save keeps are the same bytes.
import { randomUUID } from "node:crypto";
import { rmSync } from "node:fs";
import { copyFile, mkdtemp, readFile, rm, stat } from "node:fs/promises";
import { join } from "node:path";
import { HubError, run, studio } from "../hub.mts";
import { fileName, freePath, picturesDir, shown } from "../pictures.mts";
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

export interface Worn { worn: { id: string; name: string } | null; failed: boolean }

export async function wornState(): Promise<Worn> {
  // a failed `studio worn` is not "nothing worn": the classic card would be sent on a guess
  const answer = await studio("worn").then(value => value as { live: { id: string; name: string } | null }, () => null);
  return { worn: answer?.live ? { id: answer.live.id, name: answer.live.name } : null, failed: !answer };
}

// The clip a design holds travels in its PNG only; "" is none, null that it could not be checked.
const videoOf = (id: string) => studio("video", ["get", id]).then(value => String((value as { revision?: string } | null)?.revision || ""), () => null);

const EXTENSIONS = { png: "png", gif: "gif", card: "ryokucard", sticker: "png" } as const;
type Kind = keyof typeof EXTENSIONS;
interface Drawn { dir: string; file: string; name: string }
const drawn = new Map<string, Drawn>();
process.on("exit", () => { for (const { dir } of drawn.values()) rmSync(dir, { recursive: true, force: true }); });
async function drop(tokens = [...drawn.keys()]): Promise<void> {
  for (const token of tokens) {
    const old = drawn.get(token);
    drawn.delete(token);
    if (old) await rm(old.dir, { recursive: true, force: true });
  }
}

/** studio://share/<token>.<ext>: the picture the person is about to send, and nothing else. */
export async function shareResponse(url: string): Promise<Response> {
  const [, token, extension] = /^\/([0-9a-f-]{36})\.(png|gif)$/.exec(new URL(url).pathname) ?? [];
  const item = drawn.get(token);
  const body = item?.file.endsWith(`.${extension}`) ? await readFile(item.file).catch(() => null) : null;
  if (!body) return new Response(null, { status: 404 });
  return new Response(new Uint8Array(body), { headers: {
    "content-type": `image/${extension}`, "x-content-type-options": "nosniff", "cache-control": "no-store",
    "access-control-allow-origin": "studio://app", "content-security-policy": "default-src 'none'; sandbox",
  } });
}

// `profile set|unset|reset` print nothing: the write is done once profile.json holds it (as ipc/profile.mts)
const written = () => ({ output: join(xdg.config(), "ryoku", "profile.json") });

export function register(ctx: Context): void {
  ctx.handle("studio:share:state", () => wornState());
  ctx.handle("studio:share:pictures", () => shown(picturesDir()));

  // No id draws the classic card this machine wears.
  ctx.handle("studio:share:draw", async payload => {
    const { id, base, kind, name, code } = object(payload);
    if (!Object.hasOwn(EXTENSIONS, String(kind))) throw refuse(`Expected one of ${Object.keys(EXTENSIONS).join(", ")}.`);
    if (id !== undefined && (typeof id !== "string" || !/^[0-9a-f]{12}$/.test(id))) throw refuse("That is not a design id.");
    if (base !== undefined && (typeof base !== "string" || !/^[0-9a-f]{32}$/.test(base))) throw refuse("That is not an md5.");
    if (code !== undefined && (typeof code !== "string" || !/^(none|[01](\.\d{1,3})?,[01](\.\d{1,3})?)$/.test(code))) throw refuse("That is not a place on the card.");
    const video = id === undefined ? "" : await videoOf(id);
    if (video === null) throw refuse(tr("Could not verify the saved video. Reopen Video before sharing."));
    if (video && kind !== "png") throw refuse(tr("Share a video as the original PNG."));
    if (id === undefined) {
      const { worn, failed } = await wornState();
      if (worn || failed || kind === "card" || kind === "sticker") throw refuse(tr("The card changed. Close Share and open it again."));
    }
    const dir = await mkdtemp(join(xdg.runtime(), "card-studio-share-"));
    const title = fileName(typeof name === "string" ? name : "");
    const file = join(dir, `${title}.${EXTENSIONS[kind as Kind]}`);
    try {
      const problems = id === undefined
        ? await run(["cards", "render", "own", kind === "png" ? "still" : "moving", file], { timeout: 90_000 }).then(() => [])
        : await studio("render", [id, file, ...base ? ["--base", base as string] : [], ...kind === "sticker" ? ["--plane", "sticker"] : [], ...code ? ["--code", code as string] : []], { output: file })
          .then(answer => (answer as { problems?: { layer?: string; problem: string }[] }).problems ?? [], error => {
            throw (error as Error).message === "changed" ? refuse(tr("The design changed while it was being drawn. Try again with the latest version.")) : error;
          });
      if (id !== undefined && await videoOf(id) !== video) throw refuse(tr("The video changed. Share the card again."));
      const token = randomUUID();
      drawn.set(token, { dir, file, name: title });
      // still and moving of the last look, and the one before it while its picture leaves the window
      await drop([...drawn.keys()].slice(0, -4));
      return { token, url: `studio://share/${token}.${EXTENSIONS[kind as Kind]}`, bytes: (await stat(file)).size, problems };
    } catch (error) {
      await rm(dir, { recursive: true, force: true });
      throw error;
    }
  });
  const held = (payload: unknown) => {
    const item = drawn.get(String(object(payload).token));
    if (item) return item;
    throw refuse(tr("The card changed. Close Share and open it again."));
  };
  // `cards copy` offers the file itself, so the proof in it survives, and keeps its own copy of it
  ctx.handle("studio:share:copy", async payload => { await run(["cards", "copy", held(payload).file], { timeout: 30_000 }); });
  ctx.handle("studio:share:save", async payload => {
    const { file, name } = held(payload);
    const to = await freePath(picturesDir(), name, file.split(".").pop()!);
    await copyFile(file, to);
    return { shown: shown(to) };
  });
  ctx.handle("studio:share:close", () => drop());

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
