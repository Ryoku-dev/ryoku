// CardPin.qml and components/badge/Emblem.qml at 1f47947a0.
// An empty preview mount never claims a role, even on a signed print.
import { tr } from "../../shared/i18n.ts";
import type { BadgeView } from "../../shared/api/card.ts";
import type { Badge, Sticker } from "../../shared/project.ts";
import type { Rect, Style } from "../core/types.ts";
import { alpha, circle, jewel, label, mark, mix, shape, tau, type Pen } from "./drawing.ts";
import { centred, innerPin, rect } from "./geometry.ts";

export function emblem(p: Pen, box: Rect, style: Style, badge: BadgeView | null | undefined,
  spec: Partial<Badge> | null, s: Sticker | null, custom: boolean, accent: string, gloss: boolean, time: number, phase: number) {
  p.save();
  p.translate(box.x + box.width / 2, box.y + box.height / 2);
  const trim = spec?.accent || accent, light = mix(trim, "#ffffff", .67), dark = mix(trim, "#000000", .91);
  const side = box.width, size = s ? innerPin(box, s).width : side;
  const halo = s?.pinStyle === "halo", crest = s?.pinStyle === "crest";
  if (crest || halo) {
    p.save();
    const w = side * (crest ? .72 : .97);
    if (crest) p.rotate(Math.PI / 4);
    for (const margin of [0, 3]) {
      const start = margin - w / 2;
      p.beginPath(); p.roundRect(start, start, -2 * start, -2 * start, side * (crest ? .1 : .5));
      if (!margin) { p.fillStyle = dark; p.fill(); }
      p.lineWidth = margin ? 2 : 1; p.strokeStyle = margin ? trim : light; p.stroke();
    }
    p.restore(); p.save();
    if (halo) p.rotate(phase * tau);
    for (let i = 0; i < (halo ? 16 : 4); ++i) {
      const major = crest || i % 4 === 0;
      const n = side * (major ? .056 : .025);
      jewel(p, 0, -side * .471 + n / 2, n, major ? light : trim);
      p.rotate(tau / (halo ? 16 : 4));
    }
    p.restore();
  }
  if (!badge) {
    circle(p, 0, 0, size / 2 - 1, trim, 2, dark);
    if (!custom) mark(p, centred(rect(0, 0, 0), size * .4), light, trim);
    label(p, tr("Preview"), 0, size * .29, size * .12, light, size * .7, 400, "center", true);
    p.restore(); return;
  }
  // a seal's words are part of its art, the same in every language
  const roles: Record<string, string[]> = {
    tester: ["#a274e0", "TESTER", "TESTER", "試験", "試"],
    contributor: ["#e08a3c", "CONTRIB", "CONTRIBUTOR", "貢献", "貢"],
    nixos: ["#7eb3e0", "NIXOS", "NIXOS MAINTAINER", "雪", "雪"],
    core: ["#d9c08c", "CORE", "CORE MAINTAINER", "核心", "核"],
    founder: ["#f25623", "ORIGIN", "FOUNDER", "力の源", ""],
  };
  const [roleColor, code, name, kanji, glyph] = roles[badge.role] ?? roles.tester;
  const color = spec?.accent || roleColor, founder = badge.role === "founder";
  const paper = "#efe6da", faint = alpha(paper, .26), disc = mix("#0d0b0a", color, .08);
  circle(p, 0, 0, size / 2 - .5, alpha(color, founder ? .85 : .5), Math.max(1, size * .006), disc);
  if (founder) circle(p, 0, 0, size * .45, alpha(color, .45));
  p.save(); p.rotate(tau * time / 90);
  for (let i = 0; i < 96; ++i) {
    const major = i % 8 === 0, w = Math.max(1, size * (major ? .007 : .004));
    p.fillStyle = alpha(color, major ? founder ? 1 : .7 : .38);
    p.fillRect(-w / 2, -size * .482, w, size * (major ? .034 : i % 2 ? .014 : .022)); p.rotate(tau / 96);
  }
  p.restore();
  function arc(text: string, centre: number, under: boolean) {
    const font = size * (text.length > 12 ? .052 : .06), r = .395 * size;
    Array.from(text).forEach((char, i) => {
      p.save(); p.rotate(centre + (i - (text.length - 1) / 2) * font * .86 / r * (under ? -1 : 1));
      p.translate(r, 0); p.rotate((under ? -1 : 1) * Math.PI / 2);
      label(p, char, 0, 0, font, founder && under ? alpha(color, .75) : faint, font * 2, 700, "center", true);
      p.restore();
    });
  }
  arc(name, Math.PI / 2, true); arc("RYOKU", Math.PI * 1.25, false);
  if (gloss) {
    const word = spec?.kanji || kanji;
    p.save(); p.translate(.395 * size * Math.SQRT1_2, -.395 * size * Math.SQRT1_2); p.rotate(Math.PI / 4);
    hanzi(p, word, 0, 0, size * (word.length > 2 ? .05 : .06), faint);
    p.restore();
  }
  mark(p, rect(-.0425 * size, -.43 * size, .085 * size), alpha(paper, .55), color);
  for (const sign of [-1, 1]) jewel(p, .395 * size * sign, 0, .018 * size, faint);
  const title = (spec?.title || code).toUpperCase();
  const pass = time % 7.8 < 2.6 ? 2 - 3 * Math.cos((time % 7.8) * Math.PI / 2.6) : -1;
  p.save();
  for (let i = 0; i < 4; ++i) {
    jewel(p, 0, -.318 * size, size * .022, color);
    p.rotate(Math.PI / 4);
    const fontsize = size * (title.length > 5 ? .056 : .068), step = Math.min(fontsize * .8, size * .39 / title.length);
    Array.from(title).forEach((char, j) => {
      const lit = Math.max(0, 1 - Math.abs(pass - (i + j / title.length)) * 3);
      label(p, char, step * (j - (title.length - 1) / 2), -.2 * size, fontsize, mix(color, paper, .55 * lit), step * 1.4, 800, "center", true);
    });
    p.rotate(Math.PI / 4);
  }
  p.restore();
  if (!custom) {
    const middle = centred(rect(0, 0, 0), size * (founder ? .26 : .24));
    shape(p, middle, size * (founder ? .04 : .035), style, color);
    if (founder) mark(p, centred(middle, middle.width * .78), disc, paper);
    else hanzi(p, glyph, 0, -size * .006, size * .17, disc);
  }
  p.restore();
}

function hanzi(p: Pen, text: string, x: number, y: number, size: number, ink: string) {
  p.font = "900 " + size + 'px "Noto Sans CJK JP", sans-serif';
  p.textAlign = "center"; p.textBaseline = "middle"; p.letterSpacing = "0px"; p.fillStyle = ink;
  p.fillText(text, x, y);
}
