// SceneView: the camera, clock and gestures every card world shares, handed to the scene as a
// SceneState each frame. A port of ryoku/hub/quickshell/components/about/scenes/SceneView.qml
// at 24b9a5eb3 (unchanged at origin/unstable-dev 0ed936273), with the scene keys of
// TradingCard.qml:61-78 and the mesh points of MeshHandles.qml:10-19. Bare line numbers are
// SceneView.qml's. Card settings supply numbers, never paths (:4).
import type { CardScene, MeshNode } from "../../shared/project.ts";

// ponytail: SceneState as the WP0b contract has it, declared here until core/types.ts carries
// it; then this becomes an import from there.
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

/** What the host binds (TradingCard.qml:960-964), plus what Qt knew by itself. */
export interface SceneViewInputs {
  settings: Partial<CardScene> | null; // card.scene
  playing: boolean;
  interactive: boolean;                // the pointer drives the camera (:140)
  time: number;                        // scene seconds from the host, or -1 for the view's own clock
  reducedMotion: boolean;
  width: number;                       // the view's size, in the units pointer positions arrive in
  height: number;
  webgl2: boolean;                     // false is Qt's software backend: worlds show their poster
  failed: boolean;                     // the scene could not be created or drawn (Loader.Error)
  scene: SceneHits | null;             // the running scene instance
}
/** The scene's half of a tap and of a garden press (World.qml hitGround and branchAt). */
export interface SceneHits {
  hitGround?(x: number, y: number): { x: number; y: number };
  branchAt?(x: number, y: number): number;
}

/** The worlds a card can show (:18). An index is World.qml's presetId. */
export const worlds = ["pond", "city", "garden", "aurora", "cosmos", "mesh", "cloud", "dragon", "tidepool"] as const;
type World = (typeof worlds)[number];

export const defaultMesh: readonly MeshNode[] = [ // :30-35
  { color: "#231057", x: 0.15, y: 0.14, toX: 0.39, toY: 0.29 },
  { color: "#ff6178", x: 0.8, y: 0.26, toX: 0.6, toY: 0.1 },
  { color: "#16ded2", x: 0.22, y: 0.71, toX: 0.44, toY: 0.91 },
  { color: "#7345ff", x: 0.79, y: 0.83, toX: 0.65, toY: 0.63 },
];

/** What World.qml reads through SceneView's `mesh` for the mesh preset (MeshHandles.qml:10-19):
 *  the four saved points, else defaultMesh, and where they sit at this state, 0..1 of the view. */
export function projectMesh(settings: Partial<CardScene> | null, state: SceneState) {
  const points: readonly MeshNode[] = settings?.mesh?.length === 4 ? settings.mesh : defaultMesh;
  const mix = (1 - Math.cos(state.phase)) / 2;
  const zoom = state.zoom / (1 + state.opening * 0.43);
  return {
    points,
    projected: points.map(p => ({
      x: 0.5 + state.yaw / 180 + (p.x + (p.toX - p.x) * mix - 0.5) * zoom,
      y: 0.5 + state.pitch / 130 + (p.y + (p.toY - p.y) * mix - 0.5) * zoom,
    })),
  };
}

const clamp = (value: number, low: number, high: number) => Math.min(high, Math.max(low, value));
const pick = (settings: Partial<CardScene> | null): World => {
  const preset = settings?.preset as World;
  return worlds.includes(preset) ? preset : "pond"; // :19
};

export type SceneView = ReturnType<typeof createSceneView>;

export function createSceneView(inputs: Partial<SceneViewInputs> = {}) {
  const input: SceneViewInputs = {
    settings: null, playing: false, interactive: false, time: -1, reducedMotion: false,
    width: 630, height: 880, webgl2: true, failed: false, scene: null, ...inputs,
  };
  let preset = pick(input.settings);
  let elapsed = 0, pan = 0, lift = 0, pinch = 1; // :38-41
  let revealAt: number | null = null, waveAt: number | null = null; // seconds into :93-111, null when stopped
  let touch = { x: 0.5, y: 0.5 }, ground = { x: 0, y: 0 }; // :44, :48
  let grabbed = -1, bend = 0, releaseBend = 0; // :45-47
  let held: { origin: { x: number; y: number }; previous: { x: number; y: number }; branchDrag: boolean } | null = null;

  const orbitOnly = () => preset === "dragon"; // :24
  const fallback = () => (preset !== "dragon" && preset !== "tidepool" && !input.webgl2) || input.failed; // :16-17
  const enabled = () => input.interactive && !fallback(); // :140
  const clockRuns = () => !fallback() && input.playing && !input.reducedMotion && !(input.time >= 0); // :113
  const opening = () => (revealAt === null ? 0 : (1 - revealAt / 1.8) ** 3); // OutCubic, 1 to 0
  const ripple = () => (waveAt === null ? 0 : 1 - waveAt / 1.7);

  function stopEffects() { // :51-56
    revealAt = waveAt = null;
    bend = releaseBend = 0;
    grabbed = -1;
  }
  function replay() { // :64-71
    if (orbitOnly()) elapsed = 0;
    else if (!input.reducedMotion) revealAt = 0;
  }
  function turn(dx: number, dy: number) { // :72-82
    if (orbitOnly()) {
      pan = (pan + dx) % 360;
      const base = input.settings?.pitch || 0;
      lift = clamp(lift + dy, -14 - base, 45 - base);
      return;
    }
    const reach = preset === "cloud" ? 180 : 66;
    pan = clamp(pan + dx, -reach, reach);
    lift = clamp(lift + dy, -25, 25);
  }
  function tap(x: number, y: number) { // :83-91
    if (orbitOnly()) return;
    touch = { x, y };
    const scene = input.scene;
    if (scene?.hitGround && (preset === "pond" || preset === "city" || preset === "aurora"))
      ground = scene.hitGround(x * input.width, y * input.height);
    if (!input.reducedMotion) waveAt = 0;
  }
  function cancel() { // :159
    if (!held) return;
    held = null;
    bend = 0;
  }

  return {
    get preset() { return preset; },
    get orbitOnly() { return orbitOnly(); },
    get fallback() { return fallback(); },
    get pan() { return pan; },
    get lift() { return lift; },
    get pinch() { return pinch; },
    replay,
    turn,
    tap,
    cancel,

    update(changes: Partial<SceneViewInputs>) {
      const calm = !input.reducedMotion;
      Object.assign(input, changes);
      const next = pick(input.settings);
      if (next !== preset) { // :58-62
        preset = next;
        pan = lift = 0;
        pinch = 1;
        stopEffects();
      }
      if (calm && input.reducedMotion) stopEffects(); // :57
      if (held && !enabled()) cancel(); // Qt cancels the press of a MouseArea that turns off
    },

    /** One frame of `dt` seconds. The host skips it while the view is hidden (:113 `visible`). */
    advance(dt: number) {
      // ponytail: the clock's 0.1 s cap (:114) also caps the reveal and the wave, so a host that
      // resumes after a pause cannot jump them; Qt's vsync driver lets them lag on slow frames too
      const step = Math.min(dt, 0.1);
      if (clockRuns()) elapsed = (elapsed + step) % 6;
      if (!input.playing) return; // :96, :106: both pause with playing
      if (revealAt !== null && (revealAt += step) >= 1.8) revealAt = null;
      if (waveAt !== null && (waveAt += step) >= 1.7) waveAt = null;
    },
    needsFrames: () => clockRuns() || (input.playing && (revealAt !== null || waveAt !== null)),

    state(): SceneState {
      const settings = input.settings ?? {};
      const orbit = orbitOnly(), open = opening();
      const seconds = input.reducedMotion ? 0 : input.time >= 0 ? input.time : elapsed; // :28
      return { // :21-29
        seconds,
        phase: seconds * Math.PI / 3,
        yaw: (settings.yaw || 0) + pan + (orbit ? 0 : open * 32),
        pitch: (settings.pitch || 0) + lift + (orbit ? 0 : open * 10),
        zoom: orbit ? 1 : (settings.zoom || 1) * pinch,
        opening: open,
        ripple: ripple(),
        touch: { x: touch.x, y: touch.y },
        ground: { x: ground.x, y: ground.y },
        grabbed,
        bend,
        releaseBend,
        night: !!settings.night,
        wind: settings.wind || 0,
        amount: settings.amount ?? 0.8,
        reducedMotion: input.reducedMotion,
      };
    },

    // The pointer (:138-180), in the units of width and height; the primary button only.
    press(x: number, y: number) { // :146-150
      if (!enabled()) return;
      const scene = input.scene;
      grabbed = preset === "garden" && scene?.branchAt ? scene.branchAt(x, y) : -1;
      held = { origin: { x, y }, previous: { x, y }, branchDrag: grabbed >= 0 };
    },
    move(x: number, y: number) { // :151-158
      if (!held) return;
      if (held.branchDrag) {
        bend = clamp((held.origin.x - x) * 152 / input.width, -37, 37);
        return;
      }
      turn((held.previous.x - x) * (orbitOnly() ? 280 : 130) / input.width, (y - held.previous.y) * 88 / input.height);
      held.previous = { x, y };
    },
    release(x: number, y: number) { // :160-165
      if (!held) return;
      const { origin, branchDrag } = held;
      held = null;
      releaseBend = bend;
      bend = 0;
      if (branchDrag || Math.hypot(x - origin.x, y - origin.y) < 5) tap(x / input.width, y / input.height);
    },
    /** Qt's angleDelta.y: 120 a notch, positive away from the person. False lets the page scroll. */
    wheel(angleY: number) { // :166-172
      if (!enabled() || orbitOnly()) return false;
      pinch = clamp(pinch + angleY / 1200, 0.8, 1.6);
      return true;
    },
    doubleClick() { // :173-179
      if (!enabled() || orbitOnly()) return;
      pan = lift = 0;
      pinch = 1;
      replay();
    },
    cursor: () => (!enabled() ? "" : held ? "grabbing" : "grab"), // :142

    /** TradingCard.qml:65-77 by KeyboardEvent.key, without modifiers; true when used. The card
     *  refuses first while it shows its back or is paused (TradingCard.qml:63). */
    key(name: string) {
      if (name === "ArrowLeft") turn(-5, 0);
      else if (name === "ArrowRight") turn(5, 0);
      else if (name === "ArrowUp") turn(0, 4);
      else if (name === "ArrowDown") turn(0, -4);
      else if (name === " " && !orbitOnly()) tap(0.5, 0.55);
      else return false;
      return true;
    },

    /** The still shown once fallen back (:124-137): a file under studio://posters/, or
     *  "CloudPoster", drawn from the card's own points. Null while the scene runs. */
    poster() {
      if (!fallback()) return null;
      return preset === "cloud" ? "CloudPoster" : `${preset}${input.settings?.night ? "-night" : ""}.webp`;
    },
  };
}
