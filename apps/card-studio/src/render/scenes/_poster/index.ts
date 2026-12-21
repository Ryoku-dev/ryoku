// SceneView.qml at 24b9a5eb3. There are six pairs of shipped stills.
// The illustrations and the portable cloud supply their own canvas.
import { LinearFilter } from "three";
import { tr } from "../../../shared/i18n.ts";
import type { CardScene } from "../../../shared/project.ts";
import type { RenderContext, SceneInstance, SceneModule } from "../../core/types.ts";
import { softDragon } from "../dragon/soft.ts";
import tidepool from "../tidepool/index.ts";
import { canvas, textureFor } from "./canvas.ts";
import { cloudPoster } from "./cloud.ts";

export function createPoster(ctx: RenderContext, settings: CardScene): SceneInstance {
  const { preset } = settings;
  if (preset === "dragon") return softDragon(ctx);
  if (preset === "tidepool") return tidepool.create(ctx);
  if (!["pond", "city", "garden", "aurora", "cosmos", "mesh", "cloud"].includes(preset))
    throw new Error(tr("This scene has no poster."));

  const c = canvas(630, 880);
  const texture = textureFor(c, LinearFilter);
  let points = settings.cloud ?? "", last = "";
  const stills = preset === "cloud" ? [] : ["", "-night"].map(suffix => {
    const image = new Image();
    image.crossOrigin = "anonymous";
    image.src = ctx.appUrl(`posters/${preset}${suffix}.webp`);
    return image;
  });
  // a frame asked for before the stills decode stays blank, and redraws after
  let loaded = !stills.length;
  return {
    ready: Promise.all(stills.map(image => image.decode())).then(() => {
      loaded = true;
      ctx.invalidate();
    }),
    update(next) {
      if (points !== (next.cloud ?? "")) {
        points = next.cloud ?? "";
        last = "";
      }
    },
    resize(width, height) {
      if (c.canvas.width === width && c.canvas.height === height) return;
      c.canvas.width = width;
      c.canvas.height = height;
      // three sizes a texture's GPU storage once, at its first upload
      texture.dispose();
      last = "";
    },
    render(state) {
      const key = preset === "cloud" ? [state.night, state.yaw, state.pitch, state.zoom].join() : String(state.night);
      if (key === last || !loaded) return texture;
      if (preset === "cloud") cloudPoster(c, points, state);
      else {
        const image = stills[Number(state.night)];
        const { width, height } = c.canvas;
        const scale = Math.max(width / image.width, height / image.height);
        const w = image.width * scale, h = image.height * scale;
        c.drawImage(image, (width - w) / 2, (height - h) / 2, w, h);
      }
      last = key;
      texture.needsUpdate = true;
      return texture;
    },
    dispose() { texture.dispose(); },
  };
}

export default { preset: "_poster", create: createPoster } satisfies SceneModule;
