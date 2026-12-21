// #/harness/plane/<template>/<plane>?t=<seconds>: one plane of a template alone, at the canvas size.
// Also the pieces the other harness routes share. Stub until the renderer core (WP2) fills it.
import type { CardScene, PlaneName, Project, Sticker } from "../../shared/project.ts";
import { blit } from "./context.ts";
import { createPlaneRenderer } from "./planes.ts";
import type { RenderContext } from "./types.ts";

const PLANES: readonly PlaneName[] = ["background", "art0", "art1", "art2", "art3", "frame", "emblem"];
// what Go's zero values give the parts a template leaves out
const SCENE: CardScene = { preset: "", night: false, yaw: 0, pitch: 0, zoom: 0, wind: 0, amount: 0, finish: "", filter: "", grain: 0, strength: 0, reveal: "" };
const STICKER: Sticker = { enabled: false, x: 0.5, y: 0.5, large: false, details: false };

/** studio://templates/<name>.json as a project the renderers can draw. */
export async function loadTemplate(ctx: RenderContext, name: string): Promise<Project> {
  const response = await fetch(ctx.appUrl(`templates/${name}.json`));
  if (!response.ok) throw new Error(`There is no template ${name}.`);
  const project = await response.json() as Project;
  return { ...project, card: { ...project.card, scene: { ...SCENE, ...project.card.scene }, sticker: { ...STICKER, ...project.card.sticker } } };
}

/** Draws, then draws again each frame until every load the drawing needed has landed. */
export async function settle(draw: () => void, ready: () => boolean): Promise<void> {
  draw();
  while (!ready()) {
    await new Promise(requestAnimationFrame);
    draw();
  }
}

export async function harnessPlane(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const [template, plane] = name.split("/") as [string, PlaneName];
  if (!PLANES.includes(plane)) throw new Error(`There is no plane ${plane}.`);
  const project = await loadTemplate(ctx, template);
  const planes = createPlaneRenderer(ctx);
  const { width, height } = ctx.renderer.domElement;
  const seconds = Number(query.get("t")) || 0;
  await settle(() => {
    ctx.renderer.setRenderTarget(null);
    ctx.renderer.setClearColor(0x000000, 0);
    ctx.renderer.clear();
    const texture = planes.plane(project, "", plane, seconds, width, height);
    if (texture) blit(ctx.renderer, texture);
  }, () => planes.ready());
}
