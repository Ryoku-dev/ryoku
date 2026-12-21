// Typed calls for electron/ipc/editor.mts.
import { call } from "../shared/bridge.ts";
import { tr } from "../shared/i18n.ts";
import type { PlaneName, Project } from "../shared/project.ts";
import type { Video } from "../store/store.ts";
import type { Picture } from "./edits.ts";

export interface PasteAnswer {
  ok: boolean; format: string; source: string; layers: unknown[]; assets: Record<string, unknown>;
  report: { layers: number; exact: number; standIn: number; skipped: number; notes: string[] };
}
// a picture's entry, or an SVG brought in as a pasted picture
export type Imported = { picture: Picture } | { paste: PasteAnswer };
export type DepthMode = "cutout" | "map" | "parallax" | "lasso";
export interface Patch { layers: unknown[]; hide: string; assets: Record<string, unknown>; card?: Record<string, unknown>; points?: number }

export const copy = (id: string, project: Project) => call<{ id: string; md5: string; dropped: string[] }>("studio:editor:copy", { id, project });
export const video = (id: string) => call<Video | null>("studio:editor:video", { id });
export const follow = (id: string) => call<void>("studio:editor:follow", { id });
export const importFile = (id: string, file: string, plane: PlaneName) => call<Imported>("studio:editor:import", { id, file, plane });
export const importBytes = (id: string, name: string, bytes: Uint8Array, plane: PlaneName) =>
  call<Imported>("studio:editor:import-bytes", { id, name, bytes, plane });
export const paste = (id: string, text: string, plane: PlaneName, mode: "auto" | "layers" | "picture" = "auto") =>
  call<PasteAnswer>("studio:editor:paste", { id, text, plane, mode });
// null when the local models can run, else why not (R16)
export const depthReady = () => call<string | null>("studio:editor:depth-ready");
export const depth = (id: string, layer: string, mode: DepthMode, marks: [number, number, boolean][]) =>
  call<Patch>("studio:editor:depth", { id, layer, mode, marks });
export const depthInstall = () => call<{ installed: boolean }>("studio:editor:depth-install");
export const cloud = (id: string, file: string) => call<Patch>("studio:editor:cloud", { id, file });
// the QML card's PNG at the saved revision `base`; Go's one-word refusals in Project.qml's words
export const render = (id: string, base: string) => call<Uint8Array>("studio:editor:render", { id, base }).catch((error: Error) => {
  const said = error.message === "changed" ? tr("The design changed while it was being drawn. Try again with the latest version.")
    : error.message === "busy" ? tr("This design is already being packed. Wait for it to finish and try again.") : "";
  throw said ? new Error(said) : error;
});
export const wear = (id: string) => call<void>("studio:editor:wear", { id });
export const worn = () => call<{ live: { id: string; dir: string; name: string } | null }>("studio:editor:worn");
