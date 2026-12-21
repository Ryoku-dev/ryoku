// CloudPoster.qml at 24b9a5eb3. A cloud travels as packed points, so
// project them with the view's own camera instead of asking for a file.
import * as Cosmos from "@hub/components/about/scenes/Cosmos.js";
import type { SceneState } from "../../core/types.ts";

export function cloudPoster(c: CanvasRenderingContext2D, points: string, state: SceneState) {
  const { width, height } = c.canvas;
  c.reset();
  const bg = c.createLinearGradient(0, 0, 0, height);
  bg.addColorStop(0, "#08061a");
  bg.addColorStop(0.5, state.night ? "#132552" : "#331637");
  bg.addColorStop(1, "#08061a");
  c.fillStyle = bg;
  c.fillRect(0, 0, width, height);
  const yaw = state.yaw * Math.PI / 180, pitch = (8 + state.pitch) * Math.PI / 180;
  const ca = Math.cos(yaw), sa = Math.sin(yaw);
  const cb = Math.cos(pitch), sb = Math.sin(pitch);
  c.globalCompositeOperation = "lighter";
  Cosmos.cloud({
    light(x, y, z, size, _h, _d, tint) {
      const depth = x * sa + z * ca;
      const proj = height / (0.689 * (1080 / state.zoom - y * sb - depth * cb));
      const px = width / 2 + proj * (x * ca - z * sa);
      const py = height / 2 - proj * (y * cb - depth * sb);
      c.fillStyle = tint;
      for (let i = 1; i <= 2; i++) {
        c.globalAlpha = i === 1 ? 0.52 : 0.13;
        c.beginPath();
        c.arc(px, py, size * proj * i, 0, 2 * Math.PI);
        c.fill();
      }
    },
  }, points);
}
