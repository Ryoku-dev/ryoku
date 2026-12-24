// Card files (.ryocard): a whole design sealed in one file, which opens only with its key. The key
// is the text of a QR, so it stays here in main: it goes to ryoku-hub and wl-copy on stdin, and
// into the key picture as a QR. The window gets the checks, a name and pictures. A card from someone
// else is checked here and added only after the window's warning sheet; its code runs nowhere but in
// ryoku-hub's locked box.
import { execFile } from "node:child_process";
import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import { mkdir, mkdtemp, readdir, readFile, rename, rm, stat, writeFile } from "node:fs/promises";
import { basename, dirname, extname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { HubError, run, studio } from "../hub.mts";
import { tr } from "../i18n.mts";
import { copiedFiles, copiedPicture, copiedText } from "../pasted.mts";
import { xdg } from "../paths.mts";
import { granted, isGranted } from "../picks.mts";
import { freePath, picturesDir, shown } from "../pictures.mts";
import type { Context } from "./context.mts";

export interface Check { id: string; title: string; state: "pass" | "warn" | "fail"; detail: string }
export interface Made { ok: boolean; error: string; name: string; by: string; from: string; program: boolean; design: boolean; checks: Check[]; qr: string; folder: string }
export interface Report {
  ok: boolean; name: string; by: string; from: string; program: boolean; design: boolean; older: boolean; checks: Check[];
  picture: string; // the key's own picture, which shows the card; "" when the key came as text
}
export interface Opened { locked: boolean; file: string; report?: Report }

const KEY = /^ryocard:\d+:[\w-]+:([\w-]+):[\w-]+$/;
const PICTURE = /\.(png|jpe?g|webp|bmp)$/i;
// the sheet's wait and hold (CardSheet.js), kept here too so a window that skips them adds nothing
const PAUSE = 6_400;
const input = (value: unknown) => (value && typeof value === "object" ? value : {}) as Record<string, unknown>;
const refuse = (message: string) => new HubError(message, "input");

const hashOf = (file: string) => new Promise<string>((resolve, reject) => {
  const sum = createHash("sha256");
  createReadStream(file).on("data", part => sum.update(part)).on("error", reject).on("end", () => resolve(sum.digest("hex")));
});
/** The sealed file a key belongs to, as hex, or "" when the text is not a key. */
export const keyHash = (text: string) => Buffer.from(KEY.exec(text.trim())?.[1] ?? "", "base64url").toString("hex");
const readKey = (picture: string) => run(["cardfile", "qr-read", picture], { timeout: 30_000 })
  .then(answer => String((answer as { text?: string }).text ?? "").trim(), () => "");
const facts = (answer: Facts) => ({ program: answer.program !== false, design: answer.design === true, by: answer.by ?? "", from: answer.from ?? "" });
interface Facts { program?: boolean; design?: boolean; by?: string; from?: string }
interface Key { text: string; picture: string }
/** The picture a key was read from, for the window to show. What it shows proves nothing. */
async function pictured(path: string): Promise<string> {
  const type = { ".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".webp": "webp" }[extname(path).toLowerCase()];
  if (!type || ((await stat(path).catch(() => null))?.size ?? Infinity) > 8 << 20) return "";
  return readFile(path).then(raw => `data:image/${type};base64,${raw.toString("base64")}`, () => "");
}

function copy(type: string, data: string, sensitive: boolean) {
  return new Promise<void>((resolve, reject) => {
    const child = execFile("wl-copy", [...sensitive ? ["--sensitive"] : [], "--type", type], { timeout: 10_000 }, error =>
      error ? reject(new HubError(tr("The clipboard could not take it. Save it instead."), "error")) : resolve());
    child.stdin?.on("error", () => undefined);
    child.stdin?.end(data);
  });
}

export function register(ctx: Context): void {
  const on = (name: string, fn: (payload: Record<string, unknown>) => unknown) => ctx.handle(`studio:cardfile:${name}`, payload => fn(input(payload)));

  // ---- making one ----

  let last: { path: string; key: string; qr: string; copied?: boolean } | null = null;
  const held = () => {
    if (last) return last;
    throw refuse(tr("Make the card file again."));
  };
  const drawn = async (qr: string) => {
    const dir = await mkdtemp(join(xdg.runtime(), "card-studio-qr-"));
    try {
      const png = join(dir, "qr.png");
      await run(["cardfile", "qr", png], { stdin: qr });
      return await readFile(png);
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  };
  // A copied file must outlive the app, since a chat reads it when it is pasted; a day later it goes.
  const tradeDir = async () => {
    const root = join(xdg.cache(), "ryoku", "card-studio-trade");
    await mkdir(root, { recursive: true, mode: 0o700 });
    for (const old of await readdir(root)) {
      const at = (await stat(join(root, old)).catch(() => null))?.mtimeMs ?? 0;
      if (Date.now() - at > 24 * 60 * 60_000) await rm(join(root, old), { recursive: true, force: true });
    }
    return mkdtemp(join(root, "card-"));
  };
  // both files of a card that is made again, unless they were handed out
  const discard = async () => {
    const old = last;
    last = null;
    if (old && !old.copied) await rm(dirname(old.path), { recursive: true, force: true });
  };

  on("make", async ({ id, name }): Promise<Made> => {
    if (typeof id !== "string" || !/^[0-9a-f]{12}$/.test(id)) throw refuse("That is not a design id.");
    await discard();
    const dir = await tradeDir();
    let path = await freePath(dir, String(name ?? ""), "ryocard");
    let answer: Facts & { qr?: string; checks?: Check[] };
    try {
      answer = await studio("card-file", [id, path], { timeout: 8 * 60_000 }) as typeof answer;
    } catch (error) {
      await rm(dir, { recursive: true, force: true });
      // a card that failed its checks is an answer: the person sees which one and why
      const checks = error instanceof HubError && (error.data as { checks?: Check[] } | undefined)?.checks;
      if (checks) return { ok: false, error: tr("The card did not pass its checks, so no file was written."), name: "", by: "", from: "", program: false, design: false, checks, qr: "", folder: "" };
      throw error;
    }
    if (!answer.qr) throw new HubError("ryoku-hub gave an answer Card Studio cannot read.", "output");
    // a chat full of cards tells them apart by who sent them
    const who = answer.from || answer.by;
    if (who) {
      const signed = await freePath(dir, tr("%1 from %2", String(name ?? ""), who), "ryocard");
      await rename(path, signed);
      path = signed;
    }
    const key = path.replace(/\.ryocard$/, "-key.png"), picture = await drawn(answer.qr);
    await writeFile(key, picture, { mode: 0o600 });
    last = { path, key, qr: answer.qr };
    return { ok: true, error: "", ...facts(answer), checks: answer.checks ?? [], name: basename(path), qr: `data:image/png;base64,${picture.toString("base64")}`, folder: shown(picturesDir()) };
  });

  // The key as a picture worth sending: the window draws the card beside the QR. It is kept only
  // when the QR in it still reads, or the plain one stays.
  on("key", async ({ png }) => {
    const { key, qr } = held();
    if (!(png instanceof Uint8Array) || png.byteLength > 8 << 20) throw refuse("That is not a picture.");
    const plain = await readFile(key);
    await writeFile(key, png, { mode: 0o600 });
    if (await readKey(key) === qr) return { drawn: true };
    await writeFile(key, plain, { mode: 0o600 });
    return { drawn: false };
  });

  on("copy", async () => {
    const { path, key } = held();
    last!.copied = true;
    await copy("text/uri-list", [path, key].map(file => pathToFileURL(file).href).join("\r\n") + "\r\n", false);
  });
  on("save", async () => {
    const made = held(), dir = picturesDir();
    const path = await freePath(dir, basename(made.path, ".ryocard"), "ryocard");
    await writeFile(path, await readFile(made.path), { mode: 0o600 });
    await writeFile(path.replace(/\.ryocard$/, "-key.png"), await readFile(made.key), { mode: 0o600 });
    return { shown: shown(path) };
  });
  // --sensitive keeps the key out of the clipboard history
  on("copy-key", () => copy("text/plain", held().qr, true));
  on("forget", discard);

  // ---- opening one from someone else ----

  let opened: { file: string; hash: string; qr: string; report: Report; sha: string; at: number } | null = null;
  let locked = { file: "", hash: "" };

  // The key can come with the file, lie beside it, or be on the clipboard; only one that names this
  // very file counts.
  async function findKey(file: string, hash: string, beside: string[]): Promise<Key | null> {
    const fits = (text: string) => keyHash(text) === hash ? text.trim() : "";
    const stem = basename(file, extname(file)).toLowerCase();
    const near = await readdir(dirname(file)).catch(() => [] as string[]);
    const pictures = [...beside, ...near.filter(name => PICTURE.test(name) && name.toLowerCase().startsWith(stem)).slice(0, 6).map(name => join(dirname(file), name)),
      ...await copiedFiles().catch(() => [])];
    for (const picture of new Set(pictures.filter(path => PICTURE.test(path)))) {
      const text = fits(await readKey(picture));
      if (text) return { text, picture };
    }
    const copied = fits(await copiedText());
    if (copied) return { text: copied, picture: "" };
    const pasted = await copiedPicture().catch(() => null), text = pasted ? fits(await readKey(pasted)) : "";
    return text ? { text, picture: pasted! } : null;
  }

  async function check(file: string, hash: string, { text: qr, picture }: Key): Promise<Opened> {
    const answer = await run(["cardfile", "check", file], { stdin: qr, timeout: 120_000 })
      .catch(error => { if (error instanceof HubError && error.data) return error.data; throw error; }) as Facts & {
        ok?: boolean; sha256?: string; manifest?: { name?: string } | null; checks?: Check[] };
    const checks = answer.checks ?? [];
    const report: Report = { ok: answer.ok === true && !!answer.sha256, name: answer.manifest?.name ?? "", ...facts(answer), older: checks.some(row => row.id === "seq-older"), checks, picture: picture && await pictured(picture) };
    opened = { file, hash, qr, report, sha: answer.sha256 ?? "", at: Date.now() };
    return { locked: false, file: basename(file), report };
  }

  on("open", async ({ file, beside }): Promise<Opened> => {
    const path = granted(file);
    const size = (await stat(path).catch(() => null))?.size;
    if (!size) throw refuse(tr("That file could not be read. Check that it is still there, then try again."));
    opened = null;
    const hash = await hashOf(path);
    locked = { file: path, hash };
    const key = await findKey(path, hash, Array.isArray(beside) ? beside.filter(isGranted) : []);
    return key ? check(path, hash, key) : { locked: true, file: basename(path) };
  });
  // `file` is a picture of the key; without one the clipboard holds it, as text or as a picture
  on("unlock", async ({ file }): Promise<Opened> => {
    if (!locked.file) throw refuse(tr("Open the card file again."));
    const text = file === undefined ? (await copiedText()).trim() : "";
    const picture = file === undefined ? (KEY.test(text) ? null : (await copiedFiles()).find(path => PICTURE.test(path)) ?? await copiedPicture()) : granted(file);
    const key = picture ? await readKey(picture) : text;
    if (!keyHash(key)) throw refuse(file === undefined ? tr("The clipboard holds no card key. Copy the key picture or its text, then try again.") : tr("There is no card key in that picture."));
    if (keyHash(key) !== locked.hash) throw refuse(tr("That key opens another card. Ask your friend for the key that goes with this file."));
    return check(locked.file, locked.hash, { text: key, picture: picture ?? "" });
  });
  // The hash is of the file the person saw the checks of, so a swapped file is refused.
  on("accept", async ({ older }) => {
    if (!opened?.report.ok) throw refuse(tr("Open the card file again."));
    if (Date.now() - opened.at < PAUSE) throw refuse(tr("Read the warning first, then hold the button."));
    const args = ["cardfile", "accept", "--hash", opened.sha, ...older === true ? ["--allow-older"] : [], opened.file];
    const answer = await run(args, { stdin: opened.qr, timeout: 5 * 60_000 }) as { cardId: string; design?: boolean; designError?: string; rendered?: boolean };
    opened = null;
    locked = { file: "", hash: "" };
    return { id: answer.cardId, design: answer.design === true, designError: answer.designError ?? "" };
  });
  on("close", () => { opened = null; locked = { file: "", hash: "" }; });

  // A card with code of its own plays in ryoku-hub's locked box, in the box's window. The answer
  // comes when that window closes, or at once with the reason it did not open.
  on("play", async ({ id }) => {
    if (typeof id !== "string" || !/^[0-9a-f]{16}$/.test(id)) throw refuse("That is not a received card.");
    await run(["cardfile", "play", id], { timeout: 35 * 60_000 });
  });
}
