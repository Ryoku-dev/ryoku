// TradingCard.qml at 1f47947a0. Composite the world and artwork before
// SceneLens. The reverse, pin, sticker and rulers stay outside that pass.
import * as Shimmer from "@hub/components/about/Shimmer.js";
import type { WebGLRenderTarget } from "three";
import { tr } from "../../shared/i18n.ts";
import type { CardModule, CardState } from "../core/types.ts";
import { artwork } from "./artwork.ts";
import { alpha, label, mix, shape } from "./drawing.ts";
import { emblem } from "./emblem.ts";
import { bottom, face, ornaments, rulers, top, type Face } from "./face.ts";
import { art, card, designOf, flipProgress, inset, packOf, pinBadge, pinBox, planeBox, planeRect, rect, sceneOf, seal, stickerOf } from "./geometry.ts";
import { images } from "./images.ts";
import { painter } from "./painter.ts";
import { reverse, sticker } from "./sticker.ts";
import { lens, worlds } from "./world.ts";
export { designOf, sceneOf, worldShown } from "./geometry.ts";

export default {
  create(ctx, planes) {
    const g = painter(ctx), files = images(ctx), stage = worlds(ctx, g, files, planes);
    let seed: number | undefined;
    let turn = 0, start = 0, to = 0, from = 0;
    let edition = "", entered = 0, previous = 0;

    function motion(input: CardState): CardState {
      const now = performance.now(), s = stickerOf(input.source);
      const target = s ? input.turn : 0;
      const reduced = ctx.reducedMotion;
      if (reduced || !s || (input.capturing && !input.editingPin) || (target !== 0 && target !== 1)) {
        turn = to = target;
      } else {
        if (target !== to) { start = now; from = turn; to = target; }
        if (turn !== to) {
          turn = from + (to - from) * flipProgress(now - start);
          if (turn !== to) ctx.invalidate();
        }
      }
      const source = input.source, settings = sceneOf(source);
      let entrance = input.entrance;
      const id = source.kind === "print" && settings && !reduced && !input.capturing
        ? source.entry.id + "/" + source.entry.printRev : "";
      if (id !== edition) { edition = id; entered = 0; previous = 0; }
      if (id && settings && entrance === 1 && settings.reveal !== "none" &&
          (settings.reveal === "turn" || settings.preset === "print")) {
        if (previous && input.playing && turn < .5) entered += Math.min(100, now - previous);
        previous = input.playing && turn < .5 && stage.ready() && files.ready() ? now : 0;
        entrance = 1 + (settings.reveal === "turn" ? -.22 : .15) * Math.max(0, 1 - entered / 900) ** 3;
      }
      if (reduced && !input.capturing) return { ...input, turn, entrance: 1, playing: false, seconds: 0, tilt: { x: 0, y: 0 } };
      return { ...input, turn, entrance };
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
      const sparkleTime = !f.design && f.level >= 4 || f.secret ? clock : 0;
      g.draw(g.canvas("ornaments", key + sparkleTime + state.playing, card, p =>
        ornaments(p, ctx, f, sparkleTime, state.playing)), out);
      if (f.secret && !f.design && (state.playing || state.capturing)) {
        const pos = Shimmer.at(clock, state.capturing ? 0 : seed!, state.capturing);
        if (pos > -.5) g.pass("sweep", out, card, { shift, tint: f.gold, pos, cut: 22, opacity: .45 });
      }
      if (f.code?.levels?.length) g.draw(g.canvas("rulers", key, card, p => rulers(p, f)), out);
    }

    function renderCard(state: CardState, out: WebGLRenderTarget, review: boolean): boolean {
      const { source, tilt, seconds, capturing } = state;
      const project = designOf(source), s = stickerOf(source), settings = sceneOf(source);
      const printed = source.kind === "print" && settings?.preset === "print" && !settings.loopMs && !settings.parallax;
      if (!settings?.preset || settings.preset === "print") stage.reset();
      if (review && (!settings?.preset || settings.preset === "print")) return false;
      if (source.kind === "still") {
        const image = files.get(source.url);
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
        const time = state.playing ? seconds : 0, spin = ctx.reducedMotion ? 0 : project ? phase : a.clock / 8;
        const key = JSON.stringify([badge?.role, spec, s, !!custom, f.accent, f.gloss, time, spin]);
        g.draw(g.canvas("emblem", key, box, p => {
          if (!s) { p.shadowColor = alpha(ctx.colors.ground, .8); p.shadowBlur = 12; p.shadowOffsetY = 5; }
          emblem(p, mount, ctx.style, badge, spec, s, !!custom, f.accent, f.gloss, time, spin);
        }, 2), out, box);
        if (custom) g.draw(custom, out, planeBox(state, "emblem"));
      }
      if (back) {
        g.draw(g.canvas("back", JSON.stringify([s, f.accent]), card, p => reverse(p, ctx.style, s, f.accent)), out);
      } else if (project?.face) {
        g.draw(g.canvas("own", f.plate, card, p => shape(p, card, 22, ctx.style, f.plate)), out);
      } else if (s || (source.kind === "print" && source.entry.printRev)) {
        const background = stage.world(state);
        if (review && !background) return false;
        if (review && background && project && (project.layers.some(l => l.visible && l.plane !== "emblem") || project.card.effects?.length)) {
          g.draw(background, out);
          return true;
        }
        const composite = g.target("scene");
        g.draw(g.canvas("ground", f.plate, card, p => { p.fillStyle = f.plate; p.fillRect(0, 0, 630, 880); }), composite);
        if (background) g.draw(background, composite);
        if (source.kind === "print") stage.print(composite, source.entry, state, background);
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
      if (!back && (project?.face || project?.layers.some(l => l.visible && l.kind === "qml"))) {
        const box = rect(170, project.face ? 415 : 454, 290, 42), text = tr("Plays in the Hub");
        g.draw(g.canvas("placeholder", JSON.stringify([box, text, f.ink, f.plate]), box, p => {
          shape(p, box, 8, ctx.style, f.plate, f.muted);
          label(p, text, 315, box.y + 21, 16, f.ink, 262, 700, "center");
        }), out, box);
      }
      return true;
    }

    return {
      render(input, out) {
        g.begin(out);
        const state = motion(input), surface = g.target("card");
        renderCard(state, surface, false);
        const { turn, tilt } = state;
        const flip = (turn >= .5 ? turn - 1 : turn) * Math.PI;
        const x = state.capturing ? 0 : tilt.x * 7, y = state.capturing ? 0 : -tilt.y * 5;
        g.clear(out);
        g.draw(surface.texture, out, card, undefined, { angle: [flip + x * Math.PI / 180, y * Math.PI / 180] });
        files.end();
      },
      renderWorld(state, out) {
        g.begin(out); g.clear(out);
        const drawn = renderCard({ ...state, turn: 0, entrance: 1 }, out, true);
        files.end();
        return drawn;
      },
      planeBox, planeRect, world: stage.instance,
      ready: () => stage.ready() && g.ready() && planes.ready() && files.ready(),
      dispose() { stage.reset(); files.dispose(); g.dispose(); },
    };
  },
} satisfies CardModule;
