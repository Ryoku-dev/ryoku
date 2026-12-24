// The corner a shared picture's code takes when the person has not chosen one. It is drawn over the
// art, so it goes where it covers none of the design's words; bottom right when every corner has some.
import * as geo from "../editor/geometry.ts";
import { canvasMetrics, fitText, typeface, type Metrics, type Typeface } from "../render/core/raster.ts";
import type { Style } from "../render/core/types.ts";
import type { Project } from "../shared/project.ts";

export type Corner = "br" | "bl" | "tl" | "none";
export const PLACES: Record<Corner, string> = { br: "", bl: "0.035,0.975", tl: "0.035,0.025", none: "none" };
const AT: ["br" | "bl" | "tl", number, number][] = [["br", .965, .975], ["bl", .035, .975], ["tl", .035, .025]];
const MODULES = 60; // cardmatrix.go: matrixSide and its two quiet lines, 3 or 4 units each

export function quietCorner(project: Project, style: Style, metrics: (face: Typeface) => Metrics = canvasMetrics): Corner {
  const sticker = project.card.sticker;
  if (!sticker?.back) return "br"; // on the front it already is where the person put it
  const stage = geo.still(project);
  const words = project.layers.flatMap(layer => {
    const box = layer.kind === "text" && geo.cornersOf(stage, layer.id);
    if (!box) return [];
    const { w, h } = geo.poseOf(stage, layer), { lines, size, spacing } = fitText(layer.text, layer.align, layer.spacing, w, h, metrics(typeface(layer, style)));
    const from = Math.min(...lines.map(l => l.x)) / w, to = Math.max(...lines.map(l => l.x + metrics(typeface(layer, style)).width(l.text, size, spacing))) / w;
    const along = (t: number, a: geo.Point, b: geo.Point) => ({ x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t });
    const [tl, tr, br, bl] = box, ends = [from, to].flatMap(t => [along(t, tl, tr), along(t, bl, br)]);
    return [{ left: Math.min(...ends.map(p => p.x)), right: Math.max(...ends.map(p => p.x)), top: Math.min(...ends.map(p => p.y)), bottom: Math.max(...ends.map(p => p.y)) }];
  });
  const side = MODULES * (sticker.large ? 4 : 3);
  return AT.find(([, x, y]) => {
    const left = (630 - side) * x, top = (880 - side) * y;
    return !words.some(w => w.right > left && w.left < left + side && w.bottom > top && w.top < top + side);
  })?.[0] ?? "br";
}
