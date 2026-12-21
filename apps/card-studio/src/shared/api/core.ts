// Typed calls for the channels electron/ipc/core.mts, main.mts and theme.mts serve.
import { call } from "../bridge.ts";
import type { Project, ProjectEntry } from "../project.ts";

// where a launch, a second launch or `ryoku-shell studio open` points; section "" keeps the current one
export interface Target { section: string; project: string | null }
export interface Look {
  design: "lithic" | "material" | "adwaita" | "fluent";
  dark: boolean;
  reduceMotion: boolean;
  motionScale: number;
  variables: Record<string, string>;
}
export type FileKind = "picture" | "qml" | "project" | "cloud" | "png" | "gif" | "card" | "song" | "video";
export type GuideTopic = "start" | "interactive" | "agent" | "layers" | "motion" | "qml" | "share" | "submit" | "card";

export const projects = () => call<ProjectEntry[]>("studio:core:projects");
export const create = (options: { name?: string; template?: string; fromWorn?: boolean } = {}) =>
  call<{ id: string }>("studio:core:create", options);
// md5 is project.json's on disk, read before the load: the base of the next save
export const load = (id: string) => call<{ project: Project; md5: string }>("studio:core:load", { id });
// rejects with kind "conflict" and data.md5 when the disk no longer matches base
export const save = (id: string, project: Project, base: string | null) =>
  call<{ md5: string }>("studio:core:save", base ? { id, project, base } : { id, project });
export const rename = (id: string, name: string) => call<void>("studio:core:rename", { id, name });
export const duplicate = (id: string) => call<{ id: string }>("studio:core:duplicate", { id });
export const remove = (id: string) => call<void>("studio:core:delete", { id });
export const schema = () => call<unknown>("studio:core:schema");
export const guide = (topic?: GuideTopic) => call<string>("studio:core:guide", topic ? { topic } : {});
export const info = () => call<{ version: string; electron: string; chrome: string }>("studio:core:info");

export const readText = () => call<string>("studio:core:read-text");
export const writeText = (text: string) => call<void>("studio:core:write-text", { text });
// the clipboard's picture saved to a private 0600 file (GIF, then WebP, PNG, JPEG), or null
export const pasteFile = () => call<{ path: string; type: string } | null>("studio:core:paste-file");
// what this ryoku-hub supports (design.md R23); readOnly says why it is too old, in the words in force when asked
export const capabilities = () => call<{ capabilities: string[]; readOnly: string | null }>("studio:core:capabilities");

// a path, or null when the person cancels
export const openFile = (kind: FileKind) => call<string | null>("studio:core:open-file", { kind });
export const saveFile = (kind: FileKind, name: string) => call<string | null>("studio:core:save-file", { kind, name });
export const openExternal = (url: string) => call<void>("studio:core:open-external", { url });
export const openClassic = (section: "picture" | "adjust" | "words" | "layout" | "badge") =>
  call<void>("studio:core:open-classic", { section });

// studio:project:changed: the open design's project.json changed on disk (R20), could not be
// read, or disappeared (R21). md5 is always the newest on disk.
export type ProjectChanged =
  | { id: string; md5: string; project: Project }
  | { id: string; md5: string; project: null; error: string }
  | { id: string; md5: null; gone: true };

export const ready = () => call<Target>("studio:app:ready");
export const quitReady = (quit: boolean) => call<void>("studio:app:quit-ready", { quit });
export const look = () => call<Look | null>("studio:theme:get");
