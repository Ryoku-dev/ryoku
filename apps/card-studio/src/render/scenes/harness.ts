// #/harness/scene/<preset>?t=&yaw=&pitch=&zoom=&night=1&wind=&amount=&tap=x,y: one scene from the
// registry over the whole canvas, at the state SceneView gives for those settings; t is the scene
// clock (0..6) and tap a point in 0..1 of the view, its ripple at full. The scenes fill it.
// cloudn=N gives the cloud scene N synthetic points (1..4096), grab=B and bend=D a garden branch
// held B (0..7) bent D degrees (-37..37), release=D the bend handed back on release.
import type { CardScene, ScenePreset } from "../../shared/project.ts";
import { blit } from "../core/context.ts";
import type { RenderContext } from "../core/types.ts";
import { scenes } from "./registry.ts";
import { syntheticCloud } from "./synthetic.ts";
import { createSceneView } from "./view.ts";

export async function harnessScene(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const module = scenes[name];
  if (!module) throw new Error(`There is no scene ${name}.`);
  const number = (key: string, fallback: number) => (query.has(key) ? Number(query.get(key)) : fallback);
  const settings: CardScene = {
    preset: name as ScenePreset, night: query.get("night") === "1", yaw: number("yaw", 0), pitch: number("pitch", 0),
    zoom: number("zoom", 1), wind: number("wind", 0), amount: number("amount", 0.8),
    finish: "", filter: "", grain: 0, strength: 0, reveal: "",
    ...(query.has("cloudn") ? { cloud: syntheticCloud(number("cloudn", 0)) } : {}),
  };
  const scene = module.create(ctx, settings);
  await scene.ready;
  const { width, height } = ctx.renderer.domElement;
  scene.resize(width, height);
  const view = createSceneView({ settings, time: number("t", 0), scene }); // in card units, as on a card
  const tap = query.get("tap")?.split(",").map(Number);
  if (tap) view.tap(tap[0], tap[1]);
  ctx.renderer.setRenderTarget(null);
  ctx.renderer.setClearColor(0x000000, 0);
  ctx.renderer.clear();
  const state = view.state();
  if (query.has("grab")) state.grabbed = number("grab", -1);
  if (query.has("bend")) state.bend = number("bend", 0);
  if (query.has("release")) state.releaseBend = number("release", 0);
  blit(ctx.renderer, scene.render(state));
}
