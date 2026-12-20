// src/render/core/types.ts (owned by renderer core; others import, never edit)
import type { CardScene } from "../../shared/project.ts";

export interface RenderContext {
  renderer: import("three").WebGLRenderer;   // shared, one per window
  dpr: number;
  reducedMotion: boolean;
  assetUrl(name: string): string;            // studio:// URL for a project asset
  libraryUrl(id: string): string;            // studio:// URL for a library SVG
  appUrl(path: string): string;              // studio:// URL for shipped files (posters, fonts)
}
export interface SceneInput { yaw: number; pitch: number; zoom: number; pointer: { x: number; y: number; down: boolean } | null; taps: number; }
export interface SceneInstance {
  ready: Promise<void>;
  resize(width: number, height: number): void;          // target pixels
  render(seconds: number, input: SceneInput): import("three").Texture; // texture to composite
  dispose(): void;
}
export interface SceneModule {
  preset: string;                                         // card.scene.preset value
  interactive: boolean;                                   // takes drag, wheel, taps
  create(ctx: RenderContext, settings: CardScene): SceneInstance;
}
export interface PassModule {                              // effects, finishes, filters, moods, lens
  id: string;
  create(ctx: RenderContext): { render(input: import("three").Texture, seconds: number, params: Record<string, unknown>, out: import("three").WebGLRenderTarget | null): void; dispose(): void };
}
// src/render/scenes/<preset>/index.ts: export default satisfies SceneModule
// src/render/fx/<id>/index.ts:        export default satisfies PassModule
