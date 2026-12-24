// One edit of a proposal, in the words a person uses for it: what they read beside its tick.
import * as PlaneNames from "@hub/studio/panels/PlaneNames.js";
import { tr } from "../shared/i18n.ts";
import type { Project } from "../shared/project.ts";

type Fields = Record<string, unknown>;
const said = (value: unknown) => typeof value === "string" && value.trim() ? value.trim().replace(/\s+/g, " ").slice(0, 40) : "";

function settings(fields: Fields): string {
  const keys = Object.keys(fields), has = (start: string) => keys.some(key => key.startsWith(start));
  const parts = [
    said(fields.name) && tr("Name: %1", said(fields.name)),
    said(fields["card.scene.preset"]) ? tr("Scene: %1", said(fields["card.scene.preset"])) : has("card.scene.") && tr("Scene settings"),
    has("card.palette.") && tr("Colours"),
    has("card.sticker.") && tr("Code sticker"),
    has("card.words.") && tr("Words"),
    has("card.badge.") && tr("Team badge"),
    has("planes.") && tr("Depth"),
    has("loop") && tr("Loop length"),
  ].filter(Boolean);
  return parts.join(" · ") || tr("Card settings");
}

/** `earlier` are the reply's edits, for the layer an alias stands for. */
export function editText(edit: unknown, project: Project, earlier: readonly unknown[]): string {
  const { op, id, as, kind, src, fields } = edit as { op: string; id?: string; as?: string; kind?: string; src?: string; fields?: Fields };
  const nameOf = (id?: string) => {
    const layer = project.layers.find(l => l.id === id);
    const made = earlier.find(e => (e as { as?: string }).as === id) as { fields?: Fields } | undefined;
    return layer?.name || (layer && PlaneNames.label(layer.plane, tr)) || said(made?.fields?.name) || said(made?.fields?.text) || id || "";
  };
  switch (op) {
    case "set": return settings(fields ?? {});
    case "effects": return tr("Finishes");
    case "add": return tr("Add %1", said(fields?.name) || said(fields?.text) || as || src?.split("/").pop() || kind || "");
    case "remove": return tr("Remove %1", nameOf(id));
    case "order": return tr("Move %1 in front or behind", nameOf(id));
    default: return tr("Change %1", nameOf(id));
  }
}

/** A chat line without the marks a model writes for emphasis. */
export const plain = (text: string) => text.replace(/\*\*|__|`/g, "").replace(/^\s*[-*]\s+/gm, "• ").replace(/^#+\s*/gm, "");
