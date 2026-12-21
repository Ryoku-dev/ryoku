// TradingCard.qml at 1f47947a0. Composite the world and artwork before
// SceneLens. The reverse, pin, sticker and rulers stay outside that pass.
import * as Shimmer from "@hub/components/about/Shimmer.js";
import type { WebGLRenderTarget } from "three";
import { tr } from "../../shared/i18n.ts";
import type { CardModule, CardState } from "../core/types.ts";
import { artwork } from "./artwork.ts";
import { alpha, label, mix, shape } from "./drawing.ts";
import { emblem } from "./emblem.ts";
import { beat, bottom, face, markBox, rulers, sparkles, tierMark, top, type Face } from "./face.ts";
import { art, BLEED, buildsWorld, card, centred, designOf, flipProgress, inset, packOf, pinBadge, pinBox, planeBox, planeRect, rect, sceneOf, seal, stickerOf } from "./geometry.ts";
import { FACE, images } from "./images.ts";
import { failure, moving } from "./moving.ts";
import { painter } from "./painter.ts";
import { reverse, sticker } from "./sticker.ts";
import { lens, worlds } from "./world.ts";
export { designOf, sceneOf, worldOf, worldShown } from "./geometry.ts";

export default {
  create(ctx, planes) {
    const g = painter(ctx), files = images(ctx), faces = moving(ctx), stage = worlds(ctx, g, files, planes);
    let seed: number | undefined;
    // the face's frame is not drawn yet, so a capture waits
    let waiting = false;
    let turn = 0, start = 0, to = 0, from = 0;
    let edition = "", live = 0, last = 0;

    function motion(input: CardState): CardState {
      const now = performance.now(), s = stickerOf(input.source);
      const target = s ? input.turn : 0;
      const reduced = ctx.reducedMotion;
      if (reduced || !s || (input.capturing && !input.editingPin) || (target !== 0 && target !== 1)) {
        turn = to = target;
      } else {
        if (target !== to) { start = now; from = turn; to = target; }
        if (turn !== to) {
          turn = from + (to - from) * flipProgress(now - start, ctx.motionScale);
          if (turn !== to) ctx.invalidate();
        }
      }
      // TradingCard's own clock runs on while the card plays, so a loop longer
      // than the host's timeline and the seal's 90 s turn never start over.
      // A design keeps the host's timeline, and a capture its exact moment.
      const source = input.source, running = input.playing && !reduced && !input.capturing;
      const id = source.kind === "print" ? source.entry.id + "/" + source.entry.printRev : source.kind;
      if (id !== edition) { edition = id; live = 0; }
      if (running && last) live += Math.min(100, now - last);
      last = running ? now : 0;
      const seconds = source.kind === "design" || input.capturing ? input.seconds : live / 1000;
      if (reduced && !input.capturing) return { ...input, turn, seconds, entrance: 1, playing: false, tilt: { x: 0, y: 0 } };
      return { ...input, turn, seconds };
    }

    function classic(out: WebGLRenderTarget, state: CardState, f: Face, a: ReturnType<typeof artwork>, seal: () => void) {
      const { style, colors } = ctx;
      const { clock, shift } = a;
      const key = JSON.stringify(f);
      const plate = planeBox(state, "background");
      g.draw(g.canvas("rim", key, card, p => {
        shape(p, card, 22, style, f.rim);
        if (f.level === 8 && !f.design) shape(p, inset(card, 6), 18, style, "", mix(f.gold, f.fg, .65), 2);
      }), out);
      if (f.secret && !f.design) g.pass("diamond", out, card, {
        c1: colors.jasper, c2: f.gold, c3: colors.jade, c4: f.lapis, c5: colors.sel, shift, time: clock, cut: 22, facet: 9,
      });
      a.designEffects(out, card, true);
      g.draw(g.canvas("plate", key, plate, p => {
        shape(p, plate, 14, style, f.plate, f.design ? f.accent : f.level >= 3 ? f.metal : alpha(f.fg, .2), f.level >= 3 ? 2 : 1);
      }), out, plate);
      a.layer(out, "background");
      a.foil(out, plate, false);
      a.layer(out, "frame");
      g.draw(g.canvas("top", key, card, p => top(p, ctx, f)), out);
      if (f.design) {
        a.composite(out);
        a.designEffects(out, art);
      } else {
        a.foil(out, art, true);
        g.draw(g.canvas("word", key, art, p => {
          label(p, f.epithet.toUpperCase(), 315, 199, 120, alpha(f.ink, .10), 100000, 900, "center");
        }), out, art);
        a.figure(out);
      }
      seal();
      g.draw(g.canvas("bottom", key, card, p => bottom(p, ctx, f)), out);
      // sprites, so a moving face uploads none of its rasters again
      const sparkleTime = !f.design && f.level >= 4 || f.secret ? clock : 0;
      g.draw(g.canvas("tier mark", key, markBox, p => tierMark(p, ctx, f)), out, centred(markBox, 28 * beat(f, sparkleTime, state.playing)));
      for (const s of sparkles(ctx, f, sparkleTime, state.playing)) {
        const spark = g.canvas("sparkle " + s.size, "", rect(0, 0, s.size * 2), p => label(p, "✦", s.size, s.size, s.size, "#ffffff", s.size * 2, 400, "center"));
        g.draw(spark, out, centred(rect(s.x, s.y, 0), s.size * 2), undefined, { ink: s.color, opacity: s.opacity, turn: s.turn });
      }
      if (f.secret && !f.design && (state.playing || state.capturing)) {
        const pos = Shimmer.at(clock, state.capturing ? 0 : seed!, state.capturing);
        if (pos > -.5) g.pass("sweep", out, card, { shift, tint: f.gold, pos, cut: 22, opacity: .45 });
      }
      if (f.code?.levels?.length) g.draw(g.canvas("rulers", key, card, p => rulers(p, f)), out);
    }

    function renderCard(state: CardState, out: WebGLRenderTarget, review: boolean): boolean {
      const { source, tilt, seconds, capturing } = state;
      waiting = false;
      const project = designOf(source), s = stickerOf(source), settings = sceneOf(source);
      const printed = source.kind === "print" && settings?.preset === "print" && !settings.loopMs && !settings.parallax;
      if (!settings?.preset || settings.preset === "print") stage.reset();
      if (review && (!settings?.preset || settings.preset === "print")) return false;
      if (source.kind === "still") {
        const image = files.get(source.url, -1, FACE);
        if (image) g.draw(image, out);
        return !!image;
      }
      if (!capturing && seed === undefined) seed = Math.random() * 100;
      const f = face(ctx, state);
      const a = artwork(ctx, g, files, planes, state, f, capturing ? 0 : seed!);
      const phase = project ? seconds / Math.max(1, project.loop) : 0;
      const back = !!s && state.turn >= .5;
      const badge = source.kind === "print" && !s
        ? !source.entry.printRev && source.entry.verified && source.entry.badgeCheck === "ok" ? source.entry.badge : null
        : pinBadge(state);
      const mount = s ? pinBox(state) : badge && !project?.face ? seal : null;
      // the classic face lays its seal over the window and under the words below it
      let sealed = false;
      function stamp() {
        sealed = true;
        if (!mount) return;
        const spec = source.kind === "print" && s ? { accent: settings?.pinAccent } : packOf(state)?.spec.badge ?? project?.card.badge ?? null;
        const custom = a.mark();
        const box = s ? mount : inset(mount, -18);
        const time = capturing ? 0 : live / 1000, spin = ctx.reducedMotion ? 0 : project ? phase : a.clock / 8;
        const key = JSON.stringify([badge?.role, spec, s, !!custom, f.accent, f.gloss, time, spin]);
        g.draw(g.canvas("emblem", key, box, p => {
          if (!s) { p.shadowColor = alpha(ctx.colors.ground, .8); p.shadowBlur = 12; p.shadowOffsetY = 5; }
          emblem(p, mount, ctx.style, badge, spec, s, !!custom, f.accent, f.gloss, time, spin);
        }, Math.min(2, 2 * g.pixels.x / card.width)), out, box);
        if (custom) g.draw(custom, out, planeBox(state, "emblem"));
      }
      if (back) {
        g.draw(g.canvas("back", JSON.stringify([s, f.accent]), card, p => reverse(p, ctx.style, s, f.accent)), out);
      } else if (project?.face) {
        g.draw(g.canvas("own", f.plate, card, p => shape(p, card, 22, ctx.style, f.plate)), out);
        // the plate, then the thumbnail, then the Hub's frames, all inside the card's corners
        if (source.kind === "design" && source.face !== undefined) {
          const mv = source.face && "url" in source.face ? source.face : null;
          const layer = faces.layer(mv, source.projectId ? `studio://project/${source.projectId}/thumb.png` : "", seconds);
          g.draw(g.canvas("face", layer.key, card, p => { shape(p, card, 22, ctx.style, ""); p.save(); p.clip(); layer.paint(p); p.restore(); }), out);
          waiting = !!mv && faces.pending(mv);
        }
      } else if (s || (source.kind === "print" && source.entry.printRev)) {
        const background = buildsWorld(source) ? stage.world(state) : null;
        if (review && !background) return false;
        if (review && background && project && (project.layers.some(l => l.visible && l.plane !== "emblem") || project.card.effects?.length)) {
          g.draw(background, out);
          return true;
        }
        const composite = g.target("scene");
        g.draw(g.canvas("ground", f.plate, card, p => { p.fillStyle = f.plate; p.fillRect(0, 0, 630, 880); }), composite);
        if (background) g.draw(background, composite);
        if (source.kind === "print") stage.print(composite, source.entry, state, background);
        else if (source.kind === "design" && source.video) a.videoFrame(composite, source.video);
        else {
          a.layer(composite, "background"); a.composite(composite); a.layer(composite, "frame");
          a.designEffects(composite, card);
        }
        lens(g, composite.texture, out, state, printed);
        if (review) return true;
      } else classic(out, state, f, a, stamp);
      if (!sealed) stamp();
      if (s && (back || (!s.back && !s.hidden && !printed))) {
        const { name, threads, ram, refresh, ink, plate, accent } = f;
        sticker(g, out, ctx.style, s, { name, threads, ram, refresh, ink, plate, accent }, phase, tilt);
      }
      // a face the Hub could not draw says why; a view that never asks for one keeps the plain note
      const asked = source.kind === "design" ? source.face : undefined;
      const why = failure(asked, !!asked && "url" in asked && faces.broken(asked));
      const hubOnly = project?.face ? asked === undefined || !!why : project?.layers.some(l => l.visible && l.kind === "qml");
      if (!back && project && hubOnly) {
        const note = !!why, box = project.face ? rect(note ? 120 : 170, 415, note ? 390 : 290, note ? 80 : 42) : rect(170, 454, 290, 42), text = tr("Plays in the Hub");
        g.draw(g.canvas("placeholder", JSON.stringify([box, text, why, f.ink, f.plate]), box, p => {
          shape(p, box, 8, ctx.style, f.plate, f.muted);
          label(p, text, 315, box.y + 21, 16, f.ink, 262, 700, "center");
          if (note) label(p, why, 315, box.y + 54, 12, f.muted, box.width - 24, 400, "center");
        }), out, box);
      }
      return true;
    }

    return {
      render(input, out) {
        g.begin(out);
        const wide = !!input.bleed && !!out;
        const [ew, eh] = [card.width + 2 * BLEED.x, card.height + 2 * BLEED.y];
        // the card keeps the pixels its box would have had; `out` is bigger by the margin
        if (wide) g.pixels.set(Math.round(out.width * card.width / ew), Math.round(out.height * card.height / eh));
        const state = motion(input), surface = g.target("card");
        renderCard(state, surface, false);
        const { turn, tilt } = state;
        const flip = (turn >= .5 ? turn - 1 : turn) * Math.PI;
        const x = state.capturing ? 0 : tilt.x * 7, y = state.capturing ? 0 : -tilt.y * 5;
        g.clear(out);
        g.draw(surface.texture, out, wide ? rect(BLEED.x, BLEED.y, card.width, card.height) : card, undefined,
          { angle: [flip + x * Math.PI / 180, y * Math.PI / 180], ...(wide && { extent: rect(0, 0, ew, eh) }) });
        files.end(); faces.end();
      },
      renderWorld(state, out) {
        g.begin(out); g.clear(out);
        // render() ends the frame's pictures; ending here would drop the card's own
        return renderCard({ ...state, turn: 0, entrance: 1 }, out, true);
      },
      planeBox, planeRect, world: stage.instance,
      ready: () => stage.ready() && g.ready() && planes.ready() && files.ready() && !waiting,
      dispose() { stage.reset(); files.dispose(); faces.dispose(); g.dispose(); },
    };
  },
} satisfies CardModule;
