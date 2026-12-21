// TradingCard.sceneClip, SceneOverlay, SceneLens and VectorLoop at
// 1f47947a0. A print may select a builtin, never a template path.
import type { Texture, WebGLRenderTarget } from "three";
import type { BinderEntry } from "../../shared/api/card.ts";
import type { CardScene, Project } from "../../shared/project.ts";
import { loadTemplate } from "../core/harness.ts";
import type { CardState, PlaneRenderer, RenderContext, SceneInstance } from "../core/types.ts";
import { scenes } from "../scenes/registry.ts";
import { createSceneView } from "../scenes/view.ts";
import { blend } from "./artwork.ts";
import { card, centred, phase, rect, sceneOf } from "./geometry.ts";
import { FACE, type Images } from "./images.ts";
import type { Painter } from "./painter.ts";

type Stage = { settings: CardScene; fallback: boolean; scene?: SceneInstance; status: "loading" | "ready" | "failed"; size?: string };

export function worlds(ctx: RenderContext, g: Painter, images: Images, planes: PlaneRenderer) {
  let stage: Stage | null = null;
  const templates = new Map<string, Project | null>();
  let loading = 0;
  function reset() {
    stage?.scene?.dispose();
    stage = null;
  }
  function start(settings: CardScene, fallback: boolean): Stage {
    reset();
    const made: Stage = { settings, fallback, status: "loading" };
    stage = made;
    try {
      made.scene = scenes[fallback ? "_poster" : settings.preset]?.create(ctx, settings);
      if (!made.scene) made.status = "failed";
      else void made.scene.ready.then(() => { made.status = "ready"; }, () => { made.status = "failed"; })
        .then(() => { if (stage === made) ctx.invalidate(); });
    } catch { made.status = "failed"; }
    return made;
  }

  function world(state: CardState): Texture | null {
    const settings = sceneOf(state.source);
    if (!settings?.preset || settings.preset === "print") { reset(); return null; }
    if (stage?.settings.preset !== settings.preset) stage = start(settings, !scenes[settings.preset]);
    if (stage.status === "failed" && !stage.fallback) stage = start(settings, true);
    const { scene } = stage;
    if (stage.status === "loading") return null;
    if (scene && stage.status === "ready") {
      try {
        if (stage.settings !== settings) {
          scene.update(settings);
          stage.settings = settings;
        }
        const { x: w, y: h } = g.pixels;
        if (stage.size !== w + "x" + h) {
          scene.resize(w, h);
          stage.size = w + "x" + h;
        }
        const time = state.source.kind === "design" ? state.seconds * 6 / Math.max(state.source.project.loop, 1) : state.seconds % 6;
        return scene.render(state.scene ?? createSceneView({ settings, time, reducedMotion: ctx.reducedMotion }).state());
      } catch {
        stage.status = "failed";
        if (!stage.fallback) return world(state);
      }
    }
    const poster = createSceneView({ settings, failed: true }).poster();
    if (!poster || poster === "CloudPoster") return null;
    return images.get(ctx.appUrl("posters/" + poster));
  }

  function builtin(settings: CardScene, seconds: number) {
    const name = settings.builtin;
    if (name !== "morph" && name !== "puppet") return null;
    if (!templates.has(name)) {
      ++loading;
      templates.set(name, null);
      void loadTemplate(ctx, name).then(doc => templates.set(name, doc), () => null)
        .finally(() => { --loading; ctx.invalidate(); });
    }
    const doc = templates.get(name);
    if (!doc) return null;
    return planes.plane(doc, "", "background", phase(seconds, settings.loopMs || 4000) * doc.loop,
      Math.min(1260, g.pixels.x), Math.min(1760, g.pixels.y));
  }

  function print(out: WebGLRenderTarget, entry: BinderEntry, state: CardState, background: Texture | null) {
    const { id, scene, printRev, sceneArtRev } = entry;
    if (!/^[0-9a-f]{16}$/.test(id)) return;
    const root = "studio://cards/" + id;
    const poster = printRev && /^[0-9a-f]{12}$/.test(printRev) ? images.get(root + ".png?v=" + printRev, -1, FACE) : null;
    const hasWorld = !!scene?.preset && scene.preset !== "print";
    const vector = scene && builtin(scene, state.seconds);
    if (vector && planes.ready()) { g.draw(vector, out); return; }
    const usePoster = !hasWorld && !scene?.loopMs && !scene?.parallax;
    const image = usePoster ? poster : sceneArtRev && /^[0-9a-f]{12}$/.test(sceneArtRev)
      ? images.get(root + ".scene.png?v=" + sceneArtRev) : null;
    if (!scene || (hasWorld && !background) || (!image && (!hasWorld || sceneArtRev))) {
      if (poster) g.draw(poster, out);
      return;
    }
    if (!image) return;
    const { x, y } = state.tilt;
    const { width, height } = image.image as HTMLImageElement;
    const d = scene.parallax;
    if (d) {
      const params = { camera: [x, y, d.back || 0, d.front || 0], plate: d.plate || "transparent",
        options: [blend(d.blend), .5 / Math.max(1, width)] };
      if (!g.pass("scene-depth", out, card, params, image) && !g.pass("parallax", out, card, params, image) && poster)
        g.draw(poster, out);
      return;
    }
    const loop = scene.loopMs ?? 0, animated = loop >= 1000 && loop <= 6000;
    const frame = Math.min(47, Math.floor(phase(state.seconds, loop) * 48));
    const crop = animated ? rect((frame % 8) / 8, Math.floor(frame / 8) / 6, 1 / 8, 1 / 6) : undefined;
    const scale = hasWorld ? 1 : 1.012;
    const w = scale * (animated ? 630 : Math.min(630, 880 * width / height));
    const dest = centred(card, w, animated ? scale * 880 : w * height / width);
    dest.x += x * (hasWorld ? 7 : 3); dest.y += y * (hasWorld ? 5 : 3);
    g.draw(image, out, dest, crop);
  }
  return {
    world, print, reset,
    ready: () => stage?.status !== "loading" && !loading,
    instance: () => stage?.status === "ready" ? stage.scene ?? null : null,
  };
}

export function lens(g: Painter, input: Texture, out: WebGLRenderTarget, state: CardState, printed: boolean) {
  const s = sceneOf(state.source);
  const scale = state.entrance;
  const box = centred(card, 630 * scale, 880 * scale);
  if (s) {
    const finish = Math.max(0, ["", "spectrum", "shatter", "emboss", "silk", "radial", "glass", "hologram"].indexOf(s.finish));
    const effect = printed && s.filter !== "ascii" ? 0 : Math.max(0, ["", "ascii", "pixel", "dither", "press", "duotone"].indexOf(s.filter));
    const mood = Math.max(0, ["", "noir", "tide", "ember", "signal"].indexOf(s.mood ?? ""));
    const seconds = state.scene?.seconds ?? (state.source.kind === "design"
      ? state.seconds * 6 / Math.max(state.source.project.loop, 1) : state.seconds % 6);
    if ((finish || effect || mood) && g.pass("scene", out, box, {
      params: [finish, effect, s.strength ?? .65, s.grain ?? .4],
      light: [mood, s.amount ?? .8, s.wind || 0, Number(printed)],
      spot: [["", "rim", "ink", "spot"].indexOf(s.foilMask ?? ""), s.spotX || 0, s.spotY || 0, s.radius || .22],
      motion: [state.tilt.x, state.tilt.y, seconds, printed ? .65 : 1],
    }, input)) return;
  }
  g.draw(input, out, box);
}
