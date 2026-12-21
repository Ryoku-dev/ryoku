// The two canvas planes of Dragon.qml at 24b9a5eb3. Both renderers
// keep the sky across frames, with the sparks in front of the rig.
import * as Dragon from "@hub/components/about/scenes/Dragon.js";
import type { SceneState } from "../../core/types.ts";
import { canvas } from "../_poster/canvas.ts";
import { width, height } from "./rig.ts";

export function atmosphere() {
  const sky = canvas(width, height), sparks = canvas(width, height);
  let dark: boolean | undefined;
  return {
    sky, sparks,
    paint({ night, phase, amount, wind }: SceneState) {
      const changed = dark !== night;
      if (changed) Dragon.sky(sky, night);
      dark = night;
      Dragon.sparks(sparks, phase, amount, wind);
      return changed;
    },
  };
}
