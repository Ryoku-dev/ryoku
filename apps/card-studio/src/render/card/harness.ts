// Harness pictures must never identify this machine. All printed fields,
// including the ruler pattern, are invented and independent of the Hub.
import * as Rarity from "@hub/registry/rarity.js";
import type { CardProfile } from "../../shared/api/card.ts";
import { tr } from "../../shared/i18n.ts";
import type { ScenePreset } from "../../shared/project.ts";
import * as THREE from "three";
import { blit } from "../core/context.ts";
import { loadTemplate, settle } from "../core/harness.ts";
import { createPlaneRenderer } from "../core/planes.ts";
import type { CardState, CardVideo, RenderContext, Style } from "../core/types.ts";
import { createSceneView } from "../scenes/view.ts";
import card, { designOf, worldShown } from "./index.ts";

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
      user: "Mira", distro: "Kite Linux", distroId: "kite", wm: "Orbit", provider: "orbit",
      kernel: "7.1.2", cpu, threads: 16, cores: "8C / 16T", gpu, gpu2: "", graphicsClass: Rarity.gpuClass(gpu),
      strongestGpu: gpu, builtInBeside: false, ram: "9G / 32G", ramGb: 32, memoryKb: 33554432,
      upSeconds: 51300, packages: "1280", resolution: "2560x1440", displays: [display], width: display.width,
      refresh: display.refresh, refreshRate: display.refresh, displayWidth: display.width, release: "Ryoku", gloss: true,
    },
  };
}

// video=WxH: an invented cover frame of that size, to show how a video card lays it out
function film(size: string | null): CardVideo | null {
  const [width, height] = size?.split("x").map(Number) ?? [];
  if (!width || !height) return null;
  const c = Object.assign(document.createElement("canvas"), { width, height }), p = c.getContext("2d")!;
  const fill = p.createLinearGradient(0, 0, width, height);
  fill.addColorStop(0, "#d8463a"); fill.addColorStop(1, "#2f6fd8");
  p.fillStyle = fill; p.fillRect(0, 0, width, height);
  p.fillStyle = "#f4efe6"; p.beginPath(); p.arc(width / 2, height / 2, Math.min(width, height) / 4, 0, Math.PI * 2); p.fill();
  return { cover: c.toDataURL(), width, height };
}

export async function harnessCard(ctx: RenderContext, name: string, query: URLSearchParams): Promise<void> {
  const style = query.get("style") as Style;
  if (["lithic", "material", "adwaita", "fluent"].includes(style)) ctx.style = style;
  const project = await loadTemplate(ctx, name === "classic" ? "plain" : name);
  if (!project.card.words?.tagline && !project.card.words?.epithet)
    project.card.words = { tagline: tr("For the sake of power and beauty."), epithet: "Ryoku" };
  const preset = query.get("preset") as ScenePreset | null;
  if (preset) project.card = { ...project.card, scene: { ...project.card.scene, preset }, sticker: { ...project.card.sticker, enabled: true } };
  const previewPin = query.get("pin") === "1";
  if (previewPin) Object.assign(project.card.sticker, {
    enabled: true, back: false, hidden: false, pinMoved: true, pinX: project.card.sticker.x, pinY: project.card.sticker.y,
  });
  const seconds = Number(query.get("t")) || 0;
  const [x = 0, y = 0] = query.get("tilt")?.split(",").map(Number) ?? [];
  const view = createSceneView({ settings: project.card.scene, time: seconds * 6 / Math.max(1, project.loop), reducedMotion: ctx.reducedMotion });
  const source: CardState["source"] = name === "classic" ? { kind: "classic" } : { kind: "design", projectId: "", project, video: film(query.get("video")) };
  const state: CardState = {
    source, profile: fixture(), seconds, playing: false, scene: worldShown(designOf(source)) ? view.state() : null, tilt: { x, y },
    turn: query.get("turn") !== null ? Number(query.get("turn")) : query.get("back") === "1" ? 1 : 0, entrance: 1, capturing: query.get("live") !== "1",
    editingPin: previewPin, previewPin, bleed: query.get("bleed") === "1",
  };
  const planes = createPlaneRenderer(ctx), renderer = card.create(ctx, planes);
  // live=1 draws as a view does (tilt and a flip move the card); bleed=1: the whole canvas is the card and its margin (w=694 h=1280), drawn through a target as a view does
  const size = ctx.renderer.getDrawingBufferSize(new THREE.Vector2());
  const out = state.bleed ? new THREE.WebGLRenderTarget(size.x, size.y, { depthBuffer: false }) : null;
  await settle(() => {
    renderer.render(state, out);
    if (out) { ctx.renderer.setClearColor(0, 0); ctx.renderer.setRenderTarget(null); ctx.renderer.clear(); blit(ctx.renderer, out.texture); }
  }, () => renderer.ready());
}
