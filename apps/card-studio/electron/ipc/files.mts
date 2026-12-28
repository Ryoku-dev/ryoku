// Everything a person brings to the window: a drop, a paste, an open dialog. Main says what each
// thing is, so the window can put it where it belongs: a card in the binder, a design in Design,
// a picture on the card. Dropped paths come from the preload, never from the page.
import { dialog, ipcMain } from "electron";
import { existsSync } from "node:fs";
import { stat } from "node:fs/promises";
import { basename, extname } from "node:path";
import { run } from "../hub.mts";
import { tr } from "../i18n.mts";
import { clipboardTypes, copiedFiles, copiedPicture, copiedText, PASTE_LIMIT, scratch } from "../pasted.mts";
import { grant, granted } from "../picks.mts";
import { whileAsking } from "../quit.mts";
import { trustedFrame } from "../window.mts";
import { check, Refused, type Context } from "./context.mts";

export type ArrivalKind = "cardfile" | "key" | "card" | "project" | "picture" | "song" | "video" | "other";
/** One thing that arrived. `file` is granted; `own` marks the person's own card. */
export interface Arrival { kind: ArrivalKind; file: string; name: string; own?: boolean }

const KINDS: [ArrivalKind, string[]][] = [
  ["cardfile", ["ryocard"]], ["card", ["ryokucard"]], ["project", ["ryokuproject"]],
  ["picture", ["png", "jpg", "jpeg", "webp", "gif", "bmp", "avif", "svg", "ase", "aseprite"]],
  ["song", ["mp3", "m4a", "aac", "ogg", "opus", "wav", "flac"]], ["video", ["mp4", "mov", "webm", "mkv"]],
];
const CARRIES_CARD = /\.(png|jpe?g|webp|gif|bmp)$/i; // pictures that can be a card or a card file's key
const KEY = /-key\.png$/i;
export const isKeyText = (text: string) => /^\s*ryocard:\d+:[\w-]+:[\w-]+:[\w-]+\s*$/.test(text);

export async function look(file: string): Promise<Arrival> {
  const extension = extname(file).slice(1).toLowerCase();
  const kind = KINDS.find(([, extensions]) => extensions.includes(extension))?.[0] ?? "other";
  const plain = { kind, file, name: basename(file) };
  if (kind !== "picture" || !CARRIES_CARD.test(file)) return plain;
  const seen = await run(["cards", "peek", file], { timeout: 30_000 }).catch(() => null) as { card?: boolean; name?: string; own?: boolean } | null;
  if (seen?.card) return { ...plain, kind: "card", name: seen.name || plain.name, own: seen.own === true };
  // the key of a card file is a still picture with one QR in it
  if (extension === "gif" || (await stat(file).catch(() => null))?.size! > 16 << 20) return plain;
  return await run(["cardfile", "qr-read", file], { timeout: 30_000 }).then(() => true, () => false) ? { ...plain, kind: "key" } : plain;
}

let dropped: string[] = [];
/** Files a file manager opened wait here like a drop: the window takes them. */
export const offer = (paths: string[]) => { dropped = paths.map(grant); };

export function register(ctx: Context): void {
  // `on`, not `handle`: the page can only invoke, so this one is the preload's alone
  ipcMain.on("studio:files:drop", (event, paths: unknown) => {
    dropped = trustedFrame(event.senderFrame) && Array.isArray(paths)
      ? paths.filter((path): path is string => typeof path === "string" && path.startsWith("/")).slice(0, 8).map(grant) : [];
  });
  const all = async (files: string[]) => {
    const found = await Promise.all(files.map(look));
    // people pick the picture they recognise, which is the key: its card file is often right beside it
    const card = found.some(item => item.kind === "cardfile") ? "" : found.find(item => item.kind === "key" && KEY.test(item.file))?.file.replace(KEY, ".ryocard");
    return card && existsSync(card) ? [...found, await look(grant(card))] : found;
  };

  ctx.handle("studio:files:take", () => {
    const files = dropped;
    dropped = [];
    return all(files);
  });
  // a picture dragged out of a browser has no file, so its bytes come here
  ctx.handle("studio:files:bytes", async payload => {
    const { name, bytes } = check.object(payload);
    if (!(bytes instanceof Uint8Array) || bytes.byteLength > PASTE_LIMIT) throw new Refused(tr("That picture is larger than Card Studio takes (32 MiB)."));
    const title = check.text(name, 255), extension = extname(title).slice(1).toLowerCase();
    if (!KINDS.some(([, extensions]) => extensions.includes(extension))) return { kind: "other", file: "", name: title } satisfies Arrival;
    return { ...await look(await scratch(extension, bytes)), name: title };
  });
  ctx.handle("studio:files:paste", async (): Promise<Arrival[]> => {
    if (isKeyText(await copiedText())) return [{ kind: "key", file: "", name: "" }];
    const types = await clipboardTypes();
    const files = await copiedFiles(types);
    if (files.length) return all(files);
    const picture = await copiedPicture(types);
    return picture ? [{ ...await look(picture), name: tr("Picture") }] : [];
  });
  ctx.handle("studio:files:look", payload => look(granted(check.object(payload).file)));
  ctx.handle("studio:files:choose", async payload => {
    const win = ctx.window();
    const cards = check.object(payload ?? {}).only === "cards";
    const picked = cards ? ["ryocard", "ryokucard", "png", "jpg", "jpeg", "webp", "gif", "bmp", "mp4", "webm", "mkv"] : KINDS.flatMap(([, extensions]) => extensions);
    const options = { title: cards ? tr("Add a card") : tr("Open a file"), properties: ["openFile" as const, "multiSelections" as const],
      filters: [{ name: cards ? tr("Ryoku cards") : tr("Cards, designs, pictures, songs and videos"), extensions: picked }] };
    const { canceled, filePaths } = await whileAsking(win ? dialog.showOpenDialog(win, options) : dialog.showOpenDialog(options));
    const found = await all((canceled ? [] : filePaths.slice(0, 8)).map(grant));
    // a video a chat saved a card as is still a card here; the binder reads it
    return cards ? found.map(item => item.kind === "video" ? { ...item, kind: "card" as const } : item) : found;
  });
}
