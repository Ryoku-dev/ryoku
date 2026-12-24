// Typed calls for electron/ipc/flows.mts: what the designs dialog, the music and video clip dialogs,
// Create and the binder ask of Go through main. Music and video answers
// name their files as studio:// addresses; Go's own paths never reach the window (R39, R40).
import { call } from "../bridge.ts";
import type { Project } from "../project.ts";
import type { BinderEntry, BinderView, CardFacts } from "./card.ts";

export interface Music {
  durationMs: number; peaks: number[]; revision: string; url: string;
}
export interface VideoClip {
  revision: string; durationMs: number; width: number; height: number; audio: boolean;
  bytes: number; posterMs: number; clip: string; cover: string;
}
export interface Template { id: string; name: string; moves: boolean }
/** A friend's card. A sealed one came as a .ryocard: it has two pictures from the locked box, and
 *  `design` when its design came along; `program` when it holds code of its maker's own. */
export interface Received extends BinderEntry {
  videoRev?: string; sealed?: boolean; poster?: boolean; loop?: boolean; program?: boolean; usable?: boolean; by?: string; from?: string;
}
export interface Binder extends BinderView { cards: Received[] }
/** The design inside a friend's card file, read beside the card; its files answer to the card's id. */
export interface CardDesign { project: Project; music: string; video: { width: number; height: number; clip: string; cover: string } | null }

export const state = () => call<{ lastProject?: string }>("studio:flows:state");
export const remember = (id: string) => call<void>("studio:flows:remember", { id });
export const thumbLoad = (id: string) => call<Uint8Array<ArrayBuffer> | null>("studio:flows:thumb", { id });
export const thumbSave = (id: string, png: Uint8Array) => call<null>("studio:flows:thumb", { id, png });
export const thumbProject = (id: string) => call<Project>("studio:flows:thumb-project", { id });

export const templates = () => call<Template[]>("studio:flows:templates");

// the person names a file; only its path goes to Go, and only for the kind that asked
export const choose = (kind: "song" | "video" | "artwork", title: string) =>
  call<string | null>("studio:flows:choose", { kind, title });

export const music = (action: "get" | "inspect" | "set" | "remove" | "cancel", id: string,
  options: { file?: string; start?: number; span?: number; revision?: string } = {}) =>
  call<Music | null>("studio:flows:music", { id, action, ...options });

export const video = (action: "get" | "inspect" | "set" | "remove" | "cancel", id: string,
  options: { file?: string; at?: number; revision?: string } = {}) =>
  call<VideoClip | null>("studio:flows:video", { id, action, ...options });

// a verified print's own clip or video, decoded into Go's cache when it is first played
export const cardMedia = (kind: "music" | "video", id: string, rev: string) => call<string>("studio:flows:card-media", { kind, id, rev });

export const importProject = (file: string) => call<{ id: string }>("studio:flows:import-project", { file });
export const exportProject = (id: string, name: string) => call<{ shown: string } | null>("studio:flows:export-project", { id, name });
export const addCard = (file: string) => call<Received>("studio:flows:card-add", { file });
export const removeCard = (id: string) => call<void>("studio:flows:card-remove", { id });
export const cardDesign = (id: string) => call<CardDesign>("studio:flows:card-design", { id });
/** A design of the person's own from a friend's card; a second press answers with the same one. */
export const cardCopy = (id: string) => call<{ id: string }>("studio:flows:card-copy", { id });
export const cardList = () => call<Binder>("studio:flows:card-list");
export const edition = (id: string, rev: string, discard?: string) => call<Received>("studio:flows:card-edition", { id, rev, discard });
export const compareFacts = () => call<CardFacts>("studio:flows:compare-facts");
export const usePicture = (id: string) => call<void>("studio:flows:card-picture", { id });
