// CutRect.qml and RyokuMark.qml at 1f47947a0. The mark uses the two
// shipped SVG paths. Only static build input, no QML engine or project code.
import brand from "../../../../../docs/lithic/library/qml/Lithic/RyokuMark.qml?raw";
import type { Rect, Style } from "../core/types.ts";
import { corner, markPaths } from "./geometry.ts";

export type Pen = CanvasRenderingContext2D;
export const tau = Math.PI * 2;
export const alpha = (color: string, opacity: number) => "color-mix(in srgb," + color + " " + opacity * 100 + "%,transparent)";

export function mix(a: string, b: string, amount: number) {
  const channels = [1, 3, 5].map(pos => {
    const x = parseInt(a.slice(pos, pos + 2), 16), y = parseInt(b.slice(pos, pos + 2), 16);
    return Math.round(x + (y - x) * amount).toString(16).padStart(2, "0");
  });
  return "#" + channels.join("");
}

export function shape(p: Pen, box: Rect, cut: number, style: Style, fill: string, stroke = "", thickness = 1) {
  const { x, y, width: w, height: h } = box;
  const r = corner(style, cut, box);
  p.beginPath();
  if (style === "lithic") {
    p.moveTo(x + r, y); p.lineTo(x + w - r, y); p.lineTo(x + w, y + r); p.lineTo(x + w, y + h - r);
    p.lineTo(x + w - r, y + h); p.lineTo(x + r, y + h); p.lineTo(x, y + h - r); p.lineTo(x, y + r);
    p.closePath();
  } else p.roundRect(x, y, w, h, r);
  if (fill) { p.fillStyle = fill; p.fill(); }
  if (stroke) {
    p.save(); p.clip(); p.strokeStyle = stroke; p.lineWidth = thickness * 2; p.stroke(); p.restore();
  }
}

export function circle(p: Pen, x: number, y: number, r: number, stroke: string, line = 1, fill = "") {
  p.beginPath(); p.arc(x, y, r, 0, tau);
  if (fill) { p.fillStyle = fill; p.fill(); }
  p.lineWidth = line; p.strokeStyle = stroke; p.stroke();
}

export function jewel(p: Pen, x: number, y: number, size: number, color: string) {
  p.save(); p.translate(x, y); p.rotate(Math.PI / 4); p.fillStyle = color;
  p.fillRect(-size / 2, -size / 2, size, size); p.restore();
}

const paths = markPaths(brand).map(path => new Path2D(path));

export function mark(p: Pen, box: Rect, ink: string, accent: string) {
  // a mark the parse missed draws nothing rather than filling the pen's last path
  if (paths.length !== 2) return;
  const scale = Math.min(box.width / 556, box.height / 482);
  p.save(); p.translate(box.x + box.width / 2 - 278 * scale, box.y + box.height / 2 - 241 * scale);
  p.scale(scale, scale);
  p.fillStyle = ink; p.fill(paths[0]); p.fillStyle = accent; p.fill(paths[1]);
  p.restore();
}

// Qt gives each text the direction of its first letter. A "start" label sits in
// a box of width max at x, as a Text of that width does, so right to left
// text lines up at the right edge. Elision keeps whole graphemes.
const rtl = /^\P{L}*[\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}\p{Script=Adlam}]/u;
const graphemes = new Intl.Segmenter();

export function label(p: Pen, text: string, x: number, y: number, size: number, ink: string, max: number,
  weight = 400, align: CanvasTextAlign = "left", mono = false, spacing = 0, italic = false) {
  p.font = (italic ? "italic " : "") + weight + " " + size + "px " + (mono ? '"Martian Mono"' : "Geologica") + ", sans-serif";
  const right = rtl.test(text);
  p.direction = right ? "rtl" : "ltr";
  if (align === "start") [align, x] = right ? ["right", x + max] : ["left", x];
  p.textAlign = align; p.textBaseline = "middle"; p.letterSpacing = spacing + "px"; p.fillStyle = ink;
  if (p.measureText(text).width > max) {
    const letters = Array.from(graphemes.segment(text), part => part.segment);
    let lo = 0, hi = letters.length;
    while (lo < hi) {
      const mid = Math.ceil((lo + hi) / 2);
      if (p.measureText(letters.slice(0, mid).join("") + "…").width <= max) lo = mid;
      else hi = mid - 1;
    }
    text = letters.slice(0, lo).join("") + "…";
  }
  p.fillText(text, x, y, max);
  return p.measureText(text).width;
}
