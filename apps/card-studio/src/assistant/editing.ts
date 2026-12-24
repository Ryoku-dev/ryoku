// Project.qml's defaultName, defaultSize, makeLayer and patched at desktop 1f47947a0, which
// AssistantTools.js propose() calls on the open project. They live in a QML object, not a JS
// file, so they are ported here line for line instead of imported through @hub/.
import type { Editing } from "@hub/studio/panels/AssistantTools.js";
import { tr } from "../shared/i18n.ts";
import { shownPart } from "../editor/geometry.ts";
import type { Layer, Project } from "../shared/project.ts";
import { Studio } from "../shared/studio/index.ts";

type Fields = Record<string, unknown>;
const plainObject = (v: unknown): v is Fields => !!v && typeof v === "object" && !Array.isArray(v);

function defaultName(kind: string, spec: Fields): string {
  if (spec.name) return String(spec.name);
  if (kind === "text") return String(spec.text || "RYOKU");
  if (kind === "image") return tr("Picture");
  if (kind === "path") return tr("Drawing");
  if (kind === "qml") return String(spec.src || "").replace(/\.qml$/, "");
  return kind === "icon" ? tr("Icon") : tr("Shape");
}

// a picture keeps its own proportions inside the plane, at most 0.6 of its height and 0.8 of its width
function defaultSize(kind: string, src: unknown, plane: string, data: Project): { w: number; h: number } {
  if (kind === "text") return { w: 0.6, h: 0.16 };
  if (kind === "qml") return { w: 1, h: 1 };
  const info = kind === "image" && data.assets ? data.assets[String(src)] : { width: 1, height: 1 };
  if (!info || !(info.width > 0) || !(info.height > 0)) return { w: 0.4, h: 0.4 };
  const size = Studio.planeSize(plane)!;
  let h = 0.6;
  let w = h * (info.width / info.height) * (size.height / size.width);
  if (w > 0.8) {
    h *= 0.8 / w;
    w = 0.8;
  }
  return { w, h };
}

// What propose() needs of the open design: its data, and a new layer and a patch made as
// Project.qml makes them. A colour "accent" takes the open design's accent, as there.
export function editing(data: Project): Editing {
  return {
    data,
    makeLayer(spec, doc) {
      const s: Fields = spec || {};
      const kind = ["shape", "icon", "image", "text", "path", "qml"].includes(s.kind as string) ? s.kind as string : "shape";
      const plane = Studio.plane(s.plane as string) ? s.plane as string : "art0";
      const size = defaultSize(kind, s.src, plane, doc);
      const out: Fields = {
        id: Studio.newId(doc.layers.map(l => l.id)),
        name: defaultName(kind, s),
        plane,
        kind,
        src: "",
        text: kind === "text" ? "RYOKU" : "",
        font: "display",
        x: 0.5,
        y: 0.5,
        w: size.w,
        h: size.h,
        rotation: 0,
        skewX: 0,
        flipX: false,
        flipY: false,
        opacity: 1,
        color: kind === "image" || kind === "qml" ? "" : doc.card.palette.ink,
        outline: { width: 0, color: "#000000" },
        mirror: false,
        visible: true,
        locked: false,
        group: "",
        motion: [],
      };
      for (const k in s) if (k !== "id" && k !== "kind" && k !== "plane" && k !== "name" && s[k] !== undefined) out[k] = s[k];
      if (kind === "text") out.src = "";
      return Studio.clampLayer(out) as unknown as Layer;
    },
    patched(layer, patch) {
      const before = layer as unknown as Fields;
      const next: Fields = { ...before, ...patch };
      if (plainObject(patch.outline)) next.outline = { ...(before.outline as Fields || {}), ...patch.outline };
      // a part patched field by field keeps its others; null takes it off
      for (const part of ["fill", "shadow", "adjust"] as const) {
        if (plainObject(patch[part])) next[part] = { ...Studio.PARTS[part], ...(before[part] as Fields || {}), ...patch[part] };
        const value = next[part] as Fields | null | undefined;
        if (value && value.color === "accent") next[part] = { ...value, color: data.card.palette.accent };
      }
      next.id = layer.id;
      return Studio.clampLayer(next) as unknown as Layer;
    },
  };
}

/** Words a reply adds or moves stay whole on the card: a model reads a plane's edge as the card's,
 *  and an art plane is larger than what the card shows of it. */
export function wordsInside(before: Project, after: Project): Project {
  const layers = after.layers.map(layer => {
    const old = before.layers.find(l => l.id === layer.id);
    const placed = old && (["plane", "x", "y", "w", "h"] as const).every(key => old[key] === layer[key]);
    if (layer.kind !== "text" || placed || !/^(frame|art\d)$/.test(layer.plane) || Math.abs(layer.rotation % 180) > 20) return layer;
    const part = shownPart(after, layer.plane), room = { w: part.width * 0.94, h: part.height * 0.96 };
    const w = Math.min(layer.w, room.w), h = Math.min(layer.h, room.h);
    const hold = (at: number, middle: number, slack: number) => Math.min(middle + slack, Math.max(middle - slack, at));
    return { ...layer, w, h, x: hold(layer.x, part.x + part.width / 2, (room.w - w) / 2), y: hold(layer.y, part.y + part.height / 2, (room.h - h) / 2) };
  });
  return { ...after, layers };
}
