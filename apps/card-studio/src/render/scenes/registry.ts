// Every scene: src/render/scenes/<preset>/index.ts default-exports a SceneModule, found here by
// folder so scene packages never edit a shared list.
import type { SceneModule } from "../core/types.ts";

const modules = import.meta.glob<{ default: SceneModule }>("./*/index.ts", { eager: true });
export const scenes: Record<string, SceneModule> = Object.fromEntries(Object.values(modules).map(({ default: scene }) => [scene.preset, scene]));
