// The two checks that decide whether this Electron app may run as the Studio, as pure functions.
import { tr } from "./i18n.mts";

// R5: WebGL2 is there when the GPU feature list does not switch WebGL off and the window made a
// real WebGL2 context. Electron 43 reports WebGL2 under "webgl" (its docs still name "webgl2").
export function hasWebGL2(features: { webgl?: string; webgl2?: string }, report: unknown): boolean {
  const status = features.webgl2 ?? features.webgl ?? "";
  return (report as { webgl2?: unknown } | null)?.webgl2 === true && !status.includes("_off");
}

// R23: the ryoku-hub verbs the store needs to edit safely, as `studio schema` lists them. An older
// hub lists none, so the app opens read only.
export const NEEDED = ["save-base", "save-copy", "import-file-only", "render-base", "render-copy", "pack-lease"] as const;

export function access(schema: unknown): { capabilities: string[]; readOnly: string | null } {
  const listed = (schema as { capabilities?: unknown } | null)?.capabilities;
  const capabilities = Array.isArray(listed) ? listed.filter((name): name is string => typeof name === "string") : [];
  return { capabilities, readOnly: NEEDED.every(name => capabilities.includes(name)) ? null : tr("Update Ryoku to edit designs here.") };
}
