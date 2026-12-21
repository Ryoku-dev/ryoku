// The contracts between the renderer areas (WP0b). Areas
// import these types; only the integrator changes them (ask in your report). A scene or pass
// receives numbers, colours and textures: never paths or code from a card (studioscene.go:15-16).
// The project store's contract is in src/shared/store.ts.
import type * as THREE from "three";
import type { BinderEntry, CardProfile, DesignSpec } from "../../shared/api/card.ts"; // owned by the card area (WP3)
import type { CardScene, PlaneName, Project } from "../../shared/project.ts";

export type { PlaneName };
export type Style = "lithic" | "material" | "adwaita" | "fluent";
export interface Rect { x: number; y: number; width: number; height: number }

export interface RenderContext {
  renderer: THREE.WebGLRenderer;   // one per window, shared by every card view; autoClear is off
  dpr: number;
  reducedMotion: boolean;
  motionScale: number;             // Lithic.motionScale: the card scales its 390 ms flip and 900 ms entrance by it
  style: Style;                    // card corners: Lithic cuts at 45 degrees, the others round (Lithic.qml:125-137)
  dark: boolean;
  colors: Record<string, string>;  // Lithic tokens the card reads (fg, fg2, sel, gold, jasper, jade, lapis, ground, ...) as CSS colours
  assetUrl(projectId: string, name: string): string;   // studio://project/<id>/asset/<16hex>.<ext>
  libraryUrl(id: string): string;  // studio://library/<set>/<name>.svg
  appUrl(path: string): string;    // studio://app/..., studio://templates/..., studio://posters/...
  invalidate(): void;              // ask for one more frame; async loads call it when they land
}

// ---- scenes: src/render/scenes/<preset>/index.ts default-exports a SceneModule ----

/** What SceneView (src/render/scenes/view.ts, a port of scenes/SceneView.qml) hands a scene each frame. */
export interface SceneState {
  seconds: number;                  // 0 under reduced motion, else the scene clock in 0..6
  phase: number;                    // seconds * PI / 3, one cycle per 6 s
  yaw: number;                      // settings.yaw + pan + opening * 32 (dragon: no opening)
  pitch: number;                    // settings.pitch + lift + opening * 10 (dragon: no opening)
  zoom: number;                     // dragon 1, else (settings.zoom || 1) * pinch
  opening: number;                  // reveal, 1 to 0 over 1800 ms OutCubic
  ripple: number;                   // tap wave, 1 to 0 over 1700 ms
  touch: { x: number; y: number };  // last tap, 0..1 of the view
  ground: { x: number; y: number }; // hitGround() of the last tap (pond, city, aurora)
  grabbed: number;                  // garden: branch under the press, else -1
  bend: number;                     // garden: live bend, -37..37
  releaseBend: number;              // garden: bend handed back on release
  night: boolean;
  wind: number;                     // settings.wind || 0
  amount: number;                   // settings.amount ?? 0.8
  reducedMotion: boolean;
}
export interface SceneInstance {
  ready: Promise<void>;                          // resolves once a complete frame can be drawn
  update(settings: CardScene): void;             // settings changed; rebuild only what they change
  resize(width: number, height: number): void;   // pixels to draw at
  render(state: SceneState): THREE.Texture;      // premultiplied, at the size given to resize or the scene's own (World: 1260 x 1760)
  hitGround?(x: number, y: number): { x: number; y: number }; // a point in card units (SceneView's, 630 x 880) to the ground (World.hitGround)
  branchAt?(x: number, y: number): number;       // garden only: branch under a point in card units, or -1
  dispose(): void;
}
export interface SceneModule {
  preset: string;                                // card.scene.preset
  create(ctx: RenderContext, settings: CardScene): SceneInstance;
}

// ---- passes: src/render/fx/<id>/index.ts default-exports a PassModule ----

/**
 * One Qt ShaderEffect ported to WebGL2. `params` holds the QML item's custom properties under
 * the names and units its .frag declares: colours as CSS strings, vector2d as [x, y], samplers as
 * THREE.Texture. `size` stays in the item's units (card design units), as the QML binds it.
 * Reserved keys:
 *   rect     [x, y, w, h] in `out` pixels where the item sits (default: all of `out`)
 *   opacity  qt_Opacity, the item's opacity, such as an effect's strength (default 1)
 *   blend    "over" draws premultiplied source-over onto `out` (default); "replace" overwrites
 * `input` binds the shader's `source` sampler, null when it has none. Output is premultiplied.
 * `out` null draws to the canvas.
 */
export interface PassModule {
  id: string; // the shader's name: foil, sweep, diamond, design-atmosphere, design-art, scene, sticker, plate, rim, light, scene-depth
  create(ctx: RenderContext): {
    render(input: THREE.Texture | null, params: Record<string, unknown>, out: THREE.WebGLRenderTarget | null): void;
    dispose(): void;
  };
}

// ---- planes: layers to textures (core, a port of PlaneView.qml and LayerItem.qml) ----

export interface PlaneRenderer {
  /** Plane `name` at `seconds`, `width` x `height` pixels: the bake size when baking, else the
   *  pixels on screen capped at the still bake size. Null when the plane has no visible layers.
   *  The texture stays valid until the next call for the same plane. */
  plane(project: Project, projectId: string, name: PlaneName, seconds: number, width: number, height: number): THREE.Texture | null;
  ready(): boolean;   // every picture, font and library piece the last calls needed has loaded
  dispose(): void;
}

// ---- what a card view draws (design.md R31) ----

export type CardSource =
  | { kind: "design"; projectId: string; project: Project; video?: CardVideo | null; face?: FaceState | null }   // a Studio design: Design, previews, a worn design
  | { kind: "pack"; spec: DesignSpec; base: string; revision?: string }          // a baked design pack (badge status design or worn); images under studio://pack/<base>/
  | { kind: "classic" }                                        // this machine's classic face, from CardState.profile
  // a received card from `cards list`; files under studio://cards/. `focused: false` is a Binder tile: it keeps
  // the exact poster and builds no world (BinderCard.qml sceneFocused); omitted, the card is the focused one
  | { kind: "print"; entry: BinderEntry; focused?: boolean }
  | { kind: "still"; url: string };                            // a QML still (`cards render own still`) for what the web cannot draw yet (Stand style, an own QML face)
// DesignSpec and BinderEntry are the Go answers typed in src/shared/api/card.ts (WP3): be/design.go and the
// binderCard of be/cards.go. Never read <id>.json from the Binder folder: `cards list` verifies.
/** A video card's cover frame, from `studio video get <id>` (design.md R40): the frame's studio:// URL,
 *  which changes with the video's revision, and the clip's width and height. The host passes it while
 *  the design has a saved video; the card then draws the frame as its art, as TradingCard.qml does. */
/** The Hub's moving render of a QML face: studio://face/<id>/<md5>.webp, `frames` at `fps` over `loop`
 *  seconds. Undefined: this view never asks for one (a list tile); null: asked, not here yet. */
export type FaceState = { url: string; fps: number; frames: number; loop: number } | { failed: string };
export interface CardVideo { cover: string; width: number; height: number }

// ---- the card (a port of TradingCard.qml) ----

export interface CardState {
  source: CardSource;
  profile: CardProfile | null;      // this machine's card data (profile, facts, code, badge); null draws neutral placeholders
  seconds: number;                  // the Studio timeline in 0..loop; scenes run at seconds * 6 / loop
  playing: boolean;
  scene: SceneState | null;         // from the host's SceneView; null when no world is shown
  tilt: { x: number; y: number };   // foil and parallax shift, -1..1
  turn: number;                     // flip: 0 front, 1 back
  entrance: number;                 // entrance scale, 1 at rest
  capturing: boolean;               // a bake or share frame: deterministic, no random seeds
  editingPin: boolean;
  previewPin: boolean;
  /** `out` holds the card plus BLEED on every side, so a flipped or tilted card is not cut off; the card's
   *  own pixels stay those of its box. Omitted, `out` is the card alone. */
  bleed?: boolean;
}
export interface CardRenderer {
  render(state: CardState, out: THREE.WebGLRenderTarget | null): void; // the whole card at out's size
  renderWorld(state: CardState, out: THREE.WebGLRenderTarget): boolean; // the bake's "world" step (TradingCard.reviewBackdrop); false when no world
  planeRect(state: CardState, name: PlaneName, aspect: number, depth: number): Rect; // TradingCard.livePlaneRect, card units
  planeBox(state: CardState, name: PlaneName): Rect;                                   // TradingCard.livePlaneBox, card units
  world(): Pick<SceneInstance, "hitGround" | "branchAt"> | null; // the running scene, for the host's SceneView (taps, garden grabs)
  ready(): boolean;
  dispose(): void;
}
export interface CardModule {
  create(ctx: RenderContext, planes: PlaneRenderer): CardRenderer;
}

// ---- the React view every surface uses (core: src/render/core/canvas.tsx) ----

export interface CardCanvasProps {
  source: CardSource;
  profile?: CardProfile | null;     // this machine's card, for the classic face and the worn badge
  seconds?: number;                 // a fixed time; omitted, the shared clock runs while playing
  /** The moment, read at every frame: a timeline that moves on its own, with no new props each frame. */
  at?: () => number;
  /** Subscribes `draw` to something that changes `source` in place (the editor's drag): it draws this view once more. */
  follow?: (draw: () => void) => () => void;
  playing?: boolean;
  interactive?: boolean;            // the pointer drives the scene and the tilt (never under reduced motion or a drag, R9)
  turn?: number;
  bleed?: boolean;                  // draw the room a turn needs around the card (BLEED), outside the frame without a clip
  entrance?: number;                // a focused print's arrival scale, entranceScale(sceneOf(source), ms); omitted, 1 (the host drives it)
  focusPlane?: PlaneName | null;    // one plane alone over the plate, at the plane's aspect (editor)
  // CSS px per unit and the point at the top left, in card units (plane units with focusPlane); null fits
  view?: { zoom: number; x: number; y: number } | null;
  editingPin?: boolean;             // the editor's pin, as Canvas.qml binds it
  previewPin?: boolean;
  /** A counter: a card that mounts with one plays its entrance at once, and a new value plays the
   *  entrance and the scene's reveal again (Preview, Create's Replay). Omitted, the card sits at rest. */
  replay?: number;
  /** Arrows and Space reach the scene (TradingCard.navigateScene) while the card plays on its front. */
  sceneKeys?: boolean;
  onReady?(): void;
  className?: string;
}
