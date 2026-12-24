// The AI chat panel's tools, as AssistantSession.qml calls them. Shapes Ryoni and
// `ryoku-hub studio schema` own are unknown here.
import type { Layer, Project } from "../../../shared/project.ts";
import type { reorder, releaseParts } from "../editor/Studio.js";

export type Scope = "card" | "selection" | "ask";
export interface Model { provider?: string; id?: string; name?: string; role?: unknown; default?: boolean; current?: boolean }
export interface Harness { id: string; enabled?: boolean; installed?: boolean; problem?: unknown; signedIn?: boolean; models?: Model[] }
export interface Choice { harness: string; provider: string; model: string; key: string; label: string; preferred: boolean }
export interface Schema { project: Record<string, unknown>; layer: Record<string, unknown>; motions?: unknown; motionRanges?: unknown; effects?: unknown }
export interface LibraryItem { id: string; kind: string; haystack: string }
// what propose() needs of the open project: Project.qml's data, makeLayer and patched
export interface Editing {
  data: Project;
  makeLayer(spec: { kind: string; src: string; plane: string; text?: unknown; name?: unknown }, doc: Project): Layer;
  patched(layer: Layer, fields: Record<string, unknown>): Layer;
}

// Ryoni's harnesses answer; oniHelper names the runtimes and tools its oni-helper takes (R38)
export function choices(status: {
  harnesses?: readonly Harness[]; defaultHarness?: string; oniHelper?: { harnesses?: readonly string[]; tools?: readonly string[] };
}, omp: readonly Model[] | null | undefined): Choice[];
// the privacy projection a model sees: no pictures, file names, text, paths or QML
export function context(data: Project, selected: readonly string[]): Record<string, unknown>;
export function preview(data: Project | null | undefined): Project | null;
export function skill(schema: Schema, data: Project, selected: readonly string[],
  library: { items?: readonly LibraryItem[] } | null | undefined, query: string, scope: Scope): string;
// throws when the reply's studio block is malformed or holds more than 64 edits
export function parse(text: string): { text: string; edits: unknown[] };
// Takes the edits that fit and names them in `used`: one that leaves the scope, touches a locked or
// QML layer or uses an unknown tool is left out. Throws when none is left.
export function propose(project: Editing, library: { byId?: Readonly<Record<string, { kind: string }>> } | null | undefined,
  schema: Schema, edits: readonly unknown[], studio: { reorder: typeof reorder; releaseParts: typeof releaseParts },
  scope: Scope, selected: readonly string[]): { data: Project; select: string; used: number[] };
