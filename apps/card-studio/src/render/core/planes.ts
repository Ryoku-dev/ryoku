// Stub until the renderer core (WP2) ports PlaneView.qml and LayerItem.qml: no plane draws yet.
import type { PlaneRenderer, RenderContext } from "./types.ts";

export function createPlaneRenderer(_ctx: RenderContext): PlaneRenderer {
  return { plane: () => null, ready: () => true, dispose() {} };
}
