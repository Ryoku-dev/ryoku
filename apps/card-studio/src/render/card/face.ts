// TradingCard.qml at 1f47947a0. The classic and free faces share the
// palette and identifying words. Print details always come from the sender.
// Words use the Hub's own keys, and stay English where the Hub keeps English.
import * as Rarity from "@hub/registry/rarity.js";
import { tr } from "../../shared/i18n.ts";
import type { CardState, RenderContext } from "../core/types.ts";
import { alpha, label, mark, mix, shape, type Pen } from "./drawing.ts";
import { designOf, glimmer, packOf, rarity, rect, TYPE, windowBox } from "./geometry.ts";

export function face(ctx: RenderContext, state: CardState) {
  const { source } = state;
  const profile = source.kind === "print" ? null : state.profile;
  const f = profile?.facts, c = ctx.colors;
  const entry = source.kind === "print" ? source.entry : null;
  const spec = packOf(state)?.spec ?? designOf(source);
  const palette = spec?.card.palette, words = spec?.card.words;
  const { level, tier, points } = rarity(state);
  const gold = c.gold || c.amber, lapis = c.lapis || c.sel;
  const metal = [mix(c.ground, c.fg, .55), mix(c.fg, c.jade, .4), c.sel, mix(c.sel, gold, .22),
    mix(c.sel, lapis, .55), gold, c.jasper, mix(lapis, c.sel, .42), mix(gold, c.fg, .6)][level];
  const ink = palette?.ink || c.fg, plate = palette?.plate || c.stone1 || c.ground;
  const accent = palette?.accent || c.sel, rim = palette?.rim || metal;
  const shine = palette?.accent || (level >= 2 ? metal : c.fg);
  const muted = palette ? mix(plate, ink, .72) : c.fg2;
  const quiet = palette ? mix(plate, ink, .58) : c.fg3;
  const threads = entry?.hw.threads ?? f?.threads ?? 0, ram = entry?.hw.ramGb ?? f?.ramGb ?? 0;
  const refresh = entry?.hw.refresh ?? f?.refresh ?? 0;
  const name = entry ? entry.name : profile?.profile.text?.name ?? f?.user ?? "-";
  const code = entry ? { x: 40, ys: [550, 608, 666], pitch: 4, tick: 2, unit: 2.5, cardId: entry.id, levels: entry.levels }
    : spec ? profile?.designCode : profile?.code;
  const id = entry?.id || profile?.badge?.cardId || code?.cardId || "";
  const serial = /^[a-f0-9]{16}$/.test(id) ? id.slice(0, 6) : "";
  const power = Rarity.power(threads, ram, Rarity.discrete(entry?.hw.gpuClass ?? f?.graphicsClass ?? 0, entry?.hw.gpu ?? f?.strongestGpu ?? ""));
  const stock = tr("For the sake of power and beauty.");
  // a design's own words come first, a received card's included
  const tagline = words?.tagline !== undefined ? words.tagline : entry ? entry.tagline.trim() || stock : profile?.profile.text?.tagline ?? stock;
  // the reader's own setting, on every card they look at
  const gloss = state.profile?.facts?.gloss ?? true;
  const hero = entry?.hero ?? profile?.profile.hero;
  const credit = spec ? tr("Design · %1", spec.name) : "Illus. " + (hero?.kind === "custom" ? tr("Figure by %1", name)
    : hero?.kind === "gallery" ? tr("Figure from Ryoku's gallery")
    : tr("Caracalla Farnese, Naples. Photo Marie-Lan Nguyen, CC BY 2.5"));
  const type = (entry ? [entry.hw.distro, entry.hw.wm, entry.hw.gpu] : [f?.distro === "Linux" ? "" : f?.distro, f?.wm, f?.gpu]).filter(v => v && v !== "-").join("  ·  ");
  const minutes = Math.floor((f?.upSeconds ?? 0) / 60);
  const traits = entry ? [[tr("From"), name], [tr("Added"), entry.added.slice(0, 10)], [tr("Rarity points"), String(points)]]
    : [[tr("Up for"), f ? Math.floor(minutes / 60) + "h " + minutes % 60 + "m" : "-"],
    [tr("Packages"), f?.packages || "-"], [tr("Kernel"), f?.kernel.replace(/-.*/, "") || "-"]];
  const moves = [
    { glyph: "memory", title: tr("Processor"), detail: entry ? tr("%1 threads", threads) : f?.cpu, amount: threads, unit: tr("threads") },
    { glyph: "monitor", title: tr("Display"), detail: entry ? tr("%1 px wide", entry.hw.width) : f?.resolution, amount: refresh, unit: "Hz" },
    { glyph: "developer_board", title: tr("Memory"), detail: entry ? ram + " GB" : f?.ram, amount: ram, unit: "GB" },
  ].filter(m => m.amount > 0);
  return {
    ink, plate, rim, accent, shine, muted, quiet, metal, gold, lapis, level, points, secret: level >= 7,
    tier: tr(tier.name).toUpperCase(), glyph: tier.mark, design: !!spec, code, serial, power, name,
    tagline, credit, type, gloss, stockGloss: gloss && words?.tagline === undefined && tagline === stock,
    release: entry ? tr("TRADED · from %1", name) : (f?.release || "Ryoku") + "  ·  " + serial, traits, moves, threads, ram, refresh,
    border: palette || level >= 3 ? rim : mix(rim, c.fg, .35), ground: c.ground, fg: c.fg, fg2: c.fg2,
    epithet: entry?.epithet ?? words?.epithet ?? profile?.profile.text?.epithets?.[0] ?? "Ryoku",
  };
}
export type Face = ReturnType<typeof face>;

function glyph(p: Pen, name: string, x: number, y: number, color: string) {
  p.save(); p.translate(x, y); p.fillStyle = p.strokeStyle = color; p.lineWidth = 1.6;
  if (name === "monitor") {
    p.strokeRect(-7, -5, 14, 10); p.fillRect(-4, 6, 8, 1.5);
  } else {
    p.strokeRect(-5, -5, 10, 10);
    if (name === "memory") {
      p.strokeRect(-2, -2, 4, 4);
      for (let n = 0; n < 4; ++n) {
        for (const x of [-3, 0, 3]) p.fillRect(x - .7, -7, 1.4, 2);
        p.rotate(Math.PI / 2);
      }
    } else {
      p.fillRect(-3.5, -3.5, 4, 4); p.fillRect(-3.5, 1.5, 4, 2); p.fillRect(1.5, -3.5, 2, 7);
      for (const y of [-3, 0, 3]) p.fillRect(6, y, 2, 1);
    }
  }
  p.restore();
}

export function top(p: Pen, ctx: RenderContext, f: Face) {
  const { style } = ctx;
  if (f.design) {
    shape(p, rect(28, 22, 574, 74), 8, style, f.plate);
    shape(p, rect(28, 530, 574, 332), 8, style, f.plate);
  }
  const head = tr("Ryoku machine") + "  ·  " + f.tier + (f.gloss ? "  ·  力の機械" : "");
  label(p, head.toUpperCase(), 34, 36, 12, f.muted, 562, 400, "left", true, 1.6);
  label(p, f.name, 32, 68, 42, f.secret && !f.design ? f.shine : f.ink, 400, TYPE[style].name.weight, "start");
  const w = label(p, String(f.power), 596, 68, 44, f.shine, 120, 900, "right");
  label(p, "力", 590 - w, 74, 22, f.accent, 32, TYPE[style].title.weight, "right");
  shape(p, windowBox, 8, style, f.design ? f.plate : f.ground, f.border, 3);
}

export function bottom(p: Pen, ctx: RenderContext, f: Face) {
  const { style } = ctx;
  const { ink, muted, quiet, accent, plate, code } = f;
  // Qt keeps a label's text at the top of its fixed line. A centred label sits lower by
  // half of what its line is shorter than Lithic's, the style these positions follow
  const type = TYPE[style], lithic = TYPE.lithic;
  const lower = (role: keyof typeof type) => (lithic[role].line - type[role].line) / 2;
  const drop = lower("name"), column = lower("label") + lower("detail");
  shape(p, rect(54, 498, 522, 30), 6, style, f.design ? plate : mix(f.ground, f.gold, .22),
    f.design ? alpha(accent, .5) : alpha(f.fg, .25));
  label(p, "No. " + f.serial + "    " + f.type, 315, 513, 11, ink, 498, 400, "center", true);
  label(p, f.credit, 590, 540, 9, quiet, 550, 400, "right", true);
  f.moves.forEach((move, i) => {
    const y = (code?.ys[i] ?? 550 + i * 58) + 12;
    shape(p, rect(40, y + 7, 30), 6, style, alpha(accent, .18));
    glyph(p, move.glyph, 55, y + 22, accent);
    label(p, move.title, 84, y + 14 + column, 19, ink, 370, 700);
    label(p, move.detail || "-", 84, y + 34 + column + type.label.line - lithic.label.line, 13, muted, 386, 400, "start");
    const width = label(p, move.unit, 590, y + 20 + drop, 11, muted, 80, 400, "right", true);
    label(p, String(move.amount), 586 - width, y + 14 + drop, 30, f.shine, 100, 900, "right");
  });
  f.traits.forEach(([title, value], i) => {
    const x = 40 + 550 / 3 * i;
    label(p, title.toUpperCase(), x, 741, 10, quiet, 175, 400, "left", true, 1.2);
    label(p, value, x, 760 + type.monoSm.line - lithic.monoSm.line, 13, ink, 175, 400, "start", true);
  });
  shape(p, rect(40, 780, 550, 46), 6, style, f.design ? plate : "", alpha(f.design ? accent : f.gold, .6));
  label(p, f.tagline, 54, 803 + lower("proof"), 14, muted, f.stockGloss ? 420 : 526, 400, "start", false, 0, true);
  if (f.stockGloss) label(p, "力と美のために", 576, 803, 12, quiet, 96, 400, "right");
  mark(p, rect(40, 838, 16, 14), muted, accent);
  label(p, f.release, 64, 845, 10, muted, 255, 400, "start", true);
  // the rarity row is as tall as its mark's label line and centres these words in it
  const row = (t: typeof type) => Math.max(t.monoSm.line, t.label.line) - t.monoSm.line;
  label(p, f.tier + "  ·  " + tr("%1 pts", f.points), 572, 845 + (row(type) - row(lithic)) / 2, 10, f.design ? accent : f.level >= 3 ? f.metal : f.fg2,
    248, 400, "right", true, 1.2);
}

// the card's last child in TradingCard.qml, over the sparkles and the sweep
export function rulers(p: Pen, f: Face) {
  const { code } = f;
  code?.levels?.forEach((row, i) => {
    const y = code.ys[i];
    p.fillStyle = f.plate; p.fillRect(code.x - 4, y - 2, 558, 14);
    p.fillStyle = f.design ? f.ink : f.level >= 5 ? f.metal : f.fg2;
    row.forEach((level, j) => p.fillRect(code.x + j * code.pitch, y, code.tick, (level + 1) * code.unit));
  });
}

// The tier mark, still; it beats as a sprite of this box
export const markBox = rect(572, 831, 28, 28);
export function tierMark(p: Pen, ctx: RenderContext, f: Face) {
  label(p, f.glyph, 586, 845, 15, f.design ? f.accent : f.level >= 2 ? f.metal : f.fg2, 28, TYPE[ctx.style].label.weight, "center");
}
export function beat(f: Face, time: number, moving: boolean) {
  const t = time % 2.18;
  return !moving || !f.secret ? 1 : t < .26 ? 1.25 - .25 * (1 - t / .26) ** 3
    : t < .78 ? 1.125 + .125 * Math.cos((t - .26) * Math.PI / .52) : 1;
}

// Where each sparkle sits, turns and glimmers; drawn as sprites of one white glyph
export function sparkles(ctx: RenderContext, f: Face, time: number, moving: boolean) {
  if (f.design || f.level < 4) return [];
  const sparks = [[.12, .2, 18], [.86, .14, 24], [.78, .52, 14], [.18, .62, 20], [.52, .08, 12], [.92, .78, 16]];
  if (f.secret) sparks.push([.3, .4, 10], [.66, .3, 16], [.08, .86, 12], [.44, .7, 14], [.62, .9, 10], [.96, .4, 12]);
  return sparks.map(([x, y, size], i) => {
    const rise = (time * .05 + i * .137) % 1;
    return {
      x: 30 + 570 * x + (f.secret ? Math.sin(time * .9 + i) * 6 : 0), y: 104 + 400 * (f.secret ? (y + 1 - rise * .35) % 1 : y), size,
      turn: f.secret ? time * (i % 2 ? 40 : -30) * Math.PI / 180 : 0, opacity: glimmer(time, i, moving),
      color: f.secret ? [f.gold, f.fg, ctx.colors.jade, f.lapis][i % 4] : i % 2 ? f.gold : f.fg,
    };
  });
}
