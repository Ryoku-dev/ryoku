import tokens from './tokens.js';
import {styleOf} from './design.js';
import {SpringTo} from './spring.js';

// numbers from examples/sheets/overlay-motion and control-motion, the same outlines the QML spatial.js draws

// a cut's shoulders, as shares of the cut along the edge and into the face at rest;
// in flight they soften to shoulderShare
const restEdge = 0.27;
const restFace = 0.19;
const shoulderShare = 0.32;
const tangentShare = 0.54;
const roundHandle = 0.5523;

export function clamp(value, low, high) {
  return Math.max(low, Math.min(high, value));
}

export function mix(a, b, t) {
  return a + (b - a) * t;
}

export function bezier(x1, y1, x2, y2) {
  const cx = 3 * x1, bx = 3 * (x2 - x1) - cx, ax = 1 - cx - bx;
  const cy = 3 * y1, by = 3 * (y2 - y1) - cy, ay = 1 - cy - by;
  const sampleX = t => ((ax * t + bx) * t + cx) * t;
  const sampleY = t => ((ay * t + by) * t + cy) * t;
  const slopeX = t => (3 * ax * t + 2 * bx) * t + cx;
  return x => {
    if (x <= 0) return 0;
    if (x >= 1) return 1;
    let t = x;
    for (let i = 0; i < 8; ++i) {
      const error = sampleX(t) - x;
      if (Math.abs(error) < 1e-7) return sampleY(t);
      const slope = slopeX(t);
      if (Math.abs(slope) < 1e-6) break;
      t -= error / slope;
    }
    let low = 0, high = 1;
    t = x;
    for (let i = 0; i < 40; ++i) {
      const value = sampleX(t);
      if (Math.abs(value - x) < 1e-7) break;
      if (value < x) low = t;
      else high = t;
      t = (low + high) / 2;
    }
    return sampleY(t);
  };
}

export function curve(points) {
  return bezier(points[0], points[1], points[2], points[3]);
}

const chisel = bezier(0.2, 0, 0, 1);
const easeInOut = bezier(0.42, 0, 0.58, 1);

function number(value) {
  const rounded = Math.round(value * 100) / 100;
  return rounded === 0 ? '0' : String(rounded);
}

// `map` turns the frame a shape is worked out in into the drawn one
function pathOf(map) {
  const parts = [];
  const point = (x, y) => {
    const p = map ? map(x, y) : [x, y];
    return `${number(p[0])} ${number(p[1])}`;
  };
  return {
    move(x, y) { parts.push(`M${point(x, y)}`); return this; },
    line(x, y) { parts.push(`L${point(x, y)}`); return this; },
    quad(cx, cy, x, y) { parts.push(`Q${point(cx, cy)} ${point(x, y)}`); return this; },
    cubic(ax, ay, bx, by, x, y) { parts.push(`C${point(ax, ay)} ${point(bx, by)} ${point(x, y)}`); return this; },
    close() { parts.push('Z'); return this; },
    text() { return parts.join(' '); },
  };
}

function corners(value) {
  if (typeof value === 'number') return {tl: value, tr: value, br: value, bl: value};
  return {tl: value.tl || 0, tr: value.tr || 0, br: value.br || 0, bl: value.bl || 0};
}

function edges(value) {
  if (typeof value === 'number') return {top: value, right: value, bottom: value, left: value};
  return {top: value.top || 0, right: value.right || 0, bottom: value.bottom || 0, left: value.left || 0};
}

// bows bulge out when positive, `soften` 0..1 blends cut ends into the arc, round takes radii
export function outline(box, cuts, bows, soften, round = false) {
  const {left, top, right, bottom} = box;
  const limit = Math.max(0, Math.min(right - left, bottom - top) / 2);
  const given = corners(cuts);
  const c = {
    tl: clamp(given.tl, 0, limit), tr: clamp(given.tr, 0, limit),
    br: clamp(given.br, 0, limit), bl: clamp(given.bl, 0, limit)
  };
  // an edge bows only along its straight run, so a pill's ends never grow a nub
  const bowed = edges(bows);
  const runShare = run => clamp(run / 12, 0, 1);
  const b = {
    top: bowed.top * runShare(right - c.tr - left - c.tl),
    right: bowed.right * runShare(bottom - c.br - top - c.tr),
    bottom: bowed.bottom * runShare(right - c.br - left - c.bl),
    left: bowed.left * runShare(bottom - c.bl - top - c.tl)
  };
  const mx = (left + right) / 2, my = (top + bottom) / 2;
  const p = pathOf();
  if (round) {
    const k = roundHandle;
    const x0 = left + c.tl, x1 = right - c.tr;
    const y0 = top + c.tr, y1 = bottom - c.br;
    const xb1 = right - c.br, xb0 = left + c.bl;
    const yl1 = bottom - c.bl, yl0 = top + c.tl;
    p.move(x0, top)
      .cubic(mix(x0, mx, 1 - tangentShare), top, mx - (mx - x0) * tangentShare, top - b.top, mx, top - b.top)
      .cubic(mx + (x1 - mx) * tangentShare, top - b.top, mix(x1, mx, 1 - tangentShare), top, x1, top)
      .cubic(x1 + c.tr * k, top, right, y0 - c.tr * k, right, y0)
      .cubic(right, mix(y0, my, 1 - tangentShare), right + b.right, my - (my - y0) * tangentShare, right + b.right, my)
      .cubic(right + b.right, my + (y1 - my) * tangentShare, right, mix(y1, my, 1 - tangentShare), right, y1)
      .cubic(right, y1 + c.br * k, xb1 + c.br * k, bottom, xb1, bottom)
      .cubic(mix(xb1, mx, 1 - tangentShare), bottom, mx + (xb1 - mx) * tangentShare, bottom + b.bottom, mx, bottom + b.bottom)
      .cubic(mx - (mx - xb0) * tangentShare, bottom + b.bottom, mix(xb0, mx, 1 - tangentShare), bottom, xb0, bottom)
      .cubic(xb0 - c.bl * k, bottom, left, yl1 + c.bl * k, left, yl1)
      .cubic(left, mix(yl1, my, 1 - tangentShare), left - b.left, my + (yl1 - my) * tangentShare, left - b.left, my)
      .cubic(left - b.left, my - (my - yl0) * tangentShare, left, mix(yl0, my, 1 - tangentShare), left, yl0)
      .cubic(left, yl0 - c.tl * k, x0 - c.tl * k, top, x0, top)
      .close();
    return p.text();
  }
  const flight = clamp(soften, 0, 1);
  const x0 = left + c.tl, x1 = right - c.tr;
  const y0 = top + c.tr, y1 = bottom - c.br;
  const xb1 = right - c.br, xb0 = left + c.bl;
  const yl1 = bottom - c.bl, yl0 = top + c.tl;
  // e runs along the edges, f into the face; two shoulders share a short edge
  const face = mix(restFace, shoulderShare, flight);
  const edge = (cut, across, down) => Math.max(0, Math.min(cut * mix(restEdge, shoulderShare, flight), across / 2, down / 2));
  const e = {tl: edge(c.tl, x1 - x0, yl1 - yl0), tr: edge(c.tr, x1 - x0, y1 - y0),
        br: edge(c.br, xb1 - xb0, y1 - y0), bl: edge(c.bl, xb1 - xb0, yl1 - yl0)};
  const f = {tl: c.tl * face, tr: c.tr * face, br: c.br * face, bl: c.bl * face};
  // a shoulder's handle never reaches past the middle of its edge
  const along = (from, step, toward) => step >= 0 ? Math.min(from + step, toward) : Math.max(from + step, toward);
  p.move(x0 + e.tl, top)
    .cubic(along(x0, 3 * e.tl, mx), top, mx - (mx - x0) * tangentShare, top - b.top, mx, top - b.top)
    .cubic(mx + (x1 - mx) * tangentShare, top - b.top, along(x1, -3 * e.tr, mx), top, x1 - e.tr, top)
    .quad(x1, top, x1 + f.tr, top + f.tr)
    .line(right - f.tr, y0 - f.tr)
    .quad(right, y0, right, y0 + e.tr)
    .cubic(right, along(y0, 3 * e.tr, my), right + b.right, my - (my - y0) * tangentShare, right + b.right, my)
    .cubic(right + b.right, my + (y1 - my) * tangentShare, right, along(y1, -3 * e.br, my), right, y1 - e.br)
    .quad(right, y1, right - f.br, y1 + f.br)
    .line(xb1 + f.br, bottom - f.br)
    .quad(xb1, bottom, xb1 - e.br, bottom)
    .cubic(along(xb1, -3 * e.br, mx), bottom, mx + (xb1 - mx) * tangentShare, bottom + b.bottom, mx, bottom + b.bottom)
    .cubic(mx - (mx - xb0) * tangentShare, bottom + b.bottom, along(xb0, 3 * e.bl, mx), bottom, xb0 + e.bl, bottom)
    .quad(xb0, bottom, xb0 - f.bl, bottom - f.bl)
    .line(left + f.bl, yl1 + f.bl)
    .quad(left, yl1, left, yl1 - e.bl)
    .cubic(left, along(yl1, -3 * e.bl, my), left - b.left, my + (yl1 - my) * tangentShare, left - b.left, my)
    .cubic(left - b.left, my - (my - yl0) * tangentShare, left, along(yl0, 3 * e.tl, my), left, yl0 + e.tl)
    .quad(left, yl0, left + f.tl, yl0 - f.tl)
    .line(x0 - f.tl, top + f.tl)
    .quad(x0, top, x0 + e.tl, top)
    .close();
  return p.text();
}

// each cut shortens so a stroke's band stays even around the chamfer
export function inset(box, cuts, width, round = false) {
  const c = corners(cuts);
  const shrink = round ? width : width * (2 - Math.SQRT2);
  return {
    box: {left: box.left + width, top: box.top + width, right: box.right - width, bottom: box.bottom - width},
    cuts: {
      tl: Math.max(0, c.tl - shrink), tr: Math.max(0, c.tr - shrink),
      br: Math.max(0, c.br - shrink), bl: Math.max(0, c.bl - shrink),
    },
  };
}

// m is eased progress, 0 on the opener and 1 as the card
export function morph(from, to, m, bowPx) {
  const soften = 4 * m * (1 - m);
  return {
    left: mix(from.left, to.left, m),
    top: mix(from.top, to.top, m),
    right: mix(from.right, to.right, m),
    bottom: mix(from.bottom, to.bottom, m),
    cut: mix(from.cut, to.cut, m) * (1 - 0.6 * soften),
    bow: bowPx * soften,
    soften,
  };
}

export function revealed(m, start) {
  return clamp((m - start) / 0.2, 0, 1);
}

export function openerShown(m) {
  return 1 - clamp(m * 4.75, 0, 1);
}

// a reversal keeps its bow for a moment before it curls the other way
export function bendAt(eased, fromBend, direction) {
  if (fromBend === direction || eased >= 0.24) return direction;
  return mix(fromBend, direction, eased / 0.24);
}

function bowOf(reveal, bend) {
  return 4 * reveal * (1 - reveal) * bend;
}

// `side` is 'left' or 'right', r the reveal, b the bend, and the seam stays straight
export function drawer(w, h, r, b, cut, crest, side) {
  const bow = bowOf(r, b);
  const c = Math.min(cut, 0.5 * Math.min(w, h) * r);
  const lip = w * (1 - r);
  const run = lip + c;
  // the closing arc runs into the cut; at rest these are the outline's own shoulders
  const curl = Math.max(0, -bow);
  const e = c * mix(restEdge, 0.72, curl), f = c * mix(restFace, 0.72, curl);
  const crestX = clamp(lip - crest * bow, 0, w - 0.24 * w * r);
  const near = c + e, far = h - near;
  const tangent = h / 2 - 0.52 * (h / 2 - near);
  const turn = c * restEdge, face = c * restFace;
  return pathOf(side === 'left' ? (x, y) => [w - x, y] : null)
    .move(run + turn, 0).line(w, 0).line(w, h).line(run + turn, h)
    .quad(run, h, run - face, h - face).line(lip + f, h - c + f).quad(lip, h - c, lip, far)
    .cubic(lip, h - tangent, crestX, h - tangent, crestX, h / 2)
    .cubic(crestX, tangent, lip, tangent, lip, near)
    .quad(lip, c, lip + f, c - f).line(run - face, face).quad(run, 0, run + turn, 0)
    .close().text();
}

export function drawerShown(w, r, b, crest) {
  const bow = bowOf(r, b);
  const lip = w * (1 - r);
  return w - Math.max(lip, clamp(lip - crest * bow, 0, w));
}

// `edge` is the free edge: "bottom", "top", "right" or "left" of the trigger
export function dropdown(w, h, r, b, cut, crest, edge) {
  const vertical = edge === 'bottom' || edge === 'top';
  const span = vertical ? w : h;
  const length = vertical ? h : w;
  const bow = bowOf(r, b);
  const c = cut * r;
  const side = 0.19 * span * (1 - r) * (1 - r);
  const across = span - side;
  const reach = length * r;
  const crestAt = clamp(reach + crest * bow, reach * 0.24, length);
  const curl = Math.max(0, -bow);
  const e = c * mix(restEdge, 0.72, curl), f = c * mix(restFace, 0.72, curl);
  const turn = c * restEdge, face = c * restFace;
  const near = side + c + e, far = span - near;
  const tangent = span / 2 - 0.52 * (span / 2 - near);
  let map;
  if (edge === 'top')
    map = (x, y) => [x, h - y];
  else if (edge === 'right')
    map = (x, y) => [y, x];
  else if (edge === 'left')
    map = (x, y) => [w - y, x];
  return pathOf(map)
    .move(side + c + turn, 0).line(across - c - turn, 0).quad(across - c, 0, across - c + face, face)
    .line(across - face, c - face).quad(across, c, across, c + turn)
    .line(across, Math.max(c + turn, reach - c - turn)).quad(across, reach - c, across - face, reach - c + face)
    .line(across - c + f, reach - f)
    .quad(across - c, reach, far, reach)
    .cubic(span - tangent, reach, span - tangent, crestAt, span / 2, crestAt)
    .cubic(tangent, crestAt, tangent, reach, near, reach)
    .quad(side + c, reach, side + c - f, reach - f)
    .line(side + face, reach - c + face).quad(side, reach - c, side, Math.max(c + turn, reach - c - turn))
    .line(side, c + turn).quad(side, c, side + face, c - face)
    .line(side + c - face, face).quad(side + c, 0, side + c + turn, 0)
    .close().text();
}

export function dropdownShown(length, r, b, crest) {
  const reach = length * r;
  return Math.max(0, Math.min(reach, clamp(reach + crest * bowOf(r, b), reach * 0.24, length)));
}

// `hidden` 0..1 is how much is still below the top edge, `bow` a share of the height
export function swell(w, h, cut, hidden, bow) {
  const c = clamp(cut, 0, Math.min(w, h) / 2);
  const y = clamp(hidden, 0, 1) * h;
  const p = pathOf();
  const e = c * restEdge, f = c * restFace;
  if (y >= c) {
    p.move(0, y).quad(w / 2, y - bow * h, w, y);
  } else {
    // the top turns come in with the last of the rise
    const k = 1 - y / Math.max(c, 0.001), te = e * k, tf = f * k;
    p.move(c - y + te, y).quad(w / 2, y - bow * h, w - (c - y) - te, y)
      .quad(w - (c - y), y, w - (c - y) + tf, y + tf).line(w - tf, c - tf).quad(w, c, w, c + te);
  }
  p.line(w, h - c - e).quad(w, h - c, w - f, h - c + f).line(w - c + f, h - f).quad(w - c, h, w - c - e, h)
    .line(c + e, h).quad(c, h, c - f, h - f).line(f, h - c + f).quad(0, h - c, 0, h - c - e);
  if (y < c) {
    const k = 1 - y / Math.max(c, 0.001), te = e * k, tf = f * k;
    p.line(0, c + te).quad(0, c, tf, c - tf).line(c - y - tf, y + tf).quad(c - y, y, c - y + te, y);
  }
  return p.close().text();
}

// keyframes 0, .45, .72 and 1 from the study
export function swellIn(t, rise, overshoot) {
  const shown = t < 0.72 ? chisel(t / 0.72) : 1;
  const bow = t < 0.45 ? chisel(t / 0.45) : 1 - chisel((t - 0.45) / 0.55);
  const lift = t < 0.72 ? mix(rise, -overshoot, chisel(t / 0.72)) : mix(-overshoot, 0, chisel((t - 0.72) / 0.28));
  return {hidden: 1 - shown, bow, rise: lift};
}

export function swellOut(t, rise) {
  const eased = curve([0.55, 0.02, 0.72, 0.55])(t);
  return {hidden: eased, bow: -4 * eased * (1 - eased), rise: rise * eased};
}

const glideEases = [bezier(0.24, 0, 0.3, 1), bezier(0.36, 0.03, 0.33, 1), bezier(0.15, 0.72, 0.34, 1), bezier(0.22, 0, 0.36, 1)];

// `from` is what is painted now, `to` is read live so a place that moves is still met
export function glideFrames(from, to) {
  const distance = to.start - from.start;
  const travel = Math.abs(distance);
  if (travel < 1) {
    return [
      {offset: 0, a: from.start, b: from.end, cross: from.cross, liquid: from.liquid, ease: null},
      {offset: 1, a: to.start, b: to.end, cross: 1, liquid: 0},
    ];
  }
  const down = distance > 0;
  const sign = down ? 1 : -1;
  const lead = down ? from.end : from.start;
  const tail = down ? from.start : from.end;
  const landing = down ? to.end : to.start;
  const trailing = down ? to.start : to.end;
  return [
    {offset: 0, a: lead, b: tail, cross: from.cross, liquid: from.liquid, ease: glideEases[0]},
    {offset: 0.28, a: lead + (landing - lead) * Math.min(0.82, 48 / travel), b: tail + 2 * sign, cross: 0.95, liquid: 1, ease: glideEases[1]},
    {offset: 0.62, a: landing, b: trailing - sign * Math.min(24, travel * 0.45), cross: 0.97, liquid: 0.68, ease: glideEases[2]},
    {offset: 0.84, a: landing, b: trailing + sign * 5, cross: 1, liquid: 0.22, ease: glideEases[3]},
    {offset: 1, a: landing, b: trailing, cross: 1, liquid: 0},
  ];
}

export function glideAt(from, to, t) {
  const frames = glideFrames(from, to);
  const time = clamp(t, 0, 1);
  let i = 0;
  while (i < frames.length - 2 && time > frames[i + 1].offset) ++i;
  const a = frames[i], b = frames[i + 1];
  const local = (time - a.offset) / (b.offset - a.offset);
  const e = a.ease ? a.ease(local) : local;
  const first = mix(a.a, b.a, e), second = mix(a.b, b.b, e);
  return {
    start: Math.min(first, second),
    end: Math.max(first, second),
    cross: mix(a.cross, b.cross, e),
    liquid: mix(a.liquid, b.liquid, e),
  };
}

export function glideDuration(distance, base, longest) {
  return Math.min(longest, base + Math.abs(distance) * 0.7);
}

export function liquidLook(liquid, crossLength, cut, insetPx, bowPx) {
  const amount = clamp(liquid, 0, 1);
  return {
    inset: Math.min(insetPx, crossLength * 0.12) * amount,
    cut: cut * (1 - 0.5 * amount),
    bow: bowPx * amount,
    soften: amount,
  };
}

// `wakeX` and `energy` are 0..1, `direction` is the way the value went
export function wake(w, h, track, wakeX, energy, direction, reach, swellPx, round = false) {
  const mid = h / 2, half = track / 2;
  const top = mid - half, bottom = mid + half;
  const end = round ? Math.max(0, Math.min(half, w / 2)) : Math.max(0, Math.min(half - 1, w / 2));
  const p = pathOf().move(end, top);
  const swelling = energy > 0;
  let crestX = 0, from = 0, to = 0, a = 0, b = 0, up = top, down = bottom;
  if (swelling) {
    const pad = Math.min(10, w / 4);
    crestX = clamp(pad + wakeX * (w - 2 * pad), 0, w);
    const behind = Math.min(reach, w * 0.38), ahead = behind * 0.42;
    from = Math.max(0, crestX - (direction > 0 ? behind : ahead));
    to = Math.min(w, crestX + (direction > 0 ? ahead : behind));
    a = (from + crestX) / 2;
    b = (to + crestX) / 2;
    up = top - swellPx * energy;
    down = bottom + swellPx * energy;
    p.line(Math.max(end, from), top)
      .cubic(Math.max(end, a), top, crestX, up, crestX, up)
      .cubic(crestX, up, b, top, Math.min(w - end, to), top);
  }
  p.line(w - end, top);
  if (round) {
    p.cubic(w - end + roundHandle * end, top, w, mid - roundHandle * end, w, mid)
      .cubic(w, mid + roundHandle * end, w - end + roundHandle * end, bottom, w - end, bottom);
  } else {
    p.line(w, mid - 1).line(w, mid + 1).line(w - end, bottom);
  }
  if (swelling) {
    p.line(Math.min(w - end, to), bottom)
      .cubic(b, bottom, crestX, down, crestX, down)
      .cubic(crestX, down, a, bottom, Math.max(end, from), bottom);
  }
  p.line(end, bottom);
  if (round) {
    p.cubic(end - roundHandle * end, bottom, 0, mid + roundHandle * end, 0, mid)
      .cubic(0, mid - roundHandle * end, end - roundHandle * end, top, end, top);
  } else {
    p.line(0, mid + 1).line(0, mid - 1);
  }
  return p.close().text();
}

// time based, so the wake settles alike at any refresh rate
export function wakeStep(state, target, dt, follow, settle) {
  const crest = state.x + (target - state.x) * (1 - Math.exp(-dt / follow));
  const energy = state.energy * Math.exp(-dt / settle);
  const resting = energy < 0.008 && Math.abs(crest - target) < 0.001;
  return {x: resting ? target : crest, energy: resting ? 0 : energy, resting};
}

// `flex` 0..1 pulls the front shoulders in; a round design gets half circles and no flex
export function blade(width, height, flex, round = false) {
  const mid = height / 2;
  if (round) {
    const r = Math.max(0, Math.min(mid, width / 2));
    return pathOf()
      .move(r, 0).line(width - r, 0)
      .cubic(width - r + roundHandle * r, 0, width, mid - roundHandle * r, width, mid)
      .cubic(width, mid + roundHandle * r, width - r + roundHandle * r, height, width - r, height)
      .line(r, height)
      .cubic(r - roundHandle * r, height, 0, mid + roundHandle * r, 0, mid)
      .cubic(0, mid - roundHandle * r, r - roundHandle * r, 0, r, 0)
      .close().text();
  }
  const endHalf = height * 0.1;
  const depth = mid - endHalf;
  const cut = Math.max(0, Math.min(depth, width / 2));
  const shoulder = width - cut;
  const waist = Math.max(cut, shoulder - 1.5 * height * flex);
  const sag = 0.25 * height * flex;
  return pathOf()
    .move(0, mid - endHalf).line(cut, 0).line(waist, 0)
    .quad(shoulder, sag, shoulder, 0)
    .line(width, mid - endHalf).line(width, mid + endHalf).line(shoulder, height)
    .quad(shoulder, height - sag, waist, height)
    .line(cut, height).line(0, mid + endHalf)
    .close().text();
}

// eases out, so it never passes the value
export function bladeAt(from, to, t) {
  const time = clamp(t, 0, 1);
  return {value: mix(from, to, 1 - Math.pow(1 - time, 3)), flex: Math.sin(Math.PI * time)};
}

// shares of the box, from the study's keyframes
const sealFrames = [
  {offset: 0, turn: 0, points: [0.2, 0, 0.8, 0, 1, 0.2, 1, 0.8, 0.8, 1, 0.2, 1, 0, 0.8, 0, 0.2]},
  {offset: 0.34, turn: 45, points: [0.42, 0.03, 0.78, 0.07, 0.95, 0.42, 0.97, 0.78, 0.58, 0.97, 0.22, 0.93, 0.05, 0.58, 0.03, 0.22]},
  {offset: 0.68, turn: 135, points: [0.12, 0.09, 0.69, 0, 1, 0.27, 0.91, 0.6, 0.86, 0.91, 0.31, 1, 0, 0.73, 0.09, 0.4]},
  {offset: 1, turn: 180, points: [0.2, 0, 0.8, 0, 1, 0.2, 1, 0.8, 0.8, 1, 0.2, 1, 0, 0.8, 0, 0.2]},
];
const lobeFrames = [
  {offset: 0, turn: 0, sx: 1, sy: 1},
  {offset: 0.36, turn: 80, sx: 0.8, sy: 1.45},
  {offset: 0.7, turn: 135, sx: 1.3, sy: 0.88},
  {offset: 1, turn: 180, sx: 1, sy: 1},
];

function framed(frames, t, ease) {
  const time = clamp(t, 0, 1);
  let i = 0;
  while (i < frames.length - 2 && time > frames[i + 1].offset) ++i;
  const a = frames[i], b = frames[i + 1];
  return {a, b, e: ease((time - a.offset) / (b.offset - a.offset))};
}

// `turn` is in degrees and turns the whole box
export function seal(t, size) {
  const step = framed(sealFrames, t, chisel);
  const box = [];
  for (let i = 0; i < 16; i += 2) {
    box.push([mix(step.a.points[i], step.b.points[i], step.e) * size,
      mix(step.a.points[i + 1], step.b.points[i + 1], step.e) * size]);
  }
  const lobeStep = framed(lobeFrames, t, easeInOut);
  const turn = mix(lobeStep.a.turn, lobeStep.b.turn, lobeStep.e) * Math.PI / 180;
  const sx = mix(lobeStep.a.sx, lobeStep.b.sx, lobeStep.e);
  const sy = mix(lobeStep.a.sy, lobeStep.b.sy, lobeStep.e);
  const lobe = [];
  const centre = size / 2, rx = 0.6 * size * sx, ry = 0.38 * size * sy;
  for (let i = 0; i < 40; ++i) {
    const angle = i / 40 * 2 * Math.PI;
    const ex = Math.cos(angle) * rx, ey = Math.sin(angle) * ry;
    lobe.push([centre + ex * Math.cos(turn) - ey * Math.sin(turn), centre + ex * Math.sin(turn) + ey * Math.cos(turn)]);
  }
  return {
    turn: mix(step.a.turn, step.b.turn, step.e),
    outline: polygon(box),
    lobe: polygon(clipped(box, lobe)),
  };
}

// for reduced motion and work that has ended
export function stillSeal(size) {
  const box = [], inner = [], inside = size * 0.225, small = size - 2 * inside;
  const points = sealFrames[0].points;
  for (let i = 0; i < 16; i += 2) {
    box.push([points[i] * size, points[i + 1] * size]);
    inner.push([inside + points[i] * small, inside + points[i + 1] * small]);
  }
  return {turn: 0, outline: polygon(box), lobe: polygon(inner)};
}

function polygon(points) {
  if (points.length < 3) return '';
  const p = pathOf().move(points[0][0], points[0][1]);
  for (let i = 1; i < points.length; ++i) p.line(points[i][0], points[i][1]);
  return p.close().text();
}

// Sutherland-Hodgman: the subject may be concave, the clip must be convex
export function clipped(subject, convex) {
  let output = subject;
  const area = signedArea(convex);
  for (let i = 0; i < convex.length && output.length > 0; ++i) {
    const a = convex[i], b = convex[(i + 1) % convex.length];
    const inside = q => ((b[0] - a[0]) * (q[1] - a[1]) - (b[1] - a[1]) * (q[0] - a[0])) * area >= 0;
    const cross = (p, q) => {
      const dx = q[0] - p[0], dy = q[1] - p[1];
      const ex = b[0] - a[0], ey = b[1] - a[1];
      const denominator = dx * ey - dy * ex;
      const s = denominator === 0 ? 0 : ((a[0] - p[0]) * ey - (a[1] - p[1]) * ex) / denominator;
      return [p[0] + dx * s, p[1] + dy * s];
    };
    const input = output;
    output = [];
    for (let j = 0; j < input.length; ++j) {
      const current = input[j], previous = input[(j + input.length - 1) % input.length];
      if (inside(current)) {
        if (!inside(previous)) output.push(cross(previous, current));
        output.push(current);
      } else if (inside(previous)) {
        output.push(cross(previous, current));
      }
    }
  }
  return output;
}

function signedArea(points) {
  let sum = 0;
  for (let i = 0; i < points.length; ++i) {
    const a = points[i], b = points[(i + 1) % points.length];
    sum += a[0] * b[1] - b[0] * a[1];
  }
  return sum / 2;
}

// a path() for clip-path, moved by `dx` and `dy` into the box that paints it
export function clipPath(path, dx = 0, dy = 0, rule = '') {
  const moved = dx || dy ? path.replace(/(-?\d+(?:\.\d+)?) (-?\d+(?:\.\d+)?)/g, (_, x, y) => `${number(Number(x) + dx)} ${number(Number(y) + dy)}`) : path;
  return `path(${rule ? `${rule}, ` : ''}"${moved}")`;
}

export const curves = Object.freeze({
  open: curve(tokens.motion.curveOpen),
  close: curve(tokens.motion.curveClose),
  morph: curve(tokens.motion.curveMorph),
  chisel,
});

// the document or a host up the shadow tree may ask for still motion
export function reducedMotion(element) {
  for (let node = element; node; node = node.getRootNode?.().host) {
    if (node.closest?.('[data-l-reduce]')) return true;
  }
  return Boolean(element?.ownerDocument?.defaultView?.matchMedia?.('(prefers-reduced-motion: reduce)').matches);
}

// One timeline per motion. It is a Web Animation, so it runs on frame time at any refresh rate
// and a test can hold it with pause() and currentTime; frames are asked for only while it runs
export function timeline(element, {duration, id = 'lithic-motion', rate = 1, reverse = false, frame, done}) {
  const view = element.ownerDocument.defaultView;
  const span = Math.max(1, duration);
  const animation = element.animate(null, {duration: span, id, fill: 'both'});
  animation.playbackRate = rate;
  // a run that starts at its end plays the same timeline backwards
  if (reverse) {
    animation.currentTime = span;
    animation.reverse();
  }
  let handle = 0;
  let live = true;
  const progress = () => clamp((animation.currentTime ?? 0) / span, 0, 1);
  const tick = () => {
    handle = 0;
    if (!live) return;
    const t = progress();
    frame(t);
    if (animation.playState === 'finished') {
      stop();
      done?.(t);
      return;
    }
    handle = view.requestAnimationFrame(tick);
  };
  function stop() {
    live = false;
    if (handle) view.cancelAnimationFrame(handle);
    handle = 0;
    animation.cancel();
  }
  frame(progress());
  handle = view.requestAnimationFrame(tick);
  return {
    animation,
    stop,
    progress,
    get running() { return live; },
    reverse() {
      if (!live) return;
      animation.reverse();
    },
  };
}

// A selection plane that glides between places: the front pulls loose and lands first, the tail
// catches up, and at rest it is exactly the cut plane. `place` takes a box in the coordinates of the
// mark's offset parent; a new key glides, the same key follows its place. `part` names its corner in
// the style, or `cut` gives one
export function liquidMark(element, {vertical = true, cut = null, part = 'row', slides = false, rate = () => 1, reduced = () => reducedMotion(element), paint = null} = {}) {
  let restKey;
  let placed = false;
  let target = null;
  let from = null;
  let run = null;
  const shown = {start: 0, end: 0, cross: 1, liquid: 0};
  element.classList.add('l-cut');

  const axis = box => vertical
    ? {start: box.y, end: box.y + box.height, crossStart: box.x, crossLength: box.width}
    : {start: box.x, end: box.x + box.width, crossStart: box.y, crossLength: box.height};

  function draw() {
    const place = axis(target);
    const crossShown = place.crossLength * shown.cross;
    const length = Math.max(0, shown.end - shown.start);
    const box = vertical
      ? {x: place.crossStart, y: shown.start, width: crossShown, height: length}
      : {x: shown.start, y: place.crossStart, width: length, height: crossShown};
    const style = element.style;
    style.left = `${box.x}px`;
    style.top = `${box.y}px`;
    style.width = `${box.width}px`;
    style.height = `${box.height}px`;
    style.transform = 'none';
    if (shown.liquid > 0.001) {
      const look = liquidLook(shown.liquid, place.crossLength, cut ?? styleOf(element).corner[part], tokens.size.liquidInset, tokens.size.liquidBow);
      const pad = tokens.size.liquidBow + 1;
      const local = vertical
        ? {left: look.inset, top: 0, right: box.width - look.inset, bottom: box.height}
        : {left: 0, top: look.inset, right: box.width, bottom: box.height - look.inset};
      style.setProperty('--l-shape-pad', `${pad}px`);
      style.setProperty('--l-shape', clipPath(outline(local, look.cut, look.bow, look.soften), pad, pad));
      element.setAttribute('data-l-shape', '');
    } else {
      rest();
    }
    paint?.(box);
  }

  function rest() {
    element.removeAttribute('data-l-shape');
    element.style.removeProperty('--l-shape');
    element.style.removeProperty('--l-shape-pad');
  }

  // The other styles never run a mark over the parts between: it slides there whole, or it opens
  // at its new place while the old one fades, as the style's file says.
  const ends = {};
  function change(style, animate) {
    const old = {left: element.offsetLeft, top: element.offsetTop, width: element.offsetWidth, height: element.offsetHeight};
    settle();
    const [start, length] = vertical ? ['top', 'height'] : ['left', 'width'];
    const box = {left: target.x, top: target.y, width: target.width, height: target.height};
    if (slides && style.spring.move[1] > 0) {
      for (const side of [start, length]) {
        ends[side] ??= new SpringTo(element, {spring: style.spring.move, css: x => ({[side]: `${side === length ? Math.max(0, x) : x}px`}), from: box[side]});
        ends[side].to(box[side], !animate);
      }
      return;
    }
    if (!animate || !element.animate) return;
    if (slides) {
      const frame = side => side[start] === undefined ? {} : {[start]: `${side[start]}px`, [length]: `${side[length]}px`};
      element.animate([frame(old), frame(box)], {duration: style.motion.spatial, easing: `cubic-bezier(${style.motion.curveMove})`});
      return;
    }
    const timing = {duration: style.motion.select, easing: `cubic-bezier(${style.motion.curveTint})`};
    const left = element.cloneNode(true);
    Object.assign(left.style, Object.fromEntries(Object.entries(old).map(([side, value]) => [side, `${value}px`])));
    left.setAttribute('aria-hidden', 'true');
    element.after(left);
    left.animate({opacity: [1, 0, 0]}, timing).finished.finally(() => left.remove());
    element.animate({opacity: [0, 1, 1]}, timing);
    if (style.look.mark === 'grow') {
      element.animate({scale: ['0.4 1', '1 1']}, {duration: style.motion.select, easing: `cubic-bezier(${style.motion.curveMove})`});
    }
  }

  function settle() {
    run?.stop();
    run = null;
    if (!target) return;
    const place = axis(target);
    Object.assign(shown, {start: place.start, end: place.end, cross: 1, liquid: 0});
    draw();
  }

  function frame(t) {
    const place = axis(target);
    Object.assign(shown, glideAt(from, {start: place.start, end: place.end}, t));
    draw();
  }

  return {
    element,
    get moving() { return Boolean(run?.running); },
    place(box, key, {animate = true} = {}) {
      if (!box) return;
      target = {x: box.x, y: box.y, width: box.width, height: box.height};
      const place = axis(target);
      const fresh = key !== restKey;
      restKey = key;
      const style = styleOf(element);
      if (style.look.mark !== 'liquid') {
        const moves = placed && fresh && animate && place.end > place.start && !reduced();
        placed = place.end > place.start;
        if (moves || !Object.values(ends).some(end => end.run)) change(style, moves);
        return;
      }
      if (!placed || !animate || !(place.end > place.start) || reduced()) {
        placed = place.end > place.start;
        settle();
        return;
      }
      if (!fresh) {
        if (!run?.running) settle();
        return;
      }
      run?.stop();
      from = {...shown};
      run = timeline(element, {
        id: 'lithic-glide',
        duration: glideDuration(place.start - from.start, tokens.motion.glide, tokens.motion.glideMax),
        rate: rate(),
        frame,
        done: () => {
          run = null;
          settle();
        },
      });
    },
    settle,
    pace() {
      if (run?.running) run.animation.updatePlaybackRate(rate());
    },
  };
}
