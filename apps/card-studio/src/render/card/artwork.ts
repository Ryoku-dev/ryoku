// TradingCard, LiveDesign, ArtLayers, DesignEffects and CardFigure at
// 1f47947a0. Live planes and baked pictures share the same composite.
import * as Shimmer from "@hub/components/about/Shimmer.js";
import * as Studio from "@hub/studio/editor/Studio.js";
import type { Texture, WebGLRenderTarget } from "three";
import type { Hero } from "../../shared/api/card.ts";
import type { CardState, CardVideo, PlaneName, PlaneRenderer, Rect, RenderContext } from "../core/types.ts";
import { alpha, label, mix } from "./drawing.ts";
import type { Face } from "./face.ts";
import { art, card, centred, cover, designOf, packOf, planeBox, planeRect, rect, recordPicture, stickerOf, windowBox } from "./geometry.ts";
import { COVER, FACE, FIGURE, packUrl, type Images } from "./images.ts";
import type { Painter } from "./painter.ts";

export const blend = (mode: string) => mode === "screen" ? 1 : mode === "add" ? 2 : 0;
function aspect(texture: Texture) {
  const image = texture.image as HTMLVideoElement;
  return (image.videoWidth || image.width) / (image.videoHeight || image.height);
}
function cropTo(box: Rect, drawn: Rect) {
  return rect((box.x - drawn.x) / drawn.width, (box.y - drawn.y) / drawn.height,
    box.width / drawn.width, box.height / drawn.height);
}

export function artwork(ctx: RenderContext, g: Painter, images: Images, planes: PlaneRenderer,
  state: CardState, f: Face, seed: number) {
  const { source, tilt, seconds, capturing, playing } = state;
  const project = designOf(source), pack = packOf(state);
  const spec = pack?.spec.card, free = !!stickerOf(source);
  const effects = spec?.effects ?? project?.card.effects ?? [];
  const at = capturing ? seconds : playing ? -1 : 0;
  const shift = [tilt.x, tilt.y];
  const clock = playing || capturing ? seconds : 0;
  const c = ctx.colors;
  const fromPack = (path?: string) => pack && path ? images.get(packUrl(pack.base, path, pack.revision), at, FACE) : null;
  const live = new Map<PlaneName, Texture | null>();

  function plane(name: PlaneName) {
    if (source.kind !== "design" || !project?.layers.some(l => l.visible && l.plane === name)) return null;
    if (!live.has(name)) {
      const size = Studio.TABLE[name].baked, box = planeBox(state, name);
      const scale = Math.min(1, Math.max(box.width * g.pixels.x / card.width / size.width, box.height * g.pixels.y / card.height / size.height));
      live.set(name, planes.plane(project, source.projectId, name, seconds,
        Math.max(1, Math.round(size.width * scale)), Math.max(1, Math.round(size.height * scale))));
    }
    return live.get(name) ?? null;
  }

  function layer(out: WebGLRenderTarget, name: "background" | "frame") {
    const texture = plane(name) ?? fromPack(spec?.[name]);
    if (!texture) return;
    const box = planeBox(state, name), size = Studio.TABLE[name].baked;
    const drawn = planeRect(state, name, project ? size.width / size.height : aspect(texture), 0);
    g.draw(texture, out, box, cropTo(box, drawn));
  }

  function composite(out: WebGLRenderTarget) {
    const box = free ? card : art;
    const layers: { image: Texture; aspect: number; depth: number; blend: number }[] = [];
    for (const name of ["art0", "art1", "art2", "art3"] as const) {
      const image = plane(name);
      if (!image) continue;
      const info = project?.planes?.[name];
      layers.push({ image, aspect: 1120 / 780, depth: info?.depth || 0, blend: blend(info?.blend || "") });
    }
    if (!free && !layers.length && project) {
      const mark = plane("emblem");
      if (mark) {
        const target = g.target("emblemArt", 1120, 780);
        g.draw(mark, target, rect(304, 134, 512), undefined, { extent: rect(0, 0, 1120, 780) });
        layers.push({ image: target.texture, aspect: 1120 / 780, depth: 0, blend: 0 });
      }
    }
    for (const item of spec?.art ?? []) {
      const image = fromPack(item.image);
      if (image) layers.push({ image, aspect: aspect(image), depth: item.depth, blend: blend(item.blend) });
    }
    const word = free ? "" : (spec?.words ?? project?.card.words)?.epithet?.toUpperCase() || "";
    const lettering = g.canvas("inscription", word + f.ink, box, p => {
      if (!word) return;
      p.font = "900 110px Geologica";
      const size = Math.max(30, Math.min(110, 110 * (box.width - 28) / p.measureText(word).width));
      label(p, word, box.x + box.width / 2, box.y + 16 + size * .59, size, alpha(f.ink, .12), box.width - 28, 900, "center");
    });
    const glitch = effects.find(e => e.id === "glitch");
    const first = layers[0]?.image;
    if (first && g.pass("design-art", out, box, {
      source0: first, source1: layers[1]?.image ?? first, source2: layers[2]?.image ?? first, source3: layers[3]?.image ?? first,
      lettering, aspects: [0, 1, 2, 3].map(i => layers[i]?.aspect ?? 1), depths: [0, 1, 2, 3].map(i => layers[i]?.depth ?? 0),
      blends: [0, 1, 2, 3].map(i => layers[i]?.blend ?? 0), shift, aspect: box.width / box.height,
      count: layers.length, time: clock * (glitch?.speed ?? 0), glitch: playing || capturing ? glitch?.strength ?? 0 : 0,
    })) return;
    if (first) g.draw(first, out, box);
    if (word && (first || project?.layers.some(l => l.visible && l.plane.startsWith("art")))) g.draw(lettering, out, box);
    for (const item of layers.slice(1)) g.draw(item.image, out, box);
  }

  function designEffects(out: WebGLRenderTarget, box: Rect, borderOnly = false) {
    for (const effect of effects) {
      if ((effect.id === "diamond") !== borderOnly || effect.id === "glitch") continue;
      const tint = effect.color || f.accent, time = clock * effect.speed, opacity = effect.strength;
      switch (effect.id) {
        case "foil":
          g.pass("foil", out, box, { shift, opacity, c1: tint, c2: f.ink, c3: mix(tint, f.lapis, .5),
            c4: mix(tint, c.jade, .5), strength: .5, cut: 6, etch: .2 });
          break;
        case "diamond":
          g.pass("diamond", out, box, { shift, opacity, time, c1: tint, c2: mix(tint, f.ink, .25),
            c3: tint, c4: mix(tint, c.ground, .45), c5: f.ink, cut: 22, facet: 12 });
          break;
        case "sweep":
          g.pass("sweep", out, box, { shift, opacity: opacity * .45, tint,
            pos: clock > 0 ? Shimmer.at(time, seed, capturing) : -1, cut: 6 });
          break;
        default: {
          const mode = ["hexgrid", "circuit", "scan", "embers", "aurora"].indexOf(effect.id);
          if (mode < 0) continue;
          const emission = fromPack(spec?.glow) ?? g.canvas("blank", "black", rect(0, 0, 2), p => p.fillRect(0, 0, 2, 2), 1);
          g.pass("design-atmosphere", out, box, { shift, opacity, time, tint, mode, emission });
        }
      }
    }
  }

  function foil(out: WebGLRenderTarget, box: Rect, window: boolean) {
    if (f.design) return;
    const strength = window ? [0, .14, .28, .40, .52, .66, .75, .86, .96][f.level]
      : f.secret ? .42 : [0, 0, .03, .06, .10, .14, .18][f.level];
    if (strength) g.pass("foil", out, box, {
      shift, strength, c1: f.secret ? c.jasper : f.metal, c2: f.gold,
      c3: f.secret ? c.jade : f.metal, c4: f.secret ? f.lapis : c.jade, cut: window ? 6 : 14,
      etch: f.secret ? (window ? .6 : 1) : 0,
    });
  }

  function figure(out: WebGLRenderTarget) {
    const traded = source.kind === "print" ? source.entry : null;
    const hero: Hero = traded ? { kind: traded.hero.kind, source: traded.hero.source, style: "photo", focalY: .5 }
      : state.profile?.profile.hero ?? {};
    const media = state.profile?.media;
    const custom = hero.kind === "custom", gallery = hero.kind === "gallery";
    let url = "studio://hero/caracalla.png", moving = "";
    if (gallery) {
      const src = hero.source || "";
      if (!/^[a-z0-9_-]+(?:\.(?:gif|png))?$/.test(src)) return;
      url = "studio://hero/gallery/" + (src.includes(".") ? src : src + ".png");
    } else if (custom && traded) {
      // CardFigure.qml: a record's own picture and approved motion sit beside the card
      const { id, hero: h } = traded, record = recordPicture(traded);
      if (!/^[0-9a-f]{16}$/.test(id)) return;
      const still = id + (record && h.file?.endsWith("/" + id + "-record.png") ? "-record.png" : ".png");
      url = "studio://cards/" + still + (/^[0-9a-f]{12}$/.test(h.rev ?? "") ? "?v=" + h.rev : "");
      const ext = /\.(gif|webp)$/.exec(h.motionFile ?? "")?.[0], motion = id + "-approved-" + h.motionSha + ext;
      if (record && ext && /^[0-9a-f]{64}$/.test(h.motionSha ?? "") && h.motionFile!.endsWith("/" + motion) && (playing || capturing))
        moving = "studio://cards/" + motion + "?v=" + h.motionSha;
    } else if (custom) {
      if (!media?.poster) return;
      const motion = media.extension === "gif" || media.extension === "webp" ||
        (media.extension === "webm" && state.profile?.badge?.badge && !capturing);
      const rev = media.digest ? "?v=" + media.digest : "";
      url = "studio://hero/poster.png" + rev;
      if (motion && (playing || capturing)) moving = "studio://hero/current." + media.extension + rev;
    }
    // the URL keeps its first picture when fit changes, so a custom one always covers
    const cap = custom ? COVER : FIGURE;
    const poster = images.get(url, 0, cap);
    const texture = moving ? images.get(moving, at, cap) ?? poster : poster;
    if (!texture) return;
    const ink = ctx.dark ? c.fg : c.stone4 || c.fg;
    const ratio = aspect(texture);
    if (!custom) {
      const height = f.level >= 5 ? 420 : 382, width = Math.round(height * (gallery ? 900 / 1157 : 665 / 874));
      const w = Math.min(width, height * ratio), h = w / ratio;
      const box = rect(315 - w / 2, 504 - height + (height - h) * (gallery ? .5 : 1), w, h);
      const y = Math.max(windowBox.y, box.y);
      const clipped = rect(box.x, y, w, box.height - y + box.y);
      g.draw(texture, out, clipped, cropTo(clipped, box), { ink: gallery ? ink : undefined });
      return;
    }
    const frame = rect(33, 110, 564, 394), zoom = hero.zoom ?? 1;
    const width = frame.width * zoom, height = frame.height * zoom;
    const dest = rect((frame.width - width) * (hero.focalX ?? .5), (frame.height - height) * (hero.focalY ?? .4), width, height);
    const fit = Math.min(width, height * ratio);
    const draw = hero.fit ? centred(dest, fit, fit / ratio) : cover(dest, ratio);
    const adjusted = g.target("figure", Math.ceil(g.pixels.x * frame.width / 630), Math.ceil(g.pixels.y * frame.height / 880));
    g.draw(texture, adjusted, hero.fit ? draw : dest, hero.fit ? undefined : cropTo(dest, draw), {
      extent: frame, adjust: [hero.brightness || 0, hero.contrast || 0, hero.style === "mono" ? -1 : hero.saturation || 0],
    });
    const src = adjusted.texture;
    if ((hero.style || "dither") === "dither" && g.pass("plate", out, frame, {
      src, ink, accent: ink, srcSize: [frame.width, frame.height], dotScale: hero.dither ?? 1,
      develop: 1, scan: 0, band: 0, invert: Number(!!hero.invert),
    }, src)) return;
    g.draw(src, out, frame);
  }
  // TradingCard.qml at 9b751b474: a portrait cover fills the card. Any other keeps its whole frame over
  // a wash of itself, decoded at 12 pixels across its short side, cropped to the card and drawn at .46
  function videoFrame(out: WebGLRenderTarget, video: CardVideo) {
    const frame = images.get(video.cover, -1, FACE);
    if (!frame) return;
    const ratio = video.width / video.height, shape = aspect(frame);
    if (ratio > .5 && ratio < .9) return g.draw(frame, out, card, cropTo(card, cover(card, shape)));
    const wash = g.target("wash", Math.round(12 * Math.max(1, shape)), Math.round(12 / Math.min(1, shape)));
    g.draw(frame, wash);
    g.draw(wash.texture, out, card, cropTo(card, cover(card, shape)), { opacity: .46 });
    g.draw(frame, out, centred(card, Math.min(630, 880 * shape), Math.min(880, 630 / shape)));
  }
  return {
    layer, composite, designEffects, foil, figure, videoFrame, clock, shift,
    mark: () => plane("emblem") ?? fromPack(pack?.spec.badge.emblem),
  };
}
