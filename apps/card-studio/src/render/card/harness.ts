// Harness pictures must never identify this machine. All printed fields,
// including the ruler pattern, are invented and independent of the Hub.
import * as Rarity from "@hub/registry/rarity.js";
import type { CardProfile } from "../../shared/api/card.ts";
import { tr } from "../../shared/i18n.ts";
import type { ScenePreset } from "../../shared/project.ts";
import { loadTemplate, settle } from "../core/harness.ts";
import { createPlaneRenderer } from "../core/planes.ts";
import type { CardState, RenderContext, Style } from "../core/types.ts";
import { createSceneView } from "../scenes/view.ts";
import card, { worldShown } from "./index.ts";

function fixture(): CardProfile {
  const gpu = "Sample RTX 3070", cpu = "Daybreak Eight", display = { width: 2560, height: 1440, refresh: 144 };
  const code = {
    cardId: "fa11ed0000000000", x: 40, ys: [550, 608, 666], pitch: 4, tick: 2, unit: 2.5,
    levels: Array.from({ length: 3 }, (_, i) => Array.from({ length: 138 }, (_, j) => (j * 73 + (j >> 3) * 19 + i * 27) % 4)),
  };
  return {
    profile: { text: { name: "Mira", epithets: ["Solstice"] } }, media: {}, badge: null, worn: { live: null },
    code, designCode: code,
    facts: {
      user: "Mira", distro: "Kite Linux", distroId: "kite", wm: "Orbit", wmVersion: "1", provider: "orbit",
      kernel: "7.1.2", cpu, threads: 16, cores: "8C / 16T", gpu, gpu2: "", graphicsClass: Rarity.gpuClass(gpu),
      strongestGpu: gpu, builtInBeside: false, ram: "9G / 32G", ramGb: 32, memoryKb: 33554432,
      upSeconds: 51300, packages: "1280", resolution: "2560x1440", displays: [display], width: display.width,
      refresh: display.refresh, refreshRate: display.refresh, displayWidth: display.width, release: tr("Ryoku"), gloss: true,
    },
  };
}

export async function harnessCard(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const style = query.get("style") as Style;
  if (["lithic", "material", "adwaita", "fluent"].includes(style)) ctx.style = style;
  const project = await loadTemplate(ctx, name === "classic" ? "plain" : name);
  if (!project.card.words?.tagline && !project.card.words?.epithet)
    project.card.words = { tagline: tr("For the sake of power and beauty."), epithet: tr("Ryoku") };
  const preset = query.get("preset") as ScenePreset | null;
  if (preset) project.card = { ...project.card, scene: { ...project.card.scene, preset }, sticker: { ...project.card.sticker, enabled: true } };
  const previewPin = query.get("pin") === "1";
  if (previewPin) Object.assign(project.card.sticker, {
    enabled: true, back: false, hidden: false, pinMoved: true, pinX: project.card.sticker.x, pinY: project.card.sticker.y,
  });
  const seconds = Number(query.get("t")) || 0;
  const [x = 0, y = 0] = query.get("tilt")?.split(",").map(Number) ?? [];
  const view = createSceneView({ settings: project.card.scene, time: seconds * 6 / Math.max(1, project.loop), reducedMotion: ctx.reducedMotion });
  const state: CardState = {
    source: name === "classic" ? { kind: "classic" } : { kind: "design", projectId: "", project },
    profile: fixture(), seconds, playing: false, scene: worldShown(project) ? view.state() : null, tilt: { x, y },
    turn: query.get("back") === "1" ? 1 : 0, entrance: 1, capturing: true, editingPin: previewPin, previewPin,
  };
  const planes = createPlaneRenderer(ctx), renderer = card.create(ctx, planes);
  await settle(() => renderer.render(state, null), () => renderer.ready());
}
