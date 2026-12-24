// The edits a design takes, as pure functions of the project: a port of editor/Project.qml at
// cs/base 324f8fda8 (upstream 3dd4b8264 plus the WP1b stack). Each returns the next project, or
// the same object when nothing changed, so the store's change() makes it one undo step.
import * as Studio from "@hub/studio/editor/Studio.js";
import { tr } from "../shared/i18n.ts";
import type { Card, Layer, LayerKind, Palette, PlaneName, Project } from "../shared/project.ts";

export const CAP = Studio.LIMITS.layers;
export const fullText = () => tr("A design holds up to %1 layers. Remove one to add another.", CAP);
export const full = (count: number) => count >= CAP;

const KINDS: LayerKind[] = ["shape", "icon", "image", "text", "path", "qml"];
const plain = (v: unknown): v is Record<string, unknown> => !!v && typeof v === "object" && !Array.isArray(v);
export type Spec = Partial<Layer> & Record<string, unknown>;
export type Restack = "front" | "back" | "forward" | "backward";
export interface Picture { asset: string; width: number; height: number; frames: number; durations?: number[] }

/** Words name their own layer, until the person gives it a name. */
const wordsName = (text: string) => text.replace(/\s+/g, " ").trim().slice(0, Studio.LIMITS.name) || tr("Text");
const unnumbered = (name: string) => name.replace(/ \d+$/, "");

function defaultName(kind: LayerKind, spec: Spec): string {
  if (spec.name) return String(spec.name);
  if (kind === "text") return wordsName(String(spec.text || "RYOKU"));
  if (kind === "image") return tr("Picture");
  if (kind === "path") return tr("Drawing");
  if (kind === "qml") return String(spec.src || "").replace(/\.qml$/, "");
  return kind === "icon" ? tr("Icon") : tr("Shape");
}

// a picture keeps its own proportions inside the plane, at most 0.6 of its height and 0.8 of its width
function defaultSize(kind: LayerKind, src: unknown, plane: PlaneName, data: Project) {
  if (kind === "text") return { w: 0.6, h: 0.16 };
  if (kind === "qml") return { w: 1, h: 1 };
  const info = kind === "image" ? data.assets?.[String(src)] : { width: 1, height: 1 };
  if (!info || !(info.width > 0) || !(info.height > 0)) return { w: 0.4, h: 0.4 };
  const size = Studio.planeSize(plane)!;
  // a shape on the whole card starts small enough to leave the art in sight
  let h = kind !== "image" && size.height > size.width ? 0.24 : 0.6;
  let w = h * (info.width / info.height) * (size.height / size.width);
  if (w > 0.8) {
    h *= 0.8 / w;
    w = 0.8;
  }
  return { w, h };
}

/** `name`, or with a number when the design already has one: rows of the same name cannot be told apart. */
function freshName(name: string, taken: readonly string[]): string {
  if (!taken.includes(name)) return name;
  const base = name.replace(/ \d+$/, "").slice(0, Studio.LIMITS.name - 4);
  let n = 2;
  while (taken.includes(`${base} ${n}`)) n++;
  return `${base} ${n}`;
}

export function makeLayer(spec: Spec, data: Project): Layer {
  const kind = KINDS.includes(spec.kind as LayerKind) ? spec.kind as LayerKind : "shape";
  const plane = Studio.plane(String(spec.plane)) ? spec.plane as PlaneName : "art0";
  const size = defaultSize(kind, spec.src, plane, data);
  const out: Record<string, unknown> = {
    id: Studio.newId(data.layers.map(l => l.id)),
    name: freshName(defaultName(kind, spec), data.layers.map(l => l.name)),
    plane, kind, src: "", text: kind === "text" ? "RYOKU" : "", font: "display",
    x: 0.5, y: 0.5, w: size.w, h: size.h, rotation: 0, skewX: 0, flipX: false, flipY: false, opacity: 1,
    color: kind === "image" || kind === "qml" ? "" : data.card.palette.ink,
    outline: { width: 0, color: "#000000" }, mirror: false, visible: true, locked: false, group: "", motion: [],
  };
  for (const [k, v] of Object.entries(spec)) if (k !== "id" && k !== "kind" && k !== "plane" && k !== "name" && v !== undefined) out[k] = v;
  if (kind === "text") out.src = "";
  return Studio.clampLayer(out) as unknown as Layer;
}

export function withLayers(p: Project, layers: Layer[]): Project {
  return { ...p, layers };
}

export function addLayer(p: Project, spec: Spec): { project: Project; id: string } | null {
  if (full(p.layers.length)) return null;
  const made = makeLayer(spec, p);
  return { project: withLayers(p, [...p.layers, made]), id: made.id };
}

// a part patched field by field keeps its others; null takes it off
export function patched(p: Project, layer: Layer, patch: Spec): Layer {
  const next: Record<string, unknown> = { ...layer, ...patch };
  if (layer.kind === "text" && typeof patch.text === "string" && patch.name === undefined && unnumbered(layer.name) === unnumbered(wordsName(layer.text))) {
    next.name = wordsName(patch.text);
  }
  if (plain(patch.outline)) next.outline = { ...layer.outline, ...patch.outline };
  for (const part of ["fill", "shadow", "adjust"] as const) {
    if (plain(patch[part])) next[part] = { ...Studio.PARTS[part], ...(layer[part] ?? {}), ...patch[part] };
    const value = next[part] as { color?: string } | undefined;
    if (value?.color === "accent") next[part] = { ...value, color: p.card.palette.accent };
  }
  next.id = layer.id;
  return Studio.clampLayer(next) as unknown as Layer;
}

export function updateMany(p: Project, ids: readonly string[], patch: Spec): Project {
  let hit = false;
  const layers = p.layers.map(l => {
    if (!ids.includes(l.id)) return l;
    hit = true;
    return patched(p, l, patch);
  });
  return hit ? withLayers(p, layers) : p;
}

export function remove(p: Project, ids: readonly string[]): Project {
  const layers = p.layers.filter(l => !ids.includes(l.id));
  return layers.length === p.layers.length ? p : withLayers(p, layers);
}

// copies sit just above their originals, offset a little so they can be told apart; a copied
// group becomes a new group and a copied part follows its copied parent
export function duplicate(p: Project, ids: readonly string[], by = 0.03): { project: Project; ids: string[]; full: boolean } {
  const taken = p.layers.map(l => l.id);
  const groups: Record<string, string> = {};
  const links: Record<string, string> = {};
  const out: Layer[] = [];
  const fresh: string[] = [];
  let capped = false;
  for (const l of p.layers) {
    out.push(l);
    if (!ids.includes(l.id) || capped) continue;
    if (full(p.layers.length + fresh.length)) {
      capped = true;
      continue;
    }
    const copy = { ...l, id: Studio.newId(taken), name: freshName(l.name, [...p.layers, ...out].map(x => x.name)), x: l.x + by, y: l.y + by };
    if (l.group) {
      groups[l.group] ??= Studio.newId(p.layers.map(x => x.group).concat(Object.values(groups)), "g");
      copy.group = groups[l.group];
    }
    links[l.id] = copy.id;
    taken.push(copy.id);
    fresh.push(copy.id);
    out.push(copy);
  }
  if (!fresh.length) return { project: p, ids: [], full: capped };
  const layers = out.map(l => fresh.includes(l.id) && l.parentPart && links[l.parentPart] ? { ...l, parentPart: links[l.parentPart] } : l);
  return { project: withLayers(p, layers), ids: fresh, full: capped };
}

export function move(p: Project, id: string, toIndex: number): Project {
  const layers = p.layers.slice();
  const from = layers.findIndex(l => l.id === id);
  const to = Math.round(Studio.clamp(toIndex, 0, layers.length - 1));
  if (from < 0 || from === to) return p;
  const [moved] = layers.splice(from, 1);
  layers.splice(to, 0, moved);
  return withLayers(p, layers);
}

// restacks layers within their planes; the chosen keep their own order, every other plane its places
export function order(p: Project, ids: readonly string[], how: Restack): Project {
  const layers = p.layers.slice();
  for (const plane of Studio.planes) {
    const slots: number[] = [];
    layers.forEach((l, i) => { if (l.plane === plane) slots.push(i); });
    const sorted = Studio.reorder(slots.map(i => layers[i]), ids, how);
    slots.forEach((at, i) => { layers[at] = sorted[i]; });
  }
  return layers.some((l, i) => l !== p.layers[i]) ? withLayers(p, layers) : p;
}

/** A picture main will take (electron/ipc/editor.mts: 32 MiB); checked before the file is read. */
export const fitsPicture = (file: { size: number }) => file.size <= 32 << 20;

// the art plane a new layer joins: the front one in use that draws its layers as they are
export function homePlane(p: Project): PlaneName {
  if (p.card.sticker?.enabled) return "frame";
  for (let i = 3; i > 0; i--) {
    const name = `art${i}` as PlaneName;
    const plane = (p.planes as unknown as Record<string, { blend?: string }>)[name] ?? {};
    if ((plane.blend || "normal") === "normal" && p.layers.some(l => l.plane === name && l.visible)) return name;
  }
  return "art0";
}

// layers copied in this design or another, pasted a little aside. Pictures and QML stay with the
// design they were added to, so those only paste where it has them
export function pasteLayers(p: Project, specs: unknown): { project: Project; ids: string[]; full?: boolean } {
  if (!Array.isArray(specs)) return { project: p, ids: [] };
  if (full(p.layers.length + specs.length - 1)) return { project: p, ids: [], full: true };
  let work = p;
  const fresh: string[] = [];
  const groups: Record<string, string> = {};
  const links: Record<string, string> = {};
  for (const spec of specs as Spec[]) {
    if (!plain(spec) || spec.kind === "image" && !work.assets?.[String(spec.src)] || spec.kind === "qml" && !work.qml?.[String(spec.src)]) continue;
    const x = Number(spec.x), y = Number(spec.y);
    const aside = work.layers.some(l => l.x === x && l.y === y) ? 0.03 : 0;
    if (spec.group && !groups[spec.group]) groups[spec.group] = Studio.newId(work.layers.map(l => l.group).concat(Object.values(groups)), "g");
    const made = makeLayer({ ...spec, x: x + aside, y: y + aside, group: spec.group ? groups[spec.group] : "" }, work);
    work = withLayers(work, [...work.layers, made]);
    links[String(spec.id)] = made.id;
    fresh.push(made.id);
  }
  if (!fresh.length) return { project: p, ids: [] };
  const layers = work.layers.map(l => fresh.includes(l.id) && l.parentPart ? { ...l, parentPart: links[l.parentPart] || "" } : l);
  return { project: withLayers(work, layers), ids: fresh };
}

export function group(p: Project, ids: readonly string[]): Project {
  if (ids.length < 2) return p;
  return updateMany(p, ids, { group: Studio.newId(p.layers.map(l => l.group), "g") });
}

// a group is dissolved whole, also its layers that were not picked
export function ungroup(p: Project, ids: readonly string[]): Project {
  const groups = new Set(p.layers.filter(l => ids.includes(l.id) && l.group).map(l => l.group));
  if (!groups.size) return p;
  return updateMany(p, p.layers.filter(l => groups.has(l.group)).map(l => l.id), { group: "" });
}

// palette, words, badge, sticker and scene merge field by field; effects is replaced whole
export function mergedCard(card: Card, patch: Partial<Record<keyof Card, unknown>>): Card {
  const next: Record<string, unknown> = { ...card };
  for (const [k, v] of Object.entries(patch)) {
    const was = (card as unknown as Record<string, unknown>)[k];
    next[k] = plain(v) && plain(was) ? { ...was, ...v } : v;
  }
  return next as unknown as Card;
}
/** Something on it moves by itself, so it is worth playing and worth a GIF. */
export const plays = (p: Project) => Studio.planes.some(name => Studio.planeAnimated(p, name)) || !!p.card.effects?.length
  || !!p.card.scene?.preset && p.card.scene.preset !== "print" || !!p.face; // a face of your own QML may move
/** Nothing on it yet: Design offers what to add before what to change. */
export const bare = (p: Project | null): boolean => !!p && !p.layers.length && !p.face && !p.card.scene?.preset;
export const setCard = (p: Project, patch: Partial<Record<keyof Card, unknown>>): Project => ({ ...p, card: mergedCard(p.card, patch) });

// depth and cloud answer the layers to add after the one to hide, picture entries and card
// fields (--patch); null when the design no longer has that layer or room for them
export function applyPatch(p: Project, res: unknown): Project | null {
  if (!plain(res)) return null;
  const fresh = Array.isArray(res.layers) ? res.layers as Spec[] : [];
  const layers = p.layers.slice();
  const hide = typeof res.hide === "string" ? res.hide : "";
  const at = hide ? layers.findIndex(l => l.id === hide) : layers.length - 1;
  if (hide && at < 0 || layers.length + fresh.length > CAP) return null;
  if (hide) layers[at] = { ...layers[at], visible: false };
  const work: Project = {
    ...p,
    card: mergedCard(p.card, plain(res.card) ? res.card : {}),
    assets: { ...p.assets, ...(plain(res.assets) ? res.assets as Project["assets"] : {}) },
  };
  fresh.forEach((spec, i) => layers.splice(at + 1 + i, 0, makeLayer(spec, withLayers(work, layers))));
  return withLayers(work, layers);
}

// a ready set of colours; layers, effects and the badge wearing the old ones follow it
export function setPalette(p: Project, palette: Palette): Project {
  const was = p.card.palette;
  const effects = (p.card.effects || []).map(e => e.color === was.accent ? { ...e, color: palette.accent } : e);
  const badge = p.card.badge.accent === was.accent ? { ...p.card.badge, accent: palette.accent } : p.card.badge;
  const layers = p.layers.map(l => {
    const role = (["ink", "accent", "plate", "rim"] as const).find(r => was[r] === l.color);
    return role ? { ...l, color: palette[role] } : l;
  });
  return { ...p, card: { ...p.card, palette, effects, badge }, layers };
}

export function setPlane(p: Project, name: PlaneName, patch: Record<string, unknown>): Project {
  if (!Studio.plane(name)) return p;
  return { ...p, planes: { ...p.planes, [name]: { ...(p.planes as unknown as Record<string, object>)[name], ...patch } } };
}

export function setLoop(p: Project, seconds: number): Project {
  const loop = Studio.snapLoop(seconds);
  return loop === p.loop ? p : { ...p, loop };
}

export function setName(p: Project, name: string): Project {
  const n = String(name || "").trim().slice(0, Studio.LIMITS.name);
  return !n || n === p.name ? p : { ...p, name: n };
}

export const setFace = (p: Project, face: string): Project => (p.face || "") === face ? p : { ...p, face };

// what `studio import --file-only` answered, described in the design
export function withPicture(p: Project, res: Picture): Project {
  return { ...p, assets: { ...p.assets, [res.asset]: { width: res.width, height: res.height, frames: res.frames, durations: res.durations || [] } } };
}

// an imported picture as a new layer: on the spot's plane (else the home plane), named after its
// file, covering the plane when asked (a picture that starts a design)
export function addPicture(p: Project, res: Picture, at: Spec = {}, name = "", cover = false): { project: Project; id: string } | null {
  if (full(p.layers.length)) return null;
  const work = withPicture(p, res);
  const plane = (at.plane as PlaneName) || homePlane(p);
  const layout = cover ? Studio.framePicture(plane, res, true) : {};
  const made = makeLayer({ plane, ...(name ? { name } : {}), ...at, ...layout, kind: "image", src: res.asset }, work);
  return { project: withLayers(work, [...work.layers, made]), id: made.id };
}

// what `studio paste` (no --add) answered: its layers as one group on `target`, its pictures
// described. An error names what went wrong in plain words; tooMany offers a picture instead
export type Pasted = { project: Project; ids: string[] } | { error: string; tooMany: boolean };
export function addPasted(p: Project, res: unknown, target: PlaneName): Pasted {
  if (!plain(res) || res.ok !== true || !Array.isArray(res.layers)) return { error: tr("That could not be brought in."), tooMany: false };
  if (p.layers.length + res.layers.length > CAP) {
    return { error: tr("This brings %1 layers and a design holds up to %2. Bring it in as one picture instead, or remove some layers first.", res.layers.length, CAP), tooMany: true };
  }
  const assets = { ...p.assets };
  for (const [name, info] of Object.entries(plain(res.assets) ? res.assets : {})) {
    if (!/^[0-9a-f]{16}\.(png|webp|svg)$/.test(name) || !plain(info) || !(Number(info.width) > 0) || !(Number(info.height) > 0)) continue;
    assets[name] = {
      width: Number(info.width), height: Number(info.height),
      frames: Number(info.frames) > 0 ? Number(info.frames) : 1,
      durations: Array.isArray(info.durations) ? info.durations as number[] : [0],
    };
  }
  let work: Project = { ...p, assets };
  const gid = res.layers.length > 1 ? Studio.newId(p.layers.map(l => l.group), "g") : "";
  const fresh: string[] = [];
  for (const layer of res.layers as unknown[]) {
    if (!plain(layer)) continue;
    const spec: Spec = { ...layer };
    if (spec.kind === "image" && !assets[String(spec.src)]) continue;
    spec.plane = Studio.plane(String(spec.plane)) ? spec.plane : target;
    spec.group = gid;
    const made = makeLayer(spec, work);
    work = withLayers(work, [...work.layers, made]);
    fresh.push(made.id);
  }
  if (!fresh.length) return { error: tr("Nothing in it could be drawn on the card."), tooMany: false };
  return { project: work, ids: fresh };
}

export const layerOf = (p: Project | null, id: string): Layer | null => p?.layers.find(l => l.id === id) ?? null;

// a typed colour as ColorField.qml reads it: three or six hex digits, the # optional; else null
export function parseHex(text: string): string | null {
  let v = String(text ?? "").trim().replace(/^#/, "");
  if (!/^[0-9a-f]+$/i.test(v)) return null;
  if (v.length === 3) v = [...v].map(d => d + d).join("");
  return v.length === 6 ? `#${v.toLowerCase()}` : null;
}

// MorphControls.qml's ready drawings in the 1000 unit square, each one contour as Go wants a
// textPath: curves for words to sit on, and closed or open shapes for a drawing to morph into
export type Shape = { label: () => string; path: string };
const WAVE = "M0 500C220 -850 780 1850 1000 500", ARCH = "M0 1000Q500 -1000 1000 1000";
export const LETTERING: Shape[] = [
  { label: () => tr("Arch"), path: ARCH },
  { label: () => tr("Bowl"), path: "M0 0Q500 2000 1000 0" },
  { label: () => tr("Wave"), path: WAVE },
  { label: () => tr("Ring"), path: "M500 1000A500 500 0 1 1 500 0A500 500 0 1 1 500 1000Z" },
];
export const CLOSED: Shape[] = [
  { label: () => tr("Circle"), path: "M500 0A500 500 0 1 1 500 1000A500 500 0 1 1 500 0Z" },
  { label: () => tr("Star"), path: "M500 0L610 368L1000 368L683 592L802 971L500 742L198 971L317 592L0 368L390 368Z" },
  { label: () => tr("Spark"), path: "M500 0Q552 448 1000 500Q552 552 500 1000Q448 552 0 500Q448 448 500 0Z" },
  { label: () => tr("Heart"), path: "M500 978C-480 286 265 -266 500 198C735 -266 1480 286 500 978Z" },
];
export const OPEN: Shape[] = [
  { label: () => tr("Wave"), path: WAVE },
  { label: () => tr("Bolt"), path: "M0 740L450 90L410 580L688 380L660 936L1000 100" },
  { label: () => tr("Arc"), path: ARCH },
  { label: () => tr("Line"), path: "M0 500L1000 500" },
];

// SVG morph on or off for a drawing: its morph motion, and a target other than itself
export function morphPatch(layer: Layer, on: boolean, shapes: readonly Shape[]): Spec {
  const motion = layer.motion.filter(m => m.preset !== "morph");
  if (on) motion.push({ preset: "morph", amount: 1, speed: 1, phase: 0 });
  return { motion, pathTo: layer.pathTo || shapes.find(s => s.path !== layer.path)!.path };
}

// a layer and the rest of its group, leaving out locked ones (Canvas.qml idsFor)
export function idsFor(p: Project, id: string): string[] {
  const layer = layerOf(p, id);
  if (!layer || !layer.group) return layer && !layer.locked ? [id] : [];
  return p.layers.filter(l => l.group === layer.group && !l.locked).map(l => l.id);
}
