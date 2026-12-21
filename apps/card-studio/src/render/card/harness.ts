// #/harness/card/<template>?t=<seconds>&back=1&tilt=x,y: a template's whole card at a fixed time,
// with no profile (neutral placeholders). preset=<scene> swaps the card's scene, such as _demo
// before a preset is ported. Stub until the card (WP3) fills it.
import type { ScenePreset } from "../../shared/project.ts";
import { loadTemplate, settle } from "../core/harness.ts";
import { createPlaneRenderer } from "../core/planes.ts";
import type { CardState, RenderContext } from "../core/types.ts";
import { createSceneView } from "../scenes/view.ts";
import card, { worldShown } from "./index.ts";

export async function harnessCard(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const project = await loadTemplate(ctx, name);
  const preset = query.get("preset") as ScenePreset | null;
  if (preset) project.card = { ...project.card, scene: { ...project.card.scene, preset }, sticker: { ...project.card.sticker, enabled: true } };
  const seconds = Number(query.get("t")) || 0;
  const [x = 0, y = 0] = query.get("tilt")?.split(",").map(Number) ?? [];
  // the Studio timeline drives the scene: one 6 s cycle per loop (TradingCard.sceneTime)
  const view = createSceneView({ settings: project.card.scene, time: seconds * 6 / Math.max(1, project.loop), reducedMotion: ctx.reducedMotion });
  const state: CardState = {
    source: { kind: "design", projectId: "", project }, profile: null, seconds, playing: false, scene: worldShown(project) ? view.state() : null,
    tilt: { x, y }, turn: query.get("back") === "1" ? 1 : 0, entrance: 1, capturing: true, editingPin: false, previewPin: false,
  };
  const renderer = card.create(ctx, createPlaneRenderer(ctx));
  await settle(() => renderer.render(state, null), () => renderer.ready());
}
