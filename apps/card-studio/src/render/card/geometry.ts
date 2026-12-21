// TradingCard.livePlaneRect and livePlaneBox, ArtLayers, CardPin,
// CardSticker and Lithic.cornerRadius at 1f47947a0. All in card units.
import * as PinLayout from "@hub/components/about/PinLayout.js";
import * as Rarity from "@hub/registry/rarity.js";
import type { BinderEntry, DesignSpec } from "../../shared/api/card.ts";
import type { CardScene, Project, Sticker } from "../../shared/project.ts";
import type { CardSource, CardState, PlaneName, Rect, Style } from "../core/types.ts";

export const rect = (x: number, y: number, width: number, height = width): Rect => ({ x, y, width, height });
export const card = rect(0, 0, 630, 880);
/** Room a turning card needs around its box, in card units: a flip's near edge reaches 1.44 times the
 *  card's height, so 200 above and below, and 32 at each side (WP3-F3). `CardState.bleed` asks for it. */
export const BLEED = { x: 32, y: 200 };
export const windowBox = rect(30, 104, 570, 400);
export const art = rect(33, 107, 564, 394);
export const seal = rect(502, 78, 104);
export const inset = (box: Rect, d: number) => rect(box.x + d, box.y + d, box.width - d * 2, box.height - d * 2);
export const centred = (box: Rect, w: number, h = w) => rect(box.x + (box.width - w) / 2, box.y + (box.height - h) / 2, w, h);

// RyokuMark.qml's SVG paths, ink then accent, each joined from its quoted pieces
export function markPaths(qml: string): string[] {
  return Array.from(qml.matchAll(/path:\s*((?:"[^"]+"(?:\s*\+\s*)?)+)/g),
    m => Array.from(m[1].matchAll(/"([^"]+)"/g), part => part[1]).join(""));
}

export function corner(style: Style, cut: number, box: Rect): number {
  if (!cut || style === "lithic") return cut;
  const radius = style === "fluent" ? (cut <= 5 ? 4 : 8)
    : style === "adwaita" ? (cut <= 3 ? 6 : cut <= 5 ? 9 : cut <= 8 ? 12 : 18)
    : cut <= 3 ? 4 : cut <= 5 ? 8 : cut <= 8 ? 12 : cut <= 12 ? 16 : 28;
  return Math.min(radius, box.width / 2, box.height / 2);
}

// LithicStyles.qml: the weight and FixedHeight line of each role the card's words use
const t = (weight: number, line: number) => ({ weight, line });
export const TYPE: Record<Style, Record<"name" | "title" | "label" | "detail" | "proof" | "monoSm", { weight: number; line: number }>> = {
  lithic: { name: t(700, 56), title: t(500, 20), label: t(500, 16), detail: t(400, 18), proof: t(400, 21), monoSm: t(400, 15) },
  material: { name: t(400, 44), title: t(500, 24), label: t(500, 20), detail: t(400, 20), proof: t(400, 24), monoSm: t(400, 16) },
  adwaita: { name: t(700, 40), title: t(700, 20), label: t(700, 20), detail: t(400, 18), proof: t(400, 21), monoSm: t(400, 16) },
  fluent: { name: t(700, 52), title: t(500, 20), label: t(400, 20), detail: t(400, 16), proof: t(400, 20), monoSm: t(400, 16) },
};

// LiveDesign.qml at 9b751b474: a design with a video keeps its words and palette but shows no planes,
// scene, effects or own face, and gets an Orbit sticker on the back when it has none. Kept per project,
// so a frame reads the same card each time.
const VIDEO_SCENE: CardScene = { preset: "print", night: false, yaw: 0, pitch: 0, zoom: 1, wind: 0, amount: 0,
  finish: "", filter: "", grain: 0, strength: 0, reveal: "" };
const ORBIT: Sticker = { enabled: true, back: true, finish: "orbit", x: 1, y: 1, large: false, details: false };
const filmed = new WeakMap<Project, Project>();
export function designOf(source: CardSource): Project | null {
  if (source.kind !== "design") return null;
  const { project } = source;
  if (!source.video) return project;
  let shown = filmed.get(project);
  if (!shown) filmed.set(project, shown = { ...project, face: "", layers: [], card: { ...project.card, effects: [],
    scene: VIDEO_SCENE, sticker: project.card.sticker?.enabled ? project.card.sticker : ORBIT } });
  return shown;
}
export function worldShown(project: Project | null): boolean {
  const preset = project?.card.scene?.preset;
  return !!project?.card.sticker?.enabled && !!preset && preset !== "print" && !project.face;
}
// only a focused card builds an environment; a Binder tile keeps the exact poster (TradingCard.sceneFocused)
export const buildsWorld = (source: CardSource): boolean => source.kind !== "print" || source.focused !== false;
// a received print carries its scene only when it plays one; the pointer and keys turn that world too
export function worldOf(source: CardSource): boolean {
  if (source.kind !== "print") return worldShown(designOf(source));
  if (source.focused === false) return false;
  const preset = source.entry.scene?.preset;
  return !!preset && preset !== "print";
}

// TradingCard.qml: a friend's picture needs a verified badge or a live or kept
// record, their design a verified badge or an approved publication
const verified = (e: BinderEntry) => e.verified === true && e.badgeCheck === "ok";
export const recordPicture = (e: BinderEntry) => verified(e) || e.record === "live" || e.record === "kept";

// The baked pack a face draws from, with the revision its picture URLs carry:
// a worn pack has no sha, but Go names its folder by one
export function packOf({ source, profile }: CardState): { spec: DesignSpec; base: string; revision: string } | null {
  if (source.kind === "pack") {
    const pack = source.base === "design" || source.base === "worn" ? profile?.badge?.[source.base] : null;
    return { spec: source.spec, base: source.base, revision: source.revision || pack?.sha || /\/([0-9a-f]{64})$/.exec(pack?.dir ?? "")?.[1] || "" };
  }
  const e = source.kind === "print" ? source.entry : null;
  const approved = e?.signed === true && /^[0-9a-f-]{36}$/.test(e.publication ?? "") &&
    ["current", "historical", "last-known"].includes(e.approvalState ?? "");
  return e?.design && (verified(e) || approved) ? { spec: e.design.spec, base: e.id, revision: e.design.sha ?? "" } : null;
}

export function sceneOf(source: CardSource): CardScene | null {
  if (source.kind === "print") return source.entry.scene ?? null;
  const project = designOf(source);
  return project?.card.sticker?.enabled && !project.face ? project.card.scene : null;
}

export function stickerOf(source: CardSource): Sticker | null {
  if (source.kind === "print") return source.entry.scene?.sticker ?? null;
  const sticker = designOf(source)?.card.sticker;
  return sticker?.enabled ? sticker : null;
}

export function rarity({ source, profile }: CardState) {
  const f = profile?.facts;
  return Rarity.of(source.kind === "print" ? source.entry.hw : f && {
    threads: f.threads, cpu: f.cpu, ramGb: f.ramGb, gpus: [f.gpu, f.gpu2],
    displays: f.displays, refresh: f.refresh, width: f.width,
  });
}

export const stampBox = (s: Sticker) => PinLayout.posterCode({ ...s, back: false, hidden: false }, card.width, card.height);
export const pinBadge = ({ source, profile }: CardState) => source.kind === "print" ? source.entry.scenePin : profile?.badge?.badge;

export function pinBox(state: CardState): Rect | null {
  const s = stickerOf(state.source);
  if (!s || state.turn >= .5 || (state.capturing && !state.editingPin) ||
    !(pinBadge(state) || (state.source.kind !== "print" && state.editingPin && state.previewPin))) return null;
  const width = Math.round(116 * (s.pinSize || 1));
  const stamp = s.hidden || s.back ? null : stampBox(s);
  const { x, y } = PinLayout.position(s, width, card.width, card.height, stamp);
  return rect(x, y, width);
}

export function innerPin(box: Rect, s: Sticker): Rect {
  return centred(box, box.width * (s.pinStyle === "crest" ? .68 : s.pinStyle === "halo" ? .78 : 1));
}

export function planeBox(state: CardState, name: PlaneName): Rect {
  const s = stickerOf(state.source);
  if (name === "emblem") {
    const pin = pinBox(state);
    const box = pin && s ? innerPin(pin, s) : seal;
    return centred(box, box.width * .27);
  }
  if (s || name === "frame") return { ...card };
  return name === "background" ? inset(card, rarity(state).level >= 7 ? 20 : 14) : { ...art };
}

export function cover(box: Rect, aspect: number, zoom = 1): Rect {
  const w = Math.max(box.width, box.height * aspect) * zoom;
  return centred(box, w, w / aspect);
}

export function planeRect(state: CardState, name: PlaneName, aspect: number, depth: number): Rect {
  const box = planeBox(state, name);
  if (name.startsWith("art")) return cover(box, aspect, 1.025 + depth * .12);
  return name === "emblem" || stickerOf(state.source) ? box : cover(box, aspect);
}

// TradingCard's arrival for a focused print, from .78 (a turn reveal) or 1.15
// to 1 over 900 ms OutCubic, times the look's motion scale. The host knows focus, so it drives
// CardState.entrance.
export function entranceScale(settings: CardScene | null, ms: number, motionScale = 1): number {
  if (!settings || settings.reveal === "none" || (settings.reveal !== "turn" && settings.preset !== "print")) return 1;
  return 1 + (settings.reveal === "turn" ? -.22 : .15) * Math.max(0, 1 - ms / (900 * motionScale)) ** 3;
}

// A sparkle's opacity: after a pause of .4 s per index it dims to .15 and comes
// back to .95 over 700 ms InOutSine each, rests, and repeats from where it rests
export function glimmer(time: number, index: number, moving: boolean): number {
  if (!moving) return .85;
  const period = 2.6 + index * .4, t = time % period - index * .4, from = time < period ? .85 : .95;
  const ease = (x: number) => (1 - Math.cos(Math.PI * x)) / 2;
  return t < 0 ? from : t < .7 ? from + (.15 - from) * ease(t / .7) : t < 1.4 ? .15 + .8 * ease(t / .7 - 1) : .95;
}

export function phase(seconds: number, loopMs: number): number {
  return loopMs >= 1000 && loopMs <= 6000 ? (seconds * 1000 % loopMs) / loopMs : 0;
}

export function flipProgress(ms: number, motionScale = 1) {
  const t = Math.min(1, Math.max(0, ms / (390 * motionScale)));
  return t < .5 ? 4 * t ** 3 : 1 - 4 * (1 - t) ** 3;
}
