// A plane of a project at one moment, as ryoku/hub/quickshell/studio/editor/PlaneView.qml draws
// it (ported from 0ed936273, unchanged at origin/unstable-dev 3dd4b8264): its visible layers
// bottom first, each mirror copy just above its layer, clipped to the plane, laid out at the
// plane's bake size and drawn at whatever size is asked.
import * as Studio from "@hub/studio/editor/Studio.js";
import type * as THREE from "three";
import type { Layer, PlaneName, Project } from "../../shared/project.ts";
import { contextEpoch, target } from "./context.ts";
import { clear, drawAll } from "./effect.ts";
import { disposeKept, drawLayer, type Frame, type Kept } from "./layer.ts";
import { hold } from "./raster.ts";
import type { PlaneRenderer, RenderContext } from "./types.ts";

/** PlaneView's entries: the plane's visible layers bottom first, each mirror copy just above. */
export function planeEntries(project: Pick<Project, "layers">, name: string): { layer: Layer; mirrored: boolean }[] {
  const out: { layer: Layer; mirrored: boolean }[] = [];
  for (const layer of project.layers ?? []) {
    if (layer.plane !== name || !layer.visible) continue;
    out.push({ layer, mirrored: false });
    if (layer.mirror) out.push({ layer, mirrored: true });
  }
  return out;
}

/** The visible layers that run the reader's own QML, which only the desktop can draw: the card
 *  badges them (LayerItem draws nothing else for them here). */
export function qmlLayers(project: Pick<Project, "layers">, plane?: PlaneName): Layer[] {
  return (project.layers ?? []).filter(l => l.kind === "qml" && l.visible && (!plane || l.plane === plane));
}

interface Drawn { projectId: string; epoch: number; out: THREE.WebGLRenderTarget; kept: Map<string, Kept>; uses: Set<string>; waiting: boolean }
const NONE: ReadonlySet<string> = new Set();

export function createPlaneRenderer(ctx: RenderContext): PlaneRenderer {
  const drawn = new Map<string, Drawn>();
  const drop = (name: string) => {
    const d = drawn.get(name);
    if (!d) return;
    d.out.dispose();
    for (const kept of d.kept.values()) disposeKept(kept);
    hold(NONE, d.uses);
    drawn.delete(name);
  };
  return {
    plane(project, projectId, name, seconds, width, height) {
      const size = Studio.planeSize(name);
      const entries = size ? planeEntries(project, name) : [];
      if (!size || !entries.length) {
        drop(name);
        return null;
      }
      [width, height] = [Math.max(1, Math.round(width)), Math.max(1, Math.round(height))];
      let d = drawn.get(name);
      if (d && (d.projectId !== projectId || d.epoch !== contextEpoch())) drop(name);
      d = drawn.get(name);
      if (!d) drawn.set(name, d = { projectId, epoch: contextEpoch(), out: target(width, height), kept: new Map(), uses: new Set(), waiting: false });
      if (d.out.width !== width || d.out.height !== height) d.out.setSize(width, height);
      const frame: Frame = {
        ctx, projectId, project, width: size.width, height: size.height, sx: width / size.width, sy: height / size.height,
        seconds, loop: project.loop ?? 2.4, waiting: false, uses: new Set(),
        parts: Object.fromEntries(entries.map(e => [e.layer.id, e.layer])),
      };
      const pieces: THREE.Mesh[] = [];
      for (const e of entries) {
        let kept = d.kept.get(e.layer.id);
        if (!kept) d.kept.set(e.layer.id, kept = { pieces: [] });
        drawLayer(frame, e.layer, e.mirrored, kept, pieces);
      }
      // a deleted layer's pictures go with it
      for (const [id, kept] of d.kept) if (!(id in frame.parts)) {
        disposeKept(kept);
        d.kept.delete(id);
      }
      clear(ctx.renderer, d.out);
      drawAll(ctx.renderer, pieces, d.out);
      hold(frame.uses, d.uses);
      d.uses = frame.uses;
      d.waiting = frame.waiting;
      return d.out.texture;
    },
    ready: () => [...drawn.values()].every(d => !d.waiting),
    dispose() {
      for (const name of [...drawn.keys()]) drop(name);
    },
  };
}
