// CardSticker.qml and CardReverse.qml at 1f47947a0. Studio previews
// only draw the seal. The signed share's mark belongs to Go.
import type { WebGLRenderTarget } from "three";
import { tr } from "../../shared/i18n.ts";
import type { Sticker } from "../../shared/project.ts";
import type { Style } from "../core/types.ts";
import { circle, jewel, label, mark, mix, shape, tau, type Pen } from "./drawing.ts";
import { card, centred, inset, rect, stampBox } from "./geometry.ts";
import type { Painter } from "./painter.ts";

export interface StickerDetails {
  name: string; ram: number; threads: number; refresh: number;
  plate: string; ink: string; accent: string;
}

export function sticker(g: Painter, out: WebGLRenderTarget, style: Style, s: Sticker, details: StickerDetails,
  phase: number, tilt: { x: number; y: number }) {
  const box = stampBox(s), { x, y, width, height } = box;
  const unit = s.large ? 4 : 3;
  const orbit = s.finish === "orbit", plain = s.finish === "plain";
  const trim = s.color || details.accent;
  const lettering = plain ? details.ink : mix(trim, "#ffffff", .78);
  const backing = plain ? details.plate : mix("#0a0a0f", trim, .065);
  const key = JSON.stringify([box, s.finish, details, trim]);
  if (!orbit) {
    g.draw(g.canvas("sticker backing", key, box, p => {
      if (plain) shape(p, box, 0, style, backing, trim, 2);
      else {
        p.fillStyle = backing; p.beginPath(); p.roundRect(x, y, width, height, 7); p.fill();
        p.strokeStyle = trim; p.lineWidth = 2; p.stroke();
      }
    }), out, box);
  }
  const paper = g.canvas("paper", "seal", rect(0, 0, 148), p => {
    p.fillStyle = "white"; p.fillRect(0, 0, 148, 148);
    p.strokeStyle = "black"; p.lineWidth = 4; p.strokeRect(10, 10, 128, 128);
  }, 1);
  const square = rect(x, y, width);
  const face = orbit ? square : inset(square, 6);
  if (!orbit) g.draw(paper, out, face);
  if (!plain) g.pass("sticker", out, face, {
    orbit: Number(orbit), tint: trim, prism: Number(s.finish === "prism"),
    sweep: .57 - .76 * Math.sin(phase * tau) + tilt.x * .23 - tilt.y * .16,
  }, paper);
  g.draw(g.canvas("seal", key, box, p => {
    shape(p, centred(square, unit * 25), 5 * unit, style, backing, lettering);
    mark(p, centred(square, unit * 16), lettering, trim);
    if (!orbit && !plain) {
      for (const dx of [4.5, width - 4.5]) for (const dy of [4.5, height - 4.5]) {
        jewel(p, x + dx, y + dy, 5, trim); jewel(p, x + dx, y + dy, 2, backing);
      }
    }
    if (!s.details) return;
    if (orbit) {
      p.beginPath(); p.roundRect(x, y + width - 3, width, 46, 9);
      p.fillStyle = backing; p.fill(); p.strokeStyle = trim; p.stroke();
    }
    if (!plain) for (const [dx, dy] of [[0, -5], [5, 0], [0, 5], [-5, 0]])
      jewel(p, x + width - 17 + dx, y + width + 7 + dy, 5, dy === -5 ? lettering : trim);
    label(p, details.name, x + 9, y + width + 7, 17, lettering, width - 36, 700);
    const line = tr("%1T · %2 GB · %3 Hz", details.threads, details.ram, details.refresh);
    label(p, line, x + 9, y + width + 26, Math.max(8, Math.min(11, (width - 18) / line.length * 1.8)), lettering, width - 18);
  }), out, box);
}

export function reverse(p: Pen, style: Style, s: Sticker, accent: string) {
  const metal = s.color || accent, light = mix(metal, "#ffffff", .56), dark = mix(metal, "#000000", .9);
  const gradient = p.createLinearGradient(0, 0, 0, 880);
  gradient.addColorStop(0, mix(metal, "#000000", .73));
  gradient.addColorStop(.55, dark);
  gradient.addColorStop(1, mix(metal, "#000000", .79));
  p.fillStyle = gradient; p.fillRect(0, 0, 630, 880);
  p.save(); p.translate(315, 440);
  p.strokeStyle = light; p.globalAlpha = .25;
  for (let j = 0; j < 54; ++j) {
    p.rotate(Math.PI / 54);
    p.beginPath(); p.moveTo(0, -390);
    p.bezierCurveTo(72, -315, 192, -75, 192, 0);
    p.bezierCurveTo(192, 75, 72, 315, 0, 390); p.stroke();
  }
  for (let i = 0; i < 120; ++i) {
    p.rotate(Math.PI / 60); p.lineWidth = i % 5 === 0 ? 2 : 1;
    p.beginPath(); p.moveTo(0, -210); p.lineTo(0, i % 5 === 0 ? -259 : -232); p.stroke();
  }
  for (const size of [385, 410, 415, 475, 531]) {
    p.globalAlpha = size === 410 ? .82 : .34;
    circle(p, 0, 0, size / 2, light);
  }
  p.restore();
  shape(p, inset(card, 19), 24, style, "", light, 2);
  shape(p, inset(card, 25), 21, style, "", metal);
  if (s.finish === "orbit") {
    const stamp = stampBox(s), r = stamp.width / 2;
    p.save(); p.translate(stamp.x + r, stamp.y + r);
    circle(p, 0, 0, r + 12, metal, 2, dark);
    for (let i = 0; i < 8; ++i) { p.rotate(Math.PI / 4); jewel(p, 0, -r - 13, 10, light); }
    p.restore();
  }
  mark(p, rect(280, 880 * .089, 70, 60), light, metal);
}
