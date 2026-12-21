import { ArrowClockwiseIcon, ArrowCounterClockwiseIcon, PaintBrushIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import { store, useStore } from "../../store/index.ts";
import { Button } from "../../ui/button";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

// ponytail: a name field and undo prove the store end to end; the editor arrives with WP6
function Design() {
  const project = useStore(state => state.project);
  const dirty = useStore(state => state.dirty);
  const saving = useStore(state => state.saving);
  const error = useStore(state => state.error);
  const canUndo = useStore(state => state.canUndo);
  const canRedo = useStore(state => state.canRedo);
  if (!project) return <Placeholder title="Design" about="Open a design in Create first." />;
  return <Placeholder title="Design" about="The editor arrives with its own package.">
    <label className="placeholder-field">
      <span>Name</span>
      <input value={project.name} maxLength={120} onChange={event => store.change("name", current => ({ ...current, name: event.target.value }))} />
    </label>
    <div className="placeholder-row">
      <Button variant="outline" size="icon" title="Undo" disabled={!canUndo} onClick={store.undo}><ArrowCounterClockwiseIcon /></Button>
      <Button variant="outline" size="icon" title="Redo" disabled={!canRedo} onClick={store.redo}><ArrowClockwiseIcon /></Button>
      <span role="status">{error ?? (saving ? "Saving" : dirty ? "Not saved yet" : "Saved")}</span>
    </div>
  </Placeholder>;
}

export default { id: "design", aliases: ["assistant"], get title() { return tr("Design"); }, icon: PaintBrushIcon, order: 2, Component: Design } satisfies Section;
