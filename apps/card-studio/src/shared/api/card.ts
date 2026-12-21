// The Go answers used by TradingCard at 1f47947a0. Only cards list supplies
// Binder entries. Embedded filenames never grant access to a local file.
import { call, listen } from "../bridge.ts";
import type { Blend, CardScene, Effect, Palette, Words } from "../project.ts";
import type { CardFacts } from "../../../electron/card-facts.mts";
export type { CardFacts };

export interface DesignSpec {
  version: number;
  name: string;
  badge: { emblem: string; title: string; kanji?: string; accent: string };
  card: {
    palette: Palette; background?: string; frame?: string; glow?: string;
    art: { image: string; depth: number; blend: Blend }[];
    effects: Effect[]; words: Words;
  };
}

export interface Pack {
  sha?: string; dir: string; name: string; spec: DesignSpec;
  approved?: boolean; worn?: boolean;
}

export interface BadgeView {
  id: string; role: string; roleId: number; login: string; issuer: string; issued: string;
  code?: string; program?: string;
}

export interface BadgeStatus {
  device: string; cardId: string; request: string; badge: BadgeView | null;
  published: boolean; owner: boolean; online: boolean; styles: string[];
  design: Pack | null; worn: Pack | null; wornError?: string; designError?: string;
}

export interface Hardware {
  threads: number; ramGb: number; refresh: number; width: number;
  gpuClass: number; igpu: boolean; gpu: string; distro: string; wm: string;
}

export interface BinderEntry {
  id: string; printRev?: string; musicRev?: string; editions?: string[]; linkUnavailable?: boolean;
  scene?: CardScene; sceneSticker?: boolean; sceneOriginal?: boolean; sceneCreator?: string;
  sceneSigned?: boolean; scenePin?: BadgeView; sceneArtRev?: string; sceneLevels?: number[][];
  added: string; name: string; tagline: string; epithet: string;
  hero: { kind: string; source: string; file: string; rev?: string; motionFile?: string; motionSha?: string };
  hw: Hardware; levels: number[][]; badge: BadgeView | null; design: Pack | null;
  verified: boolean; badgeCheck: string; designError?: string; signed: boolean;
  publication?: string; approvalState?: string; record: string; recordUpdated: number;
  style?: string; standName?: string;
}

export interface BinderView {
  cards: BinderEntry[]; checked: number; next: number; paused: string;
  holder: boolean; holderLeft: number; holderReset: number;
}

export interface Hero {
  kind?: string; source?: string; zoom?: number; focalX?: number; focalY?: number;
  style?: string; fit?: boolean; brightness?: number; contrast?: number; saturation?: number;
  dither?: number; invert?: boolean; cutout?: boolean;
}

export interface CardCode {
  cardId: string; levels: number[][]; x: number; ys: number[];
  pitch: number; tick: number; unit: number;
}

export interface CardProfile {
  profile: {
    hero?: Hero; style?: string; homeView?: string;
    text?: { name?: string; tagline?: string; epithets?: string[]; standName?: string };
    [key: string]: unknown;
  };
  media: Partial<{ source: string; file: string; poster: string; frames: number; extension: string; digest: string; cutout: string }>;
  worn: { live: { id: string; name: string; dir: string } | null };
  badge: BadgeStatus | null;
  facts: CardFacts;
  code: CardCode | null;
  designCode: CardCode | null;
}

export const cardProfile = () => call<CardProfile>("studio:card:profile");
export const cardsList = () => call<BinderView>("studio:card:list");
export const onCardChanged = (receive: (profile: CardProfile) => void) => listen("studio:card:changed", receive);
export const afterWear = () => call<CardProfile>("studio:card:after-wear");
