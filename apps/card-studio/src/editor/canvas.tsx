// The stage: the card as CardCanvas draws it, and over it the editing marks and gestures, ported
// from ryoku/hub/quickshell/studio/editor/Canvas.qml, TransformHandles.qml, Sketch.qml and
// WordsEditor.qml at 324f8fda8. The pointer works in stage px; geometry.ts maps them to planes.
import * as PinLayout from "@hub/components/about/PinLayout.js";
import * as Arrange from "@hub/studio/editor/Arrange.js";
import * as Pen from "@hub/studio/editor/Pen.js";
import * as Studio from "@hub/studio/editor/Studio.js";
import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type CSSProperties, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { pinBox } from "../render/card/geometry.ts";
import { worldShown } from "../render/card/index.ts";
import { CardCanvas } from "../render/core/canvas.tsx";
import type { CardVideo } from "../render/core/types.ts";
import { tr } from "../shared/i18n.ts";
import type { Layer, Palette, PlaneName, Project } from "../shared/project.ts";
import type { Pose } from "../shared/studio/pose.ts";
import { useLook } from "../shell/look.ts";
import { useAnswering } from "../assistant/index.tsx";
import { store, useStore } from "../store/index.ts";
import * as act from "./actions.ts";
import { useFaceRender } from "../shared/face.ts";
import * as edits from "./edits.ts";
import * as geo from "./geometry.ts";
import { pieceOf } from "./library.ts";
import { useProfile } from "./profile.ts";
import { session, STAGE_KEYS, update, useSession, useSessionRest, type Tool } from "./session.ts";

type Point = geo.Point;
type Start = { x: number; y: number; plane: PlaneName };
type Gesture =
  | { kind: "pan"; start: Point; pan: Point }
  | { kind: "sticker"; offset: Point; width: number; height: number; key: string }
  | { kind: "pin"; offset: Point; width: number; height: number; key: string }
  | { kind: "marquee"; start: Point; at: Point; before: string[]; moved: boolean }
  | { kind: "move"; start: Point; grabbed: string; mirrored: boolean; copying: boolean; moved: boolean; reselect: string[] | null; starts: Map<string, Start>; pose: Pose | null }
  | { kind: "make"; tool: Tool; plane: PlaneName; start: Point; at: Point; points: Point[] }
  | ({ kind: "turn" } & Handle) | ({ kind: "size" } & Handle);
type Handle = { sx: number; sy: number; start: Point; layers: Layer[]; pose: Pose | null; centre: Point; box: geo.Rect | null; centres: Point[] };

// a library piece dragged from Add: {kind, src, name, motion}
export const PIECE = "application/x-ryoku-piece";
const MAKING: Tool[] = ["shape", "line", "draw", "pen", "text"];
const PLATES = 48;
const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v));
const editable = (target: EventTarget | null) => target instanceof HTMLElement && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName));

const moment = () => session().seconds;

// the stage as last drawn, for the inspector's line-up buttons (they work in stage px, as QML)
let last: geo.Stage | null = null;
export const lastStage = () => last;

// the system sticker on the side the card shows (TradingCard)
function stickerBox(p: Project, back: boolean): geo.Rect | null {
  const s = p.card.sticker;
  return s?.enabled && !s.hidden && !!s.back === back ? PinLayout.posterCode(s, Studio.CARD.width, Studio.CARD.height) : null;
}
const inside = (r: geo.Rect | null, x: number, y: number) => !!r && x >= r.x && y >= r.y && x <= r.x + r.width && y <= r.y + r.height;

// a design with a video shows its poster frame as the art (G27), one URL per saved video
function useCover(): CardVideo | null {
  const video = useStore(s => s.video);
  const [cover, setCover] = useState<CardVideo | null>(null);
  useEffect(() => {
    setCover(video?.cover ? { cover: video.cover, width: video.width, height: video.height } : null);
  }, [video?.revision]); // the URL names the revision, so its picture never changes
  return cover;
}

/** The field over words being edited, close to how they are drawn, so typing looks like the card. */
function wordsStyle(layer: Layer, { x, y, width, height }: { x: number; y: number; width: number; height: number }, palette: Palette): CSSProperties {
  const rows = layer.text.split("\n"), longest = Math.max(1, ...rows.map(row => row.length));
  return {
    left: x, top: y, width: Math.max(80, width), height: Math.max(32, height), background: palette.plate, color: layer.color || palette.ink,
    fontSize: Math.max(13, Math.min(height / rows.length * .72, width / longest * 1.45)), lineHeight: 1.15, fontWeight: layer.weight || 700, textAlign: (layer.align || "center") as CSSProperties["textAlign"],
  };
}

const EmptyHint = () => useAnswering(store) ? tr("Ryoni is drawing your card. This can take a minute.")
  : tr("Drop a picture here, choose a shape or write something");

export function EditorCanvas({ onDrop, onMenu }: { onDrop(files: File[], at: edits.Spec): void; onMenu(at: Point): void }) {
  const saved = useStore(s => s.project);
  const base = useStore(s => s.preview ?? s.project);
  // a drag moves layers here, ahead of the store: only this stage and the card follow it
  const shown = useSyncExternalStore(store.subscribeLive, () => store.live) ?? base;
  const id = useStore(s => s.id);
  const selection = useStore(s => s.selection);
  const readOnly = useStore(s => !!s.readOnly);
  const video = useStore(s => !!s.video);
  const cover = useCover();
  const saveRevision = useStore(s => s.md5);
  const face = useFaceRender(id ?? "", !!saved?.face, saveRevision);
  const profile = useProfile();
  const { tool, shape, playing, replays, zoom, pan, focus, back, previewPin, previewing } = useSessionRest();
  // the clock moves every frame while it plays: this stage follows it only when marks sit on a moving layer,
  // and the card reads it itself (at), so a playing card with nothing chosen renders no React at all
  const seconds = useSession(s => s.playing && !selection.length ? 0 : s.seconds);
  const reduceMotion = !!useLook()?.reduceMotion;
  const frame = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const gesture = useRef<Gesture | null>(null);
  const [, redraw] = useState(0);
  const [guides, setGuides] = useState<geo.Guide[]>([]);
  const [readout, setReadout] = useState("");
  const [hovered, setHovered] = useState("");
  const [pointer, setPointer] = useState<Point>({ x: 0, y: 0 });
  const [penPoints, setPenPoints] = useState<{ plane: PlaneName; points: Point[] }>({ plane: "art0", points: [] });
  const [words, setWords] = useState("");
  const [dropping, setDropping] = useState(false);
  const space = useRef({ held: false, panned: false });

  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setSize({ width: entry.contentRect.width, height: entry.contentRect.height }));
    observer.observe(frame.current!);
    return () => observer.disconnect();
  }, []);

  // the timeline's clock; nothing moves under reduced motion or at rest
  const loop = Math.max(1, shown?.loop ?? 2.4);
  useEffect(() => {
    if (!playing || reduceMotion) return;
    let then = performance.now(), handle = 0;
    const step = (now: number) => {
      update({ seconds: (session().seconds + Math.min(0.1, (now - then) / 1000)) % loop });
      then = now;
      handle = requestAnimationFrame(step);
    };
    handle = requestAnimationFrame(step);
    return () => cancelAnimationFrame(handle);
  }, [playing, reduceMotion, loop]);

  const editing = !previewing && !video;
  // a pointerup is ignored once the stage stops editing or goes away: end the gesture here, or
  // flush, undo and autosave wait on a drag nobody can finish
  useEffect(() => {
    if (!editing && gesture.current) { gesture.current = null; store.commit(); }
  }, [editing]);
  useEffect(() => () => { gesture.current = null; store.commit(); }, []);
  const room = size.height - (editing ? PLATES : 0); // the tools stand under the card, not on it
  const at = geo.place(size.width, room, editing ? zoom : 1, editing ? pan : { x: 0, y: 0 }, editing ? focus : "");
  const stage: geo.Stage | null = shown ? { project: shown, get seconds() { return session().seconds; }, focus: editing ? focus : "", back, previewPin, profile, left: at.left, top: at.top, scale: at.scale } : null;
  last = stage;
  const playingScene = !!shown && !focus && playing && !back && worldShown(shown);
  // edits go to what is saved; a proposal on show is dropped by the first one (store.begin)
  const live = (): geo.Stage | null => saved && stage ? { ...stage, project: store.project! } : null;

  // ---- the plane something new lands on (Canvas.qml planeFor, spotFor)
  function planeFor(s: geo.Stage, point: Point | null): PlaneName {
    if (!point) return act.planeFor(s.project);
    return act.planeFor(s.project, inside(geo.planeBox(s, "art0"), (point.x - s.left) / s.scale, (point.y - s.top) / s.scale));
  }
  function spotFor(point: Point | null): edits.Spec {
    const s = live();
    if (!s) return {};
    const plane = planeFor(s, point);
    if (!point) return { plane };
    const size = Studio.planeSize(plane)!, p = geo.viewToPlane(s, plane, point.x, point.y);
    return { plane, x: p.x / size.width, y: p.y / size.height };
  }

  function holdStarts(g: Extract<Gesture, { kind: "move" }>) {
    const s = live()!;
    g.starts = new Map();
    for (const id of store.selection) {
      const l = edits.layerOf(s.project, id);
      if (l && !l.locked) g.starts.set(id, { x: l.x, y: l.y, plane: l.plane });
    }
    const lead = edits.layerOf(s.project, g.grabbed);
    g.pose = lead && g.starts.has(lead.id) ? geo.poseOf(s, lead) : null;
  }

  // ---- the pointer
  const pointOf = (event: { clientX: number; clientY: number }): Point => {
    const r = frame.current!.getBoundingClientRect();
    return { x: event.clientX - r.left, y: event.clientY - r.top };
  };

  function press(event: ReactPointerEvent): boolean {
    const point = pointOf(event), s = live();
    frame.current!.focus({ preventScroll: true });
    setHovered("");
    if (event.button === 1 || tool === "hand" || space.current.held) {
      space.current.panned = true;
      gesture.current = { kind: "pan", start: point, pan: session().pan };
      return true;
    }
    if (!s || readOnly) return true;
    setWords("");
    const p = s.project, cx = (point.x - s.left) / s.scale, cy = (point.y - s.top) / s.scale;
    if (!focus && tool === "select" && event.button === 0) {
      for (const [kind, box] of [["pin", pinBox(geo.cardOf(s))], ["sticker", stickerBox(p, back)]] as const) {
        if (!inside(box, cx, cy)) continue;
        store.select([]);
        store.begin(act.keyFor(kind));
        gesture.current = { kind, offset: { x: cx - box!.x, y: cy - box!.y }, width: box!.width, height: box!.height, key: kind };
        return true;
      }
      // other presses go to the world while it plays
      if (playingScene) return false;
    }
    if (!focus && back) return true;
    const hit = geo.hitAt(s, point.x, point.y);
    if (event.button === 2) {
      if (hit && !store.selection.includes(hit.id)) store.select(edits.idsFor(p, hit.id));
      else if (!hit) store.select([]);
      return true;
    }
    if (event.button !== 0) return true;
    if (MAKING.includes(tool)) {
      startMaking(point);
      return true;
    }
    if (!hit) {
      if (!event.shiftKey) store.select([]);
      gesture.current = { kind: "marquee", start: point, at: point, before: event.shiftKey ? [...store.selection] : [], moved: false };
      return true;
    }
    const ids = edits.idsFor(p, hit.id);
    let chosen = [...store.selection];
    const already = ids.every(id => chosen.includes(id)) || chosen.includes(hit.id);
    if (event.shiftKey) {
      store.select(already ? chosen.filter(id => !ids.includes(id)) : [...chosen, ...ids.filter(id => !chosen.includes(id))]);
      return true;
    }
    if (!already) {
      store.select(ids);
      chosen = ids;
    }
    update({ playing: false });
    const g: Gesture = {
      kind: "move", start: point, grabbed: hit.id, mirrored: hit.mirrored, copying: event.altKey, moved: false,
      reselect: already && chosen.length > ids.length ? ids : null, starts: new Map(), pose: null,
    };
    holdStarts(g);
    gesture.current = g;
    return true;
  }

  function drag(event: ReactPointerEvent) {
    const g = gesture.current, point = pointOf(event), s = live();
    if (tool === "pen" || g?.kind === "turn" || g?.kind === "size") setPointer(point);
    if (!g) {
      if (!(tool === "pen" && penPoints.points.length) && s) setHovered(tool === "select" && !space.current.held && !playingScene ? geo.hitAt(s, point.x, point.y)?.id ?? "" : "");
      return;
    }
    if (g.kind === "pan") {
      update({ pan: { x: g.pan.x + point.x - g.start.x, y: g.pan.y + point.y - g.start.y } });
      return;
    }
    if (!s) return;
    if (g.kind === "sticker" || g.kind === "pin") {
      const cx = (point.x - s.left) / s.scale, cy = (point.y - s.top) / s.scale;
      const x = clamp((cx - g.offset.x) / (Studio.CARD.width - g.width), 0, 1), y = clamp((cy - g.offset.y) / (Studio.CARD.height - g.height), 0, 1);
      store.drag(g.key, p => edits.setCard(p, { sticker: g.kind === "pin" ? { pinX: x, pinY: y, pinMoved: true } : { x, y } }));
      return;
    }
    if (g.kind === "make") return keepMaking(g, point, event.shiftKey);
    if (g.kind === "turn" || g.kind === "size") return dragHandle(g, point, event.shiftKey, event.altKey);
    if (!g.moved && Math.hypot(point.x - g.start.x, point.y - g.start.y) < 3) return;
    if (g.kind === "marquee") {
      g.at = point;
      g.moved = true;
      const ids = geo.pickInside(s, Arrange.ofPoints([g.start, point]), g.before, id => edits.idsFor(s.project, id));
      if (ids.join() !== store.selection.join()) store.select(ids);
      redraw(n => n + 1);
      return;
    }
    if (!g.pose) return;
    if (!g.moved) {
      store.begin("move");
      if (g.copying) {
        // the copies are dragged away and the originals stay
        const index = store.selection.indexOf(g.grabbed);
        const fresh = act.duplicate(store.selection, 0);
        if (!fresh.length) return;
        g.grabbed = fresh[Math.max(0, index)] ?? fresh[0];
        g.reselect = null;
        holdStarts(g);
      }
    }
    g.moved = true;
    const lead = g.starts.get(g.grabbed)!;
    const a = geo.viewToPlane(s, lead.plane, g.start.x, g.start.y), b = geo.viewToPlane(s, lead.plane, point.x, point.y);
    let dx = (b.x - a.x) * (g.mirrored ? -1 : 1), dy = b.y - a.y;
    if (event.shiftKey) {
      if (Math.abs(dx) > Math.abs(dy)) dy = 0;
      else dx = 0;
    }
    const snap = event.ctrlKey ? { dx: 0, dy: 0, lines: [] } : geo.snapLead(s, lead, g.pose, new Set(g.starts.keys()), dx, dy);
    dx += snap.dx;
    dy += snap.dy;
    setGuides(now => now.length || snap.lines.length ? snap.lines : now);
    const leadScale = geo.planeScale(s, lead.plane);
    store.drag("move", p => ({
      ...p, layers: p.layers.map(l => {
        const start = g.starts.get(l.id);
        if (!start) return l;
        const size = Studio.planeSize(start.plane)!, ratio = leadScale / geo.planeScale(s, start.plane);
        return { ...l, x: start.x + dx * ratio / size.width, y: start.y + dy * ratio / size.height };
      }),
    }));
  }

  function release(event: ReactPointerEvent | null) {
    const g = gesture.current;
    gesture.current = null;
    setGuides([]);
    setReadout("");
    if (!g) return;
    if (g.kind === "move" && !g.moved && g.reselect) store.select(g.reselect);
    else if (g.kind === "make") finishMaking(g, !!event?.shiftKey);
    if (g.kind !== "pan" && g.kind !== "marquee" && g.kind !== "make") store.commit();
    redraw(n => n + 1);
  }

  // ---- the handles: a side or corner as (sx, sy), or the knob above that turns
  function grabHandle(event: ReactPointerEvent, sx: number, sy: number) {
    const s = live();
    if (!s || event.button !== 0) return;
    event.stopPropagation();
    (event.target as Element).setPointerCapture(event.pointerId);
    const layers = store.selection.map(id => edits.layerOf(s.project, id)).filter((l): l is Layer => !!l && !l.locked && !!geo.cornersOf(s, l.id));
    if (!layers.length) return;
    update({ playing: false });
    store.begin("handle");
    const start = pointOf(event);
    if (layers.length === 1) {
      const pose = geo.poseOf(s, layers[0]);
      gesture.current = { kind: sx || sy ? "size" : "turn", sx, sy, start, layers, pose, centre: geo.poseToView(s, layers[0].plane, pose, 0, 0), box: null, centres: [] };
    } else {
      const rects = layers.map(l => Arrange.ofPoints(geo.cornersOf(s, l.id)!));
      const box = Arrange.bounds(rects);
      gesture.current = {
        kind: sx || sy ? "size" : "turn", sx, sy, start, layers, pose: null, box,
        centre: { x: box.x + box.width / 2, y: box.y + box.height / 2 }, centres: rects.map(b => ({ x: b.x + b.width / 2, y: b.y + b.height / 2 })),
      };
    }
  }

  function dragHandle(g: Extract<Gesture, { kind: "turn" | "size" }>, point: Point, shift: boolean, alt: boolean) {
    const s = live()!;
    const patches = new Map<string, edits.Spec>();
    if (g.kind === "turn") {
      let turn = (Math.atan2(point.y - g.centre.y, point.x - g.centre.x) - Math.atan2(g.start.y - g.centre.y, g.start.x - g.centre.x)) * 180 / Math.PI;
      const only = g.layers.length === 1 ? g.layers[0] : null;
      if (shift) turn = Math.round(((only?.rotation ?? 0) + turn) / 15) * 15 - (only?.rotation ?? 0);
      const c = Math.cos(turn * Math.PI / 180), n = Math.sin(turn * Math.PI / 180);
      g.layers.forEach((l, i) => {
        const patch: edits.Spec = { rotation: ((l.rotation + turn + 180) % 360 + 360) % 360 - 180 };
        if (!only) {
          const ox = g.centres[i].x - g.centre.x, oy = g.centres[i].y - g.centre.y;
          const size = Studio.planeSize(l.plane)!, scale = geo.planeScale(s, l.plane);
          patch.x = l.x + (ox * c - oy * n - ox) / scale / size.width;
          patch.y = l.y + (ox * n + oy * c - oy) / scale / size.height;
        }
        patches.set(l.id, patch);
      });
      setReadout(`${Math.round(only ? ((only.rotation + turn + 180) % 360 + 360) % 360 - 180 : turn)}°`);
    } else if (g.layers.length === 1 && g.pose) {
      const layer = g.layers[0], plane = Studio.planeSize(layer.plane)!;
      // a corner keeps the proportions, as a picture wants; Shift lets them go
      const n = Arrange.resize(g.pose, g.sx, g.sy, geo.viewToPlane(s, layer.plane, point.x, point.y), !shift, alt);
      if (!n) return;
      patches.set(layer.id, { w: layer.w * n.w / g.pose.w, h: layer.h * n.h / g.pose.h, x: layer.x + n.dx / plane.width, y: layer.y + n.dy / plane.height });
      setReadout(`${Math.round(n.w)} × ${Math.round(n.h)}`);
    } else if (g.box) {
      // several scale together, about the corner across (Alt: about the centre)
      const b = g.box;
      const ax = alt ? g.centre.x : g.sx > 0 ? b.x : b.x + b.width, ay = alt ? g.centre.y : g.sy > 0 ? b.y : b.y + b.height;
      const fx = g.sx > 0 ? b.x + b.width : b.x, fy = g.sy > 0 ? b.y + b.height : b.y;
      const k = Math.max(0.02, (point.x - ax) / (fx - ax || 1), (point.y - ay) / (fy - ay || 1));
      g.layers.forEach((l, i) => {
        const size = Studio.planeSize(l.plane)!, scale = geo.planeScale(s, l.plane);
        patches.set(l.id, { w: l.w * k, h: l.h * k, x: l.x + (g.centres[i].x - ax) * (k - 1) / scale / size.width, y: l.y + (g.centres[i].y - ay) * (k - 1) / scale / size.height });
      });
      setReadout(`${Math.round(k * 100)}%`);
    }
    store.drag("handle", p => ({ ...p, layers: p.layers.map(l => patches.has(l.id) ? edits.patched(p, l, patches.get(l.id)!) : l) }));
  }

  // ---- tools that make a layer
  function startMaking(point: Point) {
    const s = live()!;
    if (tool === "pen") {
      const plane = penPoints.points.length ? penPoints.plane : planeFor(s, point);
      const first = penPoints.points[0];
      if (penPoints.points.length > 2 && Math.hypot(first.x - point.x, first.y - point.y) < 10) return finishPen(true);
      setPenPoints({ plane, points: [...penPoints.points, point] });
      return;
    }
    gesture.current = { kind: "make", tool, plane: planeFor(s, point), start: point, at: point, points: [point] };
  }
  function keepMaking(g: Extract<Gesture, { kind: "make" }>, point: Point, shift: boolean) {
    let to = point;
    if (shift && g.tool === "shape") {
      const side = Math.max(Math.abs(point.x - g.start.x), Math.abs(point.y - g.start.y));
      to = { x: g.start.x + side * Math.sign(point.x - g.start.x || 1), y: g.start.y + side * Math.sign(point.y - g.start.y || 1) };
    } else if (shift && g.tool === "line") {
      const length = Math.hypot(point.x - g.start.x, point.y - g.start.y);
      const angle = Math.round(Math.atan2(point.y - g.start.y, point.x - g.start.x) / (Math.PI / 12)) * Math.PI / 12;
      to = { x: g.start.x + length * Math.cos(angle), y: g.start.y + length * Math.sin(angle) };
    }
    g.at = to;
    g.points = g.tool === "draw" ? [...g.points, point] : [g.start, to];
    redraw(n => n + 1);
  }
  function keepDrawing(points: Point[], plane: PlaneName, closed: boolean, smooth: boolean): string | null {
    const s = live()!;
    let on = points.map(p => geo.viewToPlane(s, plane, p.x, p.y));
    if (smooth) on = Pen.simplify(on, 2.5 / geo.planeScale(s, plane));
    const spec = Pen.layerFrom(on, Studio.planeSize(plane)!, closed, smooth);
    return act.add({ ...spec, kind: "path", plane, stroke: closed ? 0 : 8, color: s.project.card.palette.accent });
  }
  function finishMaking(g: Extract<Gesture, { kind: "make" }>, shift: boolean) {
    const s = live()!;
    const size = Studio.planeSize(g.plane)!;
    const a = geo.viewToPlane(s, g.plane, g.start.x, g.start.y), b = geo.viewToPlane(s, g.plane, g.at.x, g.at.y);
    const out = Math.hypot(g.at.x - g.start.x, g.at.y - g.start.y) > 4;
    let made: string | null = null;
    if (g.tool === "text") {
      made = act.add({ kind: "text", plane: g.plane, text: tr("Your words"), x: a.x / size.width, y: a.y / size.height });
    } else if (g.tool === "shape") {
      const spec: edits.Spec = { kind: "shape", src: shape, plane: g.plane, color: s.project.card.palette.accent, x: a.x / size.width, y: a.y / size.height };
      if (out) Object.assign(spec, { x: (a.x + b.x) / 2 / size.width, y: (a.y + b.y) / 2 / size.height, w: Math.abs(b.x - a.x) / size.width, h: Math.abs(b.y - a.y) / size.height });
      const piece = pieceOf(shape);
      if (piece) spec.name = piece.name;
      made = act.add(spec);
    } else if (out) {
      made = keepDrawing(g.points, g.plane, false, g.tool === "draw");
    }
    if (made && !(shift && g.tool !== "line")) update({ tool: "select" });
    if (made && g.tool === "text") setWords(made);
  }
  // a text layer left with nothing to say cannot be found again, so it goes (WordsEditor.qml finish)
  function endWords() {
    const layer = edits.layerOf(store.project, words);
    setWords("");
    if (layer && !layer.text.trim()) act.remove([layer.id]);
  }
  function finishPen(closed: boolean) {
    const { points, plane } = penPoints;
    setPenPoints({ plane, points: [] });
    if (points.length < 2) return;
    keepDrawing(points, plane, closed, false);
    update({ tool: "select" });
  }

  // ---- keys (Canvas.qml Keys.onPressed); Undo, Redo and the clipboard are the workspace's
  function nudge(dx: number, dy: number) {
    const ids = store.selection.filter(id => !edits.layerOf(store.project, id)?.locked);
    if (!ids.length) return;
    store.change(`nudge:${ids.join(",")}`, p => ({
      ...p, layers: p.layers.map(l => {
        if (!ids.includes(l.id)) return l;
        const size = Studio.planeSize(l.plane)!;
        return { ...l, x: l.x + dx / size.width, y: l.y + dy / size.height };
      }),
    }));
  }
  function zoomAt(factor: number, point: Point) {
    const now = session(), next = clamp(now.zoom * factor, 0.25, 12), k = next / now.zoom;
    const cx = size.width / 2 + now.pan.x, cy = room / 2 + now.pan.y;
    update({ zoom: next, pan: { x: now.pan.x + (cx - point.x) * (k - 1), y: now.pan.y + (cy - point.y) * (k - 1) } });
  }
  function keyDown(event: KeyboardEvent) {
    if (editable(event.target) || previewing || video) return;
    const ctrl = event.ctrlKey || event.metaKey, step = event.shiftKey ? 10 : 1, key = event.key;
    const one = store.selection.length === 1 ? edits.layerOf(store.project, store.selection[0]) : null;
    if (key === " ") {
      if (!event.repeat) space.current = { held: true, panned: false };
    } else if (!store.project || readOnly) return;
    else if (key === "ArrowLeft") nudge(-step, 0);
    else if (key === "ArrowRight") nudge(step, 0);
    else if (key === "ArrowUp") nudge(0, -step);
    else if (key === "ArrowDown") nudge(0, step);
    else if (key === "Delete" || key === "Backspace") {
      if (penPoints.points.length) setPenPoints({ ...penPoints, points: penPoints.points.slice(0, -1) });
      else act.remove();
    } else if (key === "Escape") {
      if (penPoints.points.length) setPenPoints({ ...penPoints, points: [] });
      else if (tool !== "select") update({ tool: "select" });
      else store.select([]);
    } else if (key === "Enter") {
      if (penPoints.points.length) finishPen(false);
      else if (one?.kind === "text") setWords(one.id);
      else return;
    } else if (ctrl && key.toLowerCase() === "d") act.duplicate();
    else if (ctrl && key.toLowerCase() === "a") act.chooseAll();
    else if (ctrl && key.toLowerCase() === "g") event.shiftKey ? act.ungroup() : act.group();
    else if (key === "]" || key === "}") act.order(ctrl || event.shiftKey ? "front" : "forward");
    else if (key === "[" || key === "{") act.order(ctrl || event.shiftKey ? "back" : "backward");
    else if (ctrl && key === "0") update({ zoom: 1, pan: { x: 0, y: 0 } });
    else if (ctrl && (key === "=" || key === "+")) zoomAt(1.25, { x: size.width / 2, y: room / 2 });
    else if (ctrl && key === "-") zoomAt(0.8, { x: size.width / 2, y: room / 2 });
    else if (!ctrl && !event.altKey && STAGE_KEYS[key.toLowerCase()]) {
      const t = STAGE_KEYS[key.toLowerCase()];
      if (t === "picture") void act.choosePicture();
      else update(t.shape ? { tool: t.tool, shape: t.shape } : { tool: t.tool });
    } else return;
    event.preventDefault();
  }
  function keyUp(event: KeyboardEvent) {
    if (event.key !== " " || !space.current.held) return;
    // held it pans, tapped it plays
    const panned = space.current.panned;
    space.current = { held: false, panned: false };
    if (!panned) update({ playing: !session().playing });
    event.preventDefault();
  }
  useEffect(() => { if (tool !== "pen" && penPoints.points.length) finishPen(false); }, [tool]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => { if (words && !selection.includes(words)) setWords(""); }, [selection, words]);

  // the wheel zooms with Ctrl, pans sideways with Shift and pans otherwise; a playing scene
  // takes the plain wheel. Native and not passive, so the page never zooms instead
  const wheelState = useRef({ playingScene, editing, zoomAt });
  wheelState.current = { playingScene, editing, zoomAt };
  useEffect(() => {
    const el = frame.current!;
    const wheel = (event: WheelEvent) => {
      const w = wheelState.current;
      if (!w.editing || (w.playingScene && !event.ctrlKey && !event.shiftKey)) return;
      event.preventDefault();
      event.stopPropagation();
      const r = el.getBoundingClientRect(), now = session().pan;
      if (event.ctrlKey) w.zoomAt(Math.pow(1.1, -event.deltaY / 100), { x: event.clientX - r.left, y: event.clientY - r.top });
      else if (event.shiftKey) update({ pan: { x: now.x - event.deltaY / 2, y: now.y } });
      else update({ pan: { x: now.x - event.deltaX / 2, y: now.y - event.deltaY / 2 } });
    };
    el.addEventListener("wheel", wheel, { passive: false, capture: true });
    return () => el.removeEventListener("wheel", wheel, { capture: true });
  }, []);

  // ---- what is drawn over the card
  const m = stage && editing && !back && !playingScene && tool === "select" && !words ? geo.marks(stage, selection) : null;
  const hover = stage && editing && hovered && !selection.includes(hovered) ? geo.cornersOf(stage, hovered) : null;
  const g = gesture.current;
  const poly = (points: Point[]) => points.map(p => `${p.x},${p.y}`).join(" ");
  const middle = (a: Point, b: Point) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
  const handles = m && m.held.length === 4 ? m.held : null;
  const roomy = !!handles && Math.hypot(handles[0].x - handles[1].x, handles[0].y - handles[1].y) > 44 && Math.hypot(handles[1].x - handles[2].x, handles[1].y - handles[2].y) > 44;
  let knob: Point | null = null;
  if (handles) {
    const top = middle(handles[0], handles[1]), low = middle(handles[2], handles[3]), reach = Math.hypot(top.x - low.x, top.y - low.y);
    knob = reach < 1 ? { x: top.x, y: top.y - 24 } : { x: top.x + (top.x - low.x) / reach * 26, y: top.y + (top.y - low.y) / reach * 26 };
  }
  // the arrow that points the way a side moves, turned as the layer is
  const cursorFor = (from: Point, to: Point) => {
    const a = ((Math.atan2(to.y - from.y, to.x - from.x) * 180 / Math.PI) % 180 + 180) % 180;
    return a < 22.5 || a >= 157.5 ? "ew-resize" : a < 67.5 ? "nwse-resize" : a < 112.5 ? "ns-resize" : "nesw-resize";
  };
  const wordsLayer = words && stage ? edits.layerOf(shown, words) : null;
  const wordsBox = wordsLayer && stage ? geo.cornersOf(stage, wordsLayer.id) : null;
  const cursor = g?.kind === "pan" ? "grabbing" : tool === "hand" || space.current.held ? "grab" : tool === "text" ? "text"
    : MAKING.includes(tool) ? "crosshair" : g && g.kind !== "marquee" ? "move" : undefined;

  // a new element only when what the card shows changes, so a hover never draws the card again.
  // Preview draws on a card of its own, so turning the world there is dropped on leaving (G2)
  const focusShown = editing && focus ? focus : null;
  const card = useMemo(() => base && id && <CardCanvas key={editing ? "edit" : "preview"} className="stage-card" source={{ kind: "design", projectId: id, get project() { return store.live ?? base; }, video: cover, face }} profile={profile}
    follow={store.subscribeLive} seconds={seconds} at={moment} playing={playing} turn={back ? 1 : 0} focusPlane={focusShown}
    view={{ zoom: at.scale, x: -at.left / at.scale, y: -at.top / at.scale }}
    interactive={!editing || playingScene} editingPin previewPin={previewPin} replay={editing ? replays || undefined : replays} sceneKeys={!editing} />,
  [base, id, cover, face, profile, seconds, playing, replays, back, focusShown, editing, at.scale, at.left, at.top, playingScene, previewPin]);

  return <div ref={frame} className="stage" tabIndex={0} aria-label={tr("Card")} data-dropping={dropping || undefined}
    style={{ cursor }}
    onKeyDown={keyDown} onKeyUp={keyUp} onBlur={() => { space.current.held = false; }}
    onPointerDownCapture={event => {
      if (!editing || (event.target as Element).closest?.(".stage-knob, .stage-words")) return;
      if (!press(event)) return; // the world beneath takes it
      event.stopPropagation();
      frame.current!.setPointerCapture(event.pointerId);
    }}
    onPointerMoveCapture={event => {
      if (!editing) return;
      if (gesture.current) event.stopPropagation();
      if (gesture.current?.kind === "turn" || gesture.current?.kind === "size" || !(event.target as Element).closest?.(".stage-knob")) drag(event);
    }}
    onPointerUpCapture={event => { if (editing && gesture.current) { event.stopPropagation(); release(event); } }}
    onPointerCancelCapture={() => { if (gesture.current) { if (gesture.current.kind !== "pan") store.commit(); gesture.current = null; setGuides([]); } }}
    onPointerLeave={() => setHovered("")}
    onDoubleClick={event => {
      if (!editing || !stage) return;
      if (tool === "pen") return finishPen(false);
      const point = pointOf(event), hit = tool === "select" ? geo.hitAt(stage, point.x, point.y) : null;
      const layer = hit && edits.layerOf(store.project, hit.id);
      if (!layer) return;
      // the first press took the whole group; the second goes into it
      store.select([layer.id]);
      if (layer.kind === "text") setWords(layer.id);
    }}
    onContextMenu={event => {
      event.preventDefault();
      if (editing && !readOnly) onMenu({ x: event.clientX, y: event.clientY });
    }}
    onDragOver={event => {
      if (!editing || readOnly || !event.dataTransfer.types.some(t => t === "Files" || t === PIECE)) return;
      event.preventDefault();
      setDropping(true);
    }}
    onDragLeave={() => setDropping(false)}
    onDrop={event => {
      setDropping(false);
      if (!editing || readOnly) return;
      event.preventDefault();
      const piece = event.dataTransfer.getData(PIECE);
      if (piece) act.add({ ...JSON.parse(piece) as edits.Spec, ...spotFor(pointOf(event)) });
      else if (event.dataTransfer.files.length) onDrop([...event.dataTransfer.files], spotFor(pointOf(event)));
    }}>
    {card}
    {editing && !readOnly && !video && tool === "select" && edits.bare(shown) && <p className="stage-empty" style={{ color: shown!.card.palette.ink }}><EmptyHint /></p>}
    {stage && editing && <svg className="stage-marks" width={size.width} height={size.height} aria-hidden="true">
      {guides.map((l, i) => l.vertical
        ? <line key={i} className="stage-guide" x1={l.at} x2={l.at} y1={l.from} y2={l.to} />
        : <line key={i} className="stage-guide" x1={l.from} x2={l.to} y1={l.at} y2={l.at} />)}
      {hover && <polygon className="stage-hover" points={poly(hover)} />}
      {m && (m.several ? [...m.outlines, m.held] : m.outlines).map((o, i) => <polygon key={i} className="stage-outline" data-thin={m.several && i < m.outlines.length || undefined} points={poly(o)} />)}
      {g?.kind === "marquee" && g.moved && <rect className="stage-marquee" {...(({ x, y, width, height }) => ({ x, y, width, height }))(Arrange.ofPoints([g.start, g.at]))} />}
      {g?.kind === "make" && (g.tool === "shape"
        ? <rect className="stage-sketch" {...(({ x, y, width, height }) => ({ x, y, width, height }))(Arrange.ofPoints([g.start, g.at]))} />
        : g.tool !== "text" && <polyline className="stage-sketch" points={poly(g.points)} />)}
      {penPoints.points.length > 0 && <>
        <polyline className="stage-sketch" points={poly([...penPoints.points, pointer])} />
        {penPoints.points.map((p, i) => <circle key={i} className="stage-pen" cx={p.x} cy={p.y} r={i === 0 ? 5 : 3} />)}
      </>}
      {handles && knob && <>
        <line className="stage-outline" x1={middle(handles[0], handles[1]).x} y1={middle(handles[0], handles[1]).y} x2={knob.x} y2={knob.y} />
        {[...(roomy && !m!.several ? [[0, -1, 0, 1], [1, 0, 1, 2], [0, 1, 2, 3], [-1, 0, 3, 0]].map(([sx, sy, a, b]) => ({ sx, sy, at: middle(handles[a], handles[b]), small: true })) : []),
          ...[[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([sx, sy], i) => ({ sx, sy, at: handles[i], small: false })),
          { sx: 0, sy: 0, at: knob, small: false }].map(({ sx, sy, at: p, small }) =>
          <circle key={`${sx},${sy}`} className="stage-knob" cx={p.x} cy={p.y} r={small ? 4 : 5}
            style={{ cursor: sx || sy ? cursorFor(middle(handles[0], handles[2]), p) : "crosshair" }}
            onPointerDown={event => grabHandle(event, sx, sy)} />)}
      </>}
      {readout && <text className="stage-readout" x={pointer.x + 14} y={pointer.y + 24}>{readout}</text>}
    </svg>}
    {wordsLayer && wordsBox && <textarea className="stage-words" aria-label={tr("Words")} autoFocus defaultValue={wordsLayer.text}
      maxLength={Studio.LIMITS.text} onFocus={event => event.currentTarget.select()}
      style={wordsStyle(wordsLayer, Arrange.ofPoints(wordsBox), store.project!.card.palette)}
      onChange={event => act.update([wordsLayer.id], { text: event.target.value }, `words:${wordsLayer.id}`)}
      onBlur={endWords}
      onKeyDown={event => {
        event.stopPropagation();
        if (event.key === "Escape" || (event.key === "Enter" && event.ctrlKey)) {
          event.preventDefault();
          endWords();
          frame.current!.focus();
        }
      }} />}
  </div>;
}
