// project.json as Go reads and writes it: ryoku/hub/backend/studio.go (studioProject and its
// parts), studioscene.go (studioScene), design.go (palette, effects, words) and
// cardscenedepth.go (sceneParallax). Optional fields are Go's omitempty ones.

export type PlaneName = "background" | "art0" | "art1" | "art2" | "art3" | "frame" | "emblem";
export type Blend = "normal" | "screen" | "add";
export type LayerKind = "shape" | "icon" | "image" | "text" | "path" | "qml";
export type FontRole = "display" | "text" | "mono";
export type MotionPreset = "spin" | "sway" | "pulse" | "bob" | "drift" | "orbit" | "wobble" | "flicker" | "blink"
  | "shimmer" | "bounce" | "float" | "morph" | "puppet";
export type ScenePreset = "" | "pond" | "city" | "garden" | "dragon" | "tidepool" | "aurora" | "cosmos" | "cloud" | "mesh" | "print";

export interface Project {
  version: number;
  name: string;
  by?: string; // whose design it was, on a copy made from a friend's card
  loop: number; // seconds
  card: Card;
  planes: Planes;
  face?: string; // a QML file of the project's own that draws the whole card on this machine
  qml?: Record<string, string>; // the version of each QML file brought in
  layers: Layer[];
  assets?: Record<string, Asset>;
}

export interface Card {
  scene: CardScene;
  sticker: Sticker;
  palette: Palette;
  effects: Effect[];
  words: Words;
  badge: Badge;
}

export interface Sticker {
  back?: boolean;
  hidden?: boolean;
  pinX?: number;
  pinY?: number;
  pinMoved?: boolean;
  pinSize?: number;
  pinStyle?: string;
  finish?: string;
  color?: string;
  enabled: boolean;
  x: number;
  y: number;
  large: boolean;
  details: boolean;
}

export interface Palette { ink: string; accent: string; plate: string; rim: string }
export interface Effect { id: string; strength: number; speed: number; color: string }
export interface Words { tagline: string; epithet: string }
export interface Badge { title: string; kanji: string; accent: string }

export interface Planes {
  background: Record<string, never>;
  frame: Record<string, never>;
  emblem: Record<string, never>;
  art0: ArtPlane;
  art1: ArtPlane;
  art2: ArtPlane;
  art3: ArtPlane;
}
export interface ArtPlane { depth: number; blend: Blend }

export interface Layer {
  id: string;
  name: string;
  plane: PlaneName;
  kind: LayerKind;
  src: string;
  text: string;
  font: string;
  x: number; // shares of the plane; 0.5 is the centre
  y: number;
  w: number;
  h: number;
  rotation: number;
  skewX: number;
  flipX: boolean;
  flipY: boolean;
  opacity: number;
  color: string;
  outline: Outline;
  mirror: boolean;
  visible: boolean;
  locked: boolean;
  group: string;
  motion: Motion[];
  pivotX?: number; // the centre when missing; 0 anchors a part to its edge
  pivotY?: number;
  parentPart?: string;
  fill?: Fill;
  shadow?: Shadow;
  adjust?: Adjust;
  mask?: string;
  family?: string;
  weight?: number;
  italic?: boolean;
  align?: string;
  spacing?: number;
  textPath?: string;
  pixelPerfect?: boolean;
  path?: string; // SVG path data in a 1000 by 1000 box
  pathTo?: string;
  stroke?: number;
}

export interface Fill { kind: string; color: string; angle: number }
export interface Shadow { color: string; x: number; y: number; blur: number; strength: number }
export interface Adjust { brightness: number; contrast: number; saturation: number; blur: number }
export interface Outline { width: number; color: string }
export interface Motion { preset: MotionPreset; amount: number; speed: number; phase: number }
export interface Asset { width: number; height: number; frames: number; durations: number[] }

export interface MeshNode { color: string; x: number; y: number; toX: number; toY: number }
export interface SceneParallax { back: number; front: number; blend: Blend; plate?: string }

// A scene selects shipped renderers by name; it never carries paths or code (studioscene.go).
export interface CardScene {
  pinAccent?: string;
  parallax?: SceneParallax;
  builtin?: string;
  mood?: string;
  cloud?: string;
  foilMask?: string;
  spotX?: number;
  spotY?: number;
  radius?: number;
  mesh?: MeshNode[];
  loopMs?: number; // portable artwork only
  preset: ScenePreset;
  night: boolean;
  yaw: number;
  pitch: number;
  zoom: number; // 0 means 1
  wind: number;
  amount: number;
  finish: string;
  filter: string;
  grain: number;
  strength: number;
  reveal: string;
  sticker?: Sticker;
}

// one row of `ryoku-hub studio list`, as studio:core:projects passes it on
export interface ProjectEntry { id: string; name: string; updated: number; thumb: boolean; damaged?: boolean }
