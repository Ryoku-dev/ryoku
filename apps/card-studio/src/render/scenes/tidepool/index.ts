// Tidepool.qml at 24b9a5eb3. The shoal clears its canvas before each
// frame. Paint the cached water behind it and let SceneView age the tap.
import { LinearFilter } from "three";
import * as Sea from "@hub/components/about/scenes/Tidepool.js";
import type { SceneModule } from "../../core/types.ts";
import { canvas, illustration, textureFor } from "../_poster/canvas.ts";

// Qt interpolates premultiplied stops. Chromium interpolates straight RGB,
// so a transparent stop must keep the previous colour to avoid a dark halo.
function fade(gradient: CanvasGradient) {
  const add = gradient.addColorStop.bind(gradient);
  let previous = "";
  gradient.addColorStop = (at, color) => {
    if (color.endsWith(",0)")) color = previous.startsWith("#") ? previous + "00" : previous.replace(/,[^,]+\)$/, ",0)");
    add(at, color);
    previous = color;
  };
  return gradient;
}

function layer() {
  const c = canvas(630, 880);
  const linear = c.createLinearGradient.bind(c), radial = c.createRadialGradient.bind(c);
  c.createLinearGradient = (...args) => fade(linear(...args));
  c.createRadialGradient = (...args) => fade(radial(...args));
  return c;
}

export default {
  preset: "tidepool",
  create(ctx) {
    const water = layer(), shoal = layer();
    const texture = textureFor(shoal, LinearFilter);
    let dark: boolean | undefined;
    return illustration(ctx, texture, state => {
      if (dark !== state.night) Sea.water(water, state.night);
      dark = state.night;
      Sea.shoal(shoal, state.phase, state.yaw, state.pitch, state.zoom, state.wind, state.amount, state.ripple, state.touch);
      shoal.globalCompositeOperation = "destination-over";
      shoal.drawImage(water.canvas, 0, 0);
      shoal.globalCompositeOperation = "source-over";
    });
  },
} satisfies SceneModule;
