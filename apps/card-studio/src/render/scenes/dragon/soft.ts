// DragonSoft.qml at 24b9a5eb3. SceneView supplies a complete pose on
// demand, including a paused or scrubbed frame, so no timer is needed.
import { NearestFilter } from "three";
import * as Raster from "@hub/components/about/scenes/DragonSoft.js";
import type { RenderContext } from "../../core/types.ts";
import { canvas, illustration, textureFor } from "../_poster/canvas.ts";
import { createRig, height, qtMatrix, span, width } from "./rig.ts";
import { atmosphere } from "./sky.ts";

export function softDragon(ctx: RenderContext) {
  const rig = createRig(), air = atmosphere();
  const plane = canvas(width, height);
  const frame = Raster.prepare(plane, width, height, rig.parts);
  const texture = textureFor(plane, NearestFilter);
  return illustration(ctx, texture, state => {
    const { azimuth, elevation } = rig.move(state);
    Raster.paint(plane, frame, rig.matrices.map(qtMatrix), azimuth, elevation, span);
    air.paint(state);
    plane.globalCompositeOperation = "destination-over";
    plane.drawImage(air.sky.canvas, 0, 0);
    plane.globalCompositeOperation = "source-over";
    plane.drawImage(air.sparks.canvas, 0, 0);
  });
}
