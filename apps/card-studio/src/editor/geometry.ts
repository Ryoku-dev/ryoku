// The stage's maths, ported from ryoku/hub/quickshell/studio/editor/Canvas.qml (98-235, 431-487)
// and PlaneView.qml's hit() at 324f8fda8: where the card or the focused plane sits, plane points
// to stage pixels and back, the layers' poses, picking, the selection's marks and snapping.
import * as Arrange from "@hub/studio/editor/Arrange.js";
import * as Studio from "@hub/studio/editor/Studio.js";
import * as Card from "../render/card/geometry.ts";
import type { CardState } from "../render/core/types.ts";
import type { CardProfile } from "../shared/api/card.ts";
import type { Layer, PlaneName, Project } from "../shared/project.ts";
import { layerPose, type Pose } from "../shared/studio/pose.ts";

export interface Point { x: number; y: number }
export interface Rect { x: number; y: number; width: number; height: number }
export interface Stage {
  project: Project;
  seconds: number;
  focus: PlaneName | "";
  back: boolean;
  previewPin: boolean;
  profile: CardProfile | null;
  left: number; top: number; scale: number; // stage px of the card's (or focused plane's) top left, px per unit
}

// the card as the stage draws it, so picking and handles use the boxes it draws with
export const cardOf = (s: Pick<Stage, "project" | "back" | "previewPin" | "profile">): CardState => ({
  source: { kind: "design", projectId: "", project: s.project }, profile: s.profile, seconds: 0, playing: false, scene: null,
  tilt: { x: 0, y: 0 }, turn: s.back ? 1 : 0, entrance: 1, capturing: false, editingPin: true, previewPin: s.previewPin,
});
export const planeBox = (s: Stage, name: PlaneName): Rect => Card.planeBox(cardOf(s), name);
export function planeRect(s: Stage, name: PlaneName): Rect {
  const size = Studio.planeSize(name)!;
  return Card.planeRect(cardOf(s), name, size.width / size.height, s.project.planes?.[name]?.depth || 0);
}
/** A design's front as it rests, in card units. */
export const still = (project: Project): Stage =>
  ({ project, seconds: 0, focus: "", back: false, previewPin: false, profile: null, left: 0, top: 0, scale: 1 });
/** The part of a frame or art plane the card shows, in shares of the plane: a plane covers its box. */
export function shownPart(project: Project, name: PlaneName): Rect {
  const s = still(project), r = planeRect(s, name), box = planeBox(s, name);
  return { x: (box.x - r.x) / r.width, y: (box.y - r.y) / r.height, width: box.width / r.width, height: box.height / r.height };
}
const sticker = (p: Project) => !!p.card.sticker?.enabled;

/** Where the card (or the focused plane, in its own units) sits in a stage `width` x `height`. */
export function place(width: number, height: number, zoom: number, pan: Point, focus: PlaneName | "") {
  const unit = focus ? Studio.planeSize(focus)! : Studio.CARD;
  const scale = Math.max(1e-6, Math.min(width / unit.width, height / unit.height) * 0.94 * zoom);
  return { unit, scale, left: (width - unit.width * scale) / 2 + pan.x, top: (height - unit.height * scale) / 2 + pan.y };
}

// the topmost plane first, as the card stacks them
export const pickOrder = (p: Project): PlaneName[] => sticker(p)
  ? ["frame", "art3", "art2", "art1", "art0", "background"]
  : ["emblem", "art3", "art2", "art1", "art0", "frame", "background"];

// the emblem rides the seal, which only a badge holder's card wears, or the pin; focused, any
// plane is drawn alone (Canvas.qml planeOnView, with the card's own mount rule)
export function onView(s: Stage, name: PlaneName): boolean {
  if (s.focus) return true;
  if (s.back) return false;
  const card = cardOf(s);
  return name !== "emblem" || (sticker(s.project) ? !!Card.pinBox(card) : !!Card.pinBadge(card) && !s.project.face);
}

export function planeToView(s: Stage, name: PlaneName, x: number, y: number): Point {
  const size = Studio.planeSize(name)!;
  if (s.focus) return { x: s.left + x * s.scale, y: s.top + y * s.scale };
  const r = planeRect(s, name);
  return { x: s.left + (r.x + x / size.width * r.width) * s.scale, y: s.top + (r.y + y / size.height * r.height) * s.scale };
}
export function viewToPlane(s: Stage, name: PlaneName, vx: number, vy: number): Point {
  const size = Studio.planeSize(name)!;
  if (s.focus) return { x: (vx - s.left) / s.scale, y: (vy - s.top) / s.scale };
  const r = planeRect(s, name);
  return { x: ((vx - s.left) / s.scale - r.x) / r.width * size.width, y: ((vy - s.top) / s.scale - r.y) / r.height * size.height };
}
// stage px per plane px
export function planeScale(s: Stage, name: PlaneName): number {
  const a = planeToView(s, name, 0, 0), b = planeToView(s, name, 1, 0);
  return Math.max(1e-6, Math.hypot(b.x - a.x, b.y - a.y));
}
export const cardToView = (s: Stage, x: number, y: number): Point => ({ x: s.left + x * s.scale, y: s.top + y * s.scale });

// the plane's visible layers, which the poses of puppet parts read (planes.ts does the same)
function partsOf(p: Project, name: PlaneName): Record<string, Layer> {
  return Object.fromEntries(p.layers.filter(l => l.plane === name && l.visible).map(l => [l.id, l]));
}
export function poseOf(s: Stage, layer: Layer): Pose {
  const size = Studio.planeSize(layer.plane)!;
  return layerPose(layer, partsOf(s.project, layer.plane), size.width, size.height, s.seconds, Math.max(1, s.project.loop));
}
// a point of a layer's box (qx, qy from its centre) on the stage
export const poseToView = (s: Stage, name: PlaneName, p: Pose, qx: number, qy: number) =>
  planeToView(s, name, p.cx + p.a11 * qx + p.a12 * qy, p.cy + p.a21 * qx + p.a22 * qy);

/** A layer's corners on the stage (top left, top right, bottom right, bottom left), or null while it is not drawn there. */
export function cornersOf(s: Stage, id: string): Point[] | null {
  const layer = s.project.layers.find(l => l.id === id);
  if (!layer || !layer.visible || (s.focus && layer.plane !== s.focus) || !onView(s, layer.plane)) return null;
  const p = poseOf(s, layer);
  return [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([x, y]) => poseToView(s, layer.plane, p, x * p.w / 2, y * p.h / 2));
}

/** The topmost unlocked layer under a stage point, mirror copies included. */
export function hitAt(s: Stage, vx: number, vy: number): { id: string; mirrored: boolean } | null {
  for (const name of s.focus ? [s.focus] : pickOrder(s.project)) {
    if (!onView(s, name)) continue;
    if (!s.focus) {
      const box = planeBox(s, name), x = (vx - s.left) / s.scale, y = (vy - s.top) / s.scale;
      if (x < box.x || y < box.y || x > box.x + box.width || y > box.y + box.height) continue;
    }
    const size = Studio.planeSize(name)!, at = viewToPlane(s, name, vx, vy);
    const layers = s.project.layers.filter(l => l.plane === name && l.visible);
    for (let i = layers.length - 1; i >= 0; i--) {
      const layer = layers[i];
      if (layer.locked) continue;
      const p = poseOf(s, layer);
      for (const mirrored of layer.mirror ? [true, false] : [false]) {
        const dx = (mirrored ? size.width - at.x : at.x) - p.cx, dy = at.y - p.cy;
        const det = p.a11 * p.a22 - p.a12 * p.a21;
        if (Math.abs(det) < 1e-9) continue;
        const qx = (p.a22 * dx - p.a12 * dy) / det, qy = (-p.a21 * dx + p.a11 * dy) / det;
        if (Math.abs(qx) <= p.w / 2 && Math.abs(qy) <= p.h / 2) return { id: layer.id, mirrored };
      }
    }
  }
  return null;
}

/** The outlines of what is chosen, and the corners its handles sit on: the layer's own for one,
 *  the box round them all for several. */
export function marks(s: Stage, selection: readonly string[]) {
  const outlines: Point[][] = [], free: Point[][] = [];
  for (const id of selection) {
    const corners = cornersOf(s, id);
    if (!corners) continue;
    outlines.push(corners);
    if (!s.project.layers.find(l => l.id === id)!.locked) free.push(corners);
  }
  let held: Point[] = [];
  if (free.length === 1 && selection.length === 1) held = free[0];
  else if (free.length > 1) {
    const b = Arrange.bounds(free.map(c => Arrange.ofPoints(c)));
    held = [{ x: b.x, y: b.y }, { x: b.x + b.width, y: b.y }, { x: b.x + b.width, y: b.y + b.height }, { x: b.x, y: b.y + b.height }];
  }
  return { outlines, held, several: free.length > 1 };
}

/** What a marquee touches, whole groups included, added to what was chosen before. */
export function pickInside(s: Stage, box: Rect, before: readonly string[], groupOf: (id: string) => string[]): string[] {
  const ids = [...before];
  for (const l of s.project.layers) {
    const corners = !l.locked && !ids.includes(l.id) ? cornersOf(s, l.id) : null;
    if (!corners) continue;
    const r = Arrange.ofPoints(corners);
    // a layer bigger than the box on every side is the ground it is drawn over
    const under = r.x < box.x && r.y < box.y && r.x + r.width > box.x + box.width && r.y + r.height > box.y + box.height;
    if (!under && Arrange.overlaps(r, box)) for (const id of groupOf(l.id)) if (!ids.includes(id)) ids.push(id);
  }
  return ids;
}

export interface Guide { vertical: boolean; at: number; from: number; to: number }
/** Snaps the grabbed layer's centre to the plane's centre and other layers' centres, and its
 *  bounds to the plane's edges, within 6 stage px: the extra shift and the guides caught. */
export function snapLead(s: Stage, lead: { x: number; y: number; plane: PlaneName }, pose: Pose, moving: ReadonlySet<string>, dx: number, dy: number) {
  const size = Studio.planeSize(lead.plane)!;
  const cx = lead.x * size.width + dx, cy = lead.y * size.height + dy;
  const hw = (Math.abs(pose.a11) * pose.w + Math.abs(pose.a12) * pose.h) / 2;
  const hh = (Math.abs(pose.a21) * pose.w + Math.abs(pose.a22) * pose.h) / 2;
  const tolerance = 6 / planeScale(s, lead.plane);
  const xs = [{ at: size.width / 2, by: 0 }, { at: 0, by: -hw }, { at: size.width, by: hw }];
  const ys = [{ at: size.height / 2, by: 0 }, { at: 0, by: -hh }, { at: size.height, by: hh }];
  for (const l of s.project.layers) if (l.plane === lead.plane && l.visible && !moving.has(l.id)) {
    xs.push({ at: l.x * size.width, by: 0 });
    ys.push({ at: l.y * size.height, by: 0 });
  }
  const sx = Arrange.nearest(cx, xs, tolerance), sy = Arrange.nearest(cy, ys, tolerance);
  const lines: Guide[] = [];
  if (sx) {
    const a = planeToView(s, lead.plane, sx.at, 0), b = planeToView(s, lead.plane, sx.at, size.height);
    lines.push({ vertical: true, at: a.x, from: a.y, to: b.y });
  }
  if (sy) {
    const a = planeToView(s, lead.plane, 0, sy.at), b = planeToView(s, lead.plane, size.width, sy.at);
    lines.push({ vertical: false, at: a.y, from: a.x, to: b.x });
  }
  return { dx: sx ? sx.d : 0, dy: sy ? sy.d : 0, lines };
}
