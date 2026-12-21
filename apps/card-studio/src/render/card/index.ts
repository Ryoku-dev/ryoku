// Stub until the card (WP3) ports TradingCard.qml: the plate in the palette's colour and, when the
// card shows a world, its scene drawn at the state the host's SceneView gives. The plane boxes are
// Studio.js's fixed ones (the whole card, the art window, the seal), not livePlaneRect yet.
import * as THREE from "three";
import type { CardScene, Project } from "../../shared/project.ts";
import { blit } from "../core/context.ts";
import type { CardModule, CardSource, CardState, PlaneName, Rect, SceneInstance } from "../core/types.ts";
import { scenes } from "../scenes/registry.ts";

const CARD: Rect = { x: 0, y: 0, width: 630, height: 880 };
const ART: Rect = { x: 35, y: 112, width: 560, height: 390 };
const SEAL: Rect = { x: 502, y: 78, width: 104, height: 104 };
const box = (name: PlaneName): Rect => ({ ...(name === "emblem" ? SEAL : name.startsWith("art") ? ART : CARD) });

/** The Studio project a source draws, or null for packs, classic faces, prints and stills. */
export const designOf = (source: CardSource): Project | null => source.kind === "design" ? source.project : null;

/** TradingCard.worldShown for a design: a sticker, a preset other than print, no face of its own. */
export function worldShown(project: Project | null): boolean {
  if (!project) return false;
  const preset = project.card.scene?.preset;
  return !!project.card.sticker?.enabled && !!preset && preset !== "print" && !project.face;
}

type Stage = { preset: string; settings: CardScene; scene: SceneInstance; status: "loading" | "ready" | "failed"; size: string };

export default {
  create(ctx, planes) {
    let stage: Stage | null = null;
    const pixels = new THREE.Vector2();

    // the preset's scene from the registry, drawn over `out`; false when there is none to draw
    function world(state: CardState, out: THREE.WebGLRenderTarget | null): boolean {
      const project = designOf(state.source);
      if (!project || !state.scene || !worldShown(project)) return false;
      const settings = project.card.scene;
      if (stage?.preset !== settings.preset) {
        stage?.scene.dispose();
        stage = null;
        const module = scenes[settings.preset];
        if (!module) return false; // the poster helper arrives with the scenes (WP4)
        const made: Stage = { preset: settings.preset, settings, scene: module.create(ctx, settings), status: "loading", size: "" };
        made.scene.ready.then(() => "ready" as const, () => "failed" as const).then(status => {
          made.status = status;
          ctx.invalidate();
        });
        stage = made;
      } else if (stage.settings !== settings) {
        stage.scene.update(settings);
        stage.settings = settings;
      }
      if (stage.status !== "ready") return false;
      const [width, height] = out ? [out.width, out.height] : ctx.renderer.getDrawingBufferSize(pixels).toArray();
      if (stage.size !== `${width}x${height}`) {
        stage.scene.resize(width, height);
        stage.size = `${width}x${height}`;
      }
      blit(ctx.renderer, stage.scene.render(state.scene), out);
      return true;
    }

    return {
      render(state, out) {
        ctx.renderer.setRenderTarget(out);
        ctx.renderer.setClearColor(designOf(state.source)?.card.palette.plate ?? 0x101010, 1);
        ctx.renderer.clear();
        world(state, out);
      },
      renderWorld(state, out) {
        ctx.renderer.setRenderTarget(out);
        ctx.renderer.setClearColor(0x000000, 0);
        ctx.renderer.clear();
        return world(state, out);
      },
      planeRect: (_state, name) => box(name),
      planeBox: (_state, name) => box(name),
      world: () => stage?.status === "ready" ? stage.scene : null,
      ready: () => planes.ready() && stage?.status !== "loading",
      dispose() {
        stage?.scene.dispose();
        stage = null;
      },
    };
  },
} satisfies CardModule;
