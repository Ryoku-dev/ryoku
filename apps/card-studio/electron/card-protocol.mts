// Go validates the pack, media and Binder. Keep only the names from its
// answers, and check the bytes again when a verified print changes in place.
import { createHash } from "node:crypto";
import { lstat } from "node:fs/promises";
import { basename, extname, join, relative } from "node:path";
import { readContained, studioAppDir, xdg } from "./paths.mts";

interface Entry {
  id: string; printRev?: string; sceneArtRev?: string; scene?: unknown; design?: Pack | null;
  hero?: { rev?: string; file?: string; motionFile?: string; motionSha?: string };
  verified?: boolean; badgeCheck?: string; record?: string;
  signed?: boolean; publication?: string; approvalState?: string;
}
interface Pack {
  dir: string;
  spec: { badge: { emblem: string }; card: { art: { image: string }[]; background?: string; frame?: string; glow?: string } };
}
// proof: a file holding the digest the rev was cut from, for bytes Go re-encoded
interface Picture { root: string; file: string; rev?: string; proof?: string }
const cards = new Map<string, Picture>();
const packs = new Map<string, Picture>();
const traded = new Map<string, Picture>();
const previews = new Map<string, Picture>();
const media = new Map<string, Picture>();
const types: Record<string, string> = {
  png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", webp: "image/webp", gif: "image/gif", webm: "video/webm",
};

// TradingCard.qml: a friend's picture and motion need a verified badge or a
// live or kept record, and their design a verified badge or an approved publication
export function listedCards(entries: Entry[]): void {
  cards.clear();
  traded.clear();
  const root = join(xdg.data(), "ryoku", "cards");
  for (const entry of entries) {
    const { id, hero } = entry;
    if (!/^[0-9a-f]{16}$/.test(id)) continue;
    const add = (file: string, rev = "", proof?: string) => {
      if (/^([0-9a-f]{12}|[0-9a-f]{64})$/.test(rev)) cards.set(file, { root, file, rev, proof });
    };
    const file = id + ".png";
    add(file, entry.printRev || (hero?.file === join(root, file) ? hero.rev : undefined));
    if (entry.scene) add(id + ".scene.png", entry.sceneArtRev);
    const verified = entry.verified === true && entry.badgeCheck === "ok";
    if (verified || entry.record === "live" || entry.record === "kept") {
      if (hero?.file === join(root, id + "-record.png") && hero.rev?.length === 12) add(id + "-record.png", hero.rev, id + "-record.sha");
      const sha = hero?.motionSha ?? "", motion = id + "-approved-" + sha + extname(hero?.motionFile ?? "");
      if (sha.length === 64 && /\.(gif|webp)$/.test(motion) && hero!.motionFile === join(root, motion)) add(motion, sha);
    }
    const approved = entry.signed === true && /^[0-9a-f-]{36}$/.test(entry.publication ?? "") &&
      ["current", "historical", "last-known"].includes(entry.approvalState ?? "");
    if (entry.design && (verified || approved)) addPack(traded, id, entry.design);
  }
}

export function badgePacks(status: { design?: Pack | null; worn?: Pack | null }): void {
  packs.clear();
  for (const base of ["design", "worn"] as const) {
    const pack = status[base];
    if (pack) addPack(packs, base, pack);
  }
}

// The design the Badge tab shows on Your card before it is worn (Badge.preview): Go checked the
// folder, and its spec names files, so each is taken from that folder by name alone.
export type PackSpec = Pack["spec"];
export function previewPack(pack: { dir: string; spec: PackSpec } | null): void {
  previews.clear();
  if (!pack) return;
  const own = (path: string) => join(pack.dir, basename(path));
  const { badge, card } = pack.spec;
  addPack(previews, "preview", { dir: pack.dir, spec: {
    badge: { emblem: own(badge.emblem) },
    card: { background: card.background && own(card.background), frame: card.frame && own(card.frame), glow: card.glow && own(card.glow), art: card.art.map(a => ({ image: own(a.image) })) },
  } });
}

function addPack(into: Map<string, Picture>, base: string, pack: Pack) {
  const { badge, card } = pack.spec;
  for (const path of [badge.emblem, card.background, card.frame, card.glow, ...card.art.map(a => a.image)]) {
    if (!path) continue;
    const file = relative(pack.dir, path);
    if (/^[a-z0-9][a-z0-9_-]{0,31}\.(png|jpe?g|gif|webp)$/.test(file)) into.set(base + "/" + file, { root: pack.dir, file });
  }
}

export function currentMedia(info: { file?: string; poster?: string; digest?: string; cutout?: string }): void {
  media.clear();
  const root = join(xdg.cache(), "ryoku", "card-current-media-v1");
  for (const path of [info.file, info.poster, info.cutout]) {
    if (!path) continue;
    const file = relative(root, path);
    if (/^(current\.(png|jpg|webp|gif|webm)|poster\.png|cutout\.png)$/.test(file))
      media.set(file, { root, file, rev: path === info.file ? info.digest : undefined });
  }
}

async function picture(url: string): Promise<Picture | undefined> {
  const u = new URL(url);
  if (u.protocol !== "studio:" || u.username || u.password || u.port || (u.search && !/^\?v=[a-f0-9]{12,64}$/.test(u.search))) return;
  const name = u.pathname.slice(1);
  if (u.host === "cards") {
    const item = cards.get(name);
    return !u.search || u.searchParams.get("v") === item?.rev ? item : undefined;
  }
  if (u.host === "pack") return packs.get(name) ?? traded.get(name) ?? previews.get(name);
  if (u.host !== "hero") return;
  if (name === "caracalla.png") {
    const studio = studioAppDir();
    if (studio) return { root: join(studio, "..", "art"), file: name };
  }
  const gallery = /^gallery\/([a-z0-9_-]+\.(?:png|gif))$/.exec(name);
  if (gallery) {
    const { app } = await import("electron");
    return { root: join(app.getPath("pictures"), "ryodecors"), file: gallery[1] };
  }
  return media.get(name);
}

export async function cardResponse(url: string): Promise<Response> {
  const item = await picture(url);
  const missing = () => new Response(null, { status: 404 });
  if (!item || !await lstat(join(item.root, item.file)).then(s => s.isFile(), () => false)) return missing();
  const body = await readContained(item.root, item.file);
  if (!body) return missing();
  const digest = item.proof ? (await readContained(item.root, item.proof))?.toString() ?? "" : createHash("sha256").update(body).digest("hex");
  if (item.rev && !digest.startsWith(item.rev)) return missing();
  return new Response(new Uint8Array(body), { headers: {
    "content-type": types[item.file.split(".").pop()!], "x-content-type-options": "nosniff",
    "access-control-allow-origin": "studio://app", "content-security-policy": "default-src 'none'; sandbox",
    "cache-control": "no-store",
  } });
}
