// TemplateTile.qml at 3dd4b8264: a shipped thumbnail, motion mark and a named button.
import { FilmStripIcon } from "@phosphor-icons/react";
import type { Template } from "../shared/api/flows.ts";
import { tr } from "../shared/i18n.ts";

export function TemplateTile({ template, picked, disabled, choose }: { template: Template; picked?: boolean; disabled?: boolean; choose(): void }) {
  const name = tr(template.name);
  return <button type="button" className="flow-tile" aria-label={tr("Start from %1", name)} aria-pressed={picked} disabled={disabled} onClick={choose}>
    <span className="flow-tile-image"><img src={`studio://templates/${template.id}.png`} alt="" loading="lazy" />
      {template.moves && <FilmStripIcon className="flow-tile-mark" aria-hidden="true" />}</span>
    <span>{name}</span>
  </button>;
}
